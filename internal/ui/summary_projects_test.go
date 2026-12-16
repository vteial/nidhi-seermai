package ui_test

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func getSummaryLang(t *testing.T, app *tests.TestApp, tok, path, lang string) string {
	t.Helper()
	var body string
	(&tests.ApiScenario{
		Name:                  "GET " + path + " " + lang,
		Method:                http.MethodGet,
		URL:                   path,
		Headers:               map[string]string{"Cookie": ui.SessionCookieName + "=" + tok + "; lang=" + lang},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{"summary-total-amount"},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, _ := io.ReadAll(res.Body)
			body = string(raw)
		},
	}).Test(t)
	return body
}

func projectCard(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, `class="summary-by-project"`)
	if start < 0 {
		return ""
	}
	card := body[start:]
	if end := strings.Index(card, "</article>"); end >= 0 {
		card = card[:end]
	}
	return card
}

func TestSummaryByProjectCard(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, mustIST(t))
	ctx := context.Background()
	month := svc.CurrentMonth()

	mkProject := func(name string) ledger.Project {
		t.Helper()
		p, err := svc.CreateProject(ctx, acc, ledger.ProjectInput{Name: name})
		if err != nil {
			t.Fatalf("CreateProject: %v", err)
		}
		return p
	}
	big := mkProject("Kitchen <b> & Co")
	small := mkProject("Closed trip")
	create := func(amount, day, project string) {
		t.Helper()
		if _, err := svc.Create(ctx, acc, user.Id, ledger.Input{
			Amount: amount, CategoryID: food, OccurredOn: month + "-" + day, ProjectID: project,
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	create("200", "02", big.ID)
	create("100", "03", big.ID)
	create("40", "04", small.ID)
	create("10", "05", "")
	if _, err := svc.CloseProject(ctx, acc, small.ID); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}

	// Another account's project must never appear.
	otherAcc, otherUser, otherCat := seedSecondAccount(t, app)
	otherP, err := svc.CreateProject(ctx, otherAcc, ledger.ProjectInput{Name: "Foreign project"})
	if err != nil {
		t.Fatalf("CreateProject other: %v", err)
	}
	if _, err := svc.Create(ctx, otherAcc, otherUser, ledger.Input{
		Amount: "999", CategoryID: otherCat, OccurredOn: month + "-02", ProjectID: otherP.ID,
	}); err != nil {
		t.Fatalf("Create other: %v", err)
	}

	body := getSummaryLang(t, app, tok, "/summary", "en")
	card := projectCard(t, body)
	if card == "" {
		t.Fatalf("no By project card")
	}
	if !strings.Contains(body, `class="summary-by-category"`) ||
		strings.Index(body, `class="summary-by-category"`) > strings.Index(body, `class="summary-by-project"`) ||
		strings.Index(body, `class="summary-by-project"`) > strings.Index(body, `class="summary-by-tag"`) {
		t.Errorf("card order must be category, project, tag")
	}
	if strings.Contains(body, "Foreign project") || strings.Contains(body, "₹999") {
		t.Errorf("another account's project leaked")
	}
	if strings.Contains(card, "<b>") || !strings.Contains(card, "Kitchen &lt;b&gt; &amp; Co") {
		t.Errorf("project name not escaped:\n%s", card)
	}
	bigAt := strings.Index(card, "Kitchen &lt;b&gt;")
	smallAt := strings.Index(card, ">Closed trip</a>")
	noneAt := strings.Index(card, ">No project</a>")
	if bigAt < 0 || smallAt < 0 || noneAt < 0 || !(bigAt < smallAt && smallAt < noneAt) {
		t.Errorf("want largest project, closed project, No project; got %d %d %d", bigAt, smallAt, noneAt)
	}
	for _, want := range []string{
		`href="/projects/` + big.ID + `"`,
		`href="/projects/` + small.ID + `"`,
		`aria-label="View project Closed trip"`,
		`aria-label="View expenses with no project in the Ledger"`,
		`<td class="num">2</td>`, "₹300", "₹40", "₹10",
		"Each expense is in at most one project",
		"Month total: ₹350",
	} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	re := regexp.MustCompile(`<a href="([^"]+)" aria-label="View expenses with no project`)
	m := re.FindStringSubmatch(card)
	if m == nil {
		t.Fatalf("no No-project link:\n%s", card)
	}
	wantHref := "/ledger?from=" + month + "-01&amp;project=none&amp;to=" + ledgerLastDay(t, month)
	if m[1] != wantHref {
		t.Errorf("No project href = %q, want %q", m[1], wantHref)
	}
	// The total line equals the page's own total figure.
	if !strings.Contains(body, `class="amount summary-total-amount">₹350`) {
		t.Errorf("page total is not ₹350")
	}

	// Tamil renders every one of the ten strings; English too.
	keys := []string{
		"summary.by_project", "summary.by_project_note", "summary.by_project_caption",
		"summary.by_project_col_project", "summary.by_project_col_count", "summary.by_project_col_amount",
		"summary.by_project_none", "summary.by_project_link_aria", "summary.by_project_none_aria",
		"summary.by_project_total",
	}
	for _, lang := range []string{"en", "ta"} {
		b := getSummaryLang(t, app, tok, "/summary", lang)
		c := projectCard(t, b)
		if c == "" {
			t.Fatalf("%s: no card", lang)
		}
		for _, k := range keys {
			if strings.Contains(b, k) {
				t.Errorf("%s: raw key %s shown", lang, k)
			}
		}
		if lang == "ta" {
			for _, want := range []string{"திட்டம் வாரியாக", "திட்டம் இல்லை", "மாத மொத்தம்: ₹350", "திட்டத்தைப் பார்", "செலவுகள்", "தொகை"} {
				if !strings.Contains(c, want) {
					t.Errorf("ta card lacks %q", want)
				}
			}
		}
	}
}

func TestSummaryByProjectEdgeCases(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, mustIST(t))
	ctx := context.Background()

	// No spending at all: no card.
	if body := getSummaryBody(t, app, tok, "/summary"); strings.Contains(body, "summary-by-project") {
		t.Errorf("card shown on an empty month")
	}

	// Spending but no projects: only the No project row.
	if _, err := svc.Create(ctx, acc, user.Id, ledger.Input{
		Amount: "40", CategoryID: food, OccurredOn: svc.CurrentMonth() + "-02",
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := getSummaryBody(t, app, tok, "/summary")
	card := projectCard(t, body)
	if card == "" {
		t.Fatalf("no card when only unassigned spending exists")
	}
	if strings.Count(card, "<tr>") != 2 || !strings.Contains(card, ">No project</a>") || strings.Contains(card, "/projects/") {
		t.Errorf("want header plus No project row only:\n%s", card)
	}
}

// seedSecondAccount creates another account with a user and one category.
func seedSecondAccount(t *testing.T, app *tests.TestApp) (accountID, userID, categoryID string) {
	t.Helper()
	accountID, _ = createSecondAccountUser(t, app)
	usr, err := app.FindAuthRecordByEmail("users", "second@example.invalid")
	if err != nil {
		t.Fatalf("find second user: %v", err)
	}
	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("find categories: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", accountID)
	rec.Set("name", "Other food")
	if err := app.Save(rec); err != nil {
		t.Fatalf("save category: %v", err)
	}
	return accountID, usr.Id, rec.Id
}
