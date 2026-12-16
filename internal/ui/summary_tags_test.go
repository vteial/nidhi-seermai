package ui_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func getSummaryBody(t *testing.T, app *tests.TestApp, tok, path string) string {
	t.Helper()
	var body string
	(&tests.ApiScenario{
		Name:                  "GET " + path,
		Method:                http.MethodGet,
		URL:                   path,
		Headers:               map[string]string{"Cookie": ui.SessionCookieName + "=" + tok},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{"Total spent"},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, _ := io.ReadAll(res.Body)
			body = string(raw)
		},
	}).Test(t)
	return body
}

func TestSummaryByTagCard(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, mustIST(t))
	ctx := context.Background()
	month := svc.CurrentMonth()

	create := func(amount, day string, tags ...string) {
		t.Helper()
		if _, err := svc.Create(ctx, acc, user.Id, ledger.Input{
			Amount: amount, CategoryID: food, OccurredOn: month + "-" + day, Tags: tags,
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	create("100", "02", "Trip", "Gift")
	create("50", "03", "Trip")
	create("30", "04") // untagged

	body := getSummaryBody(t, app, tok, "/summary")
	start := strings.Index(body, `class="summary-by-tag"`)
	if start < 0 {
		t.Fatalf("no By tag card in body")
	}
	card := body[start:]
	if end := strings.Index(card, "</article>"); end >= 0 {
		card = card[:end]
	}

	if !strings.Contains(card, "By tag") || !strings.Contains(card, "do not add up to the month") {
		t.Errorf("card lacks heading or non-additive note:\n%s", card)
	}
	if strings.Count(body, "do not add up to the month") != 1 {
		t.Errorf("note must appear once")
	}
	if strings.Count(body, `class="amount summary-total-amount"`) != 1 {
		t.Errorf("month total must appear once")
	}
	// Multi-tag entry appears under each tag; Trip (150) sorts before Gift (100).
	trip := strings.Index(card, ">Trip</a>")
	gift := strings.Index(card, ">Gift</a>")
	if trip < 0 || gift < 0 || trip > gift {
		t.Errorf("want Trip then Gift rows, got trip=%d gift=%d", trip, gift)
	}
	// Untagged spending is not listed.
	if strings.Contains(card, "Untagged") || strings.Contains(card, "₹30") {
		t.Errorf("untagged spending listed in card:\n%s", card)
	}
	// Row amounts do not sum to the month total (TT-2): ₹150 + ₹100 != ₹180.
	if !strings.Contains(card, "₹150") || !strings.Contains(card, "₹100") {
		t.Errorf("row amounts missing:\n%s", card)
	}
	if strings.Contains(card, "₹250") || strings.Contains(card, "₹180") {
		t.Errorf("card shows a sum of rows or the month total:\n%s", card)
	}
	if !strings.Contains(body, "₹180") {
		t.Errorf("month total ₹180 missing from summary")
	}

	// Link target: tag id plus the month's first and last day (TT-3).
	re := regexp.MustCompile(`<a href="([^"]+)" aria-label="View Trip expenses in the Ledger">Trip</a>`)
	m := re.FindStringSubmatch(card)
	if m == nil {
		t.Fatalf("Trip link with aria-label not found:\n%s", card)
	}
	u, err := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	if err != nil {
		t.Fatalf("parse href: %v", err)
	}
	tags, err := svc.ListTags(ctx, acc)
	if err != nil {
		t.Fatalf("ListTags: %v", err)
	}
	var tripID string
	for _, tg := range tags {
		if tg.Name == "Trip" {
			tripID = tg.ID
		}
	}
	q := u.Query()
	if u.Path != "/ledger" || q.Get("tag") != tripID || q.Get("from") != month+"-01" || len(q.Get("to")) != 10 || !strings.HasPrefix(q.Get("to"), month+"-") {
		t.Errorf("link = %s, want /ledger tag=%s from=%s-01 to=last day of %s", m[1], tripID, month, month)
	}
	if last := ledgerLastDay(t, month); q.Get("to") != last {
		t.Errorf("to = %s, want %s", q.Get("to"), last)
	}
}

func TestSummaryByTagEmpty(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, mustIST(t))
	if _, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "40", CategoryID: food, OccurredOn: svc.CurrentMonth() + "-02",
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := getSummaryBody(t, app, tok, "/summary")
	if !strings.Contains(body, "No tagged expenses in") {
		t.Errorf("empty by-tag state missing")
	}
	// The By project card shares the table class, so look only at the By tag card.
	tagCard := body[strings.Index(body, `class="summary-by-tag"`):]
	if strings.Contains(tagCard, `class="summary-tags"`) || strings.Contains(body, "do not add up") {
		t.Errorf("table or note shown with no tagged expenses")
	}
}

func ledgerLastDay(t *testing.T, month string) string {
	t.Helper()
	first, err := time.Parse(ledger.MonthLayout, month)
	if err != nil {
		t.Fatalf("parse month: %v", err)
	}
	return first.AddDate(0, 1, -1).Format(ledger.DateLayout)
}
