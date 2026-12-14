package ui_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

func selectChunk(t testing.TB, body, id string) string {
	t.Helper()
	marker := `id="` + id + `"`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("select %q missing in body:\n%s", id, body)
	}
	end := strings.Index(body[start:], "</select>")
	if end < 0 {
		t.Fatalf("unterminated select %q", id)
	}
	return body[start : start+end+len("</select>")]
}

func TestExpenseProjectPickerAndValidation(t *testing.T) {
	p := newProjEnv(t)
	food := p.foodID()

	beta := p.createProject(ledger.ProjectInput{Name: "Beta Effort"})
	alpha := p.createProject(ledger.ProjectInput{Name: "alpha Effort"})
	closed := p.createProject(ledger.ProjectInput{Name: "Closed Effort"})
	if _, err := p.svc.CloseProject(t.Context(), p.acc, closed.ID); err != nil {
		t.Fatal(err)
	}

	otherAcc, _ := createSecondAccountUser(t, p.app)
	foreign, err := p.svc.CreateProject(t.Context(), otherAcc, ledger.ProjectInput{Name: "Foreign Effort"})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Add page Project select: "None" first, then open projects by name; closed & foreign hidden.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			sel := selectChunk(t, body, "project_id")
			noneOpt := `<option value="">` + esc(tr.T("form.project_none")) + `</option>`
			mustContain(t, sel, noneOpt, `<option value="`+alpha.ID+`">alpha Effort</option>`, `<option value="`+beta.ID+`">Beta Effort</option>`)
			mustNotContain(t, sel, closed.ID, "Closed Effort", foreign.ID, "Foreign Effort")
			iNone := strings.Index(sel, noneOpt)
			iAlpha := strings.Index(sel, alpha.ID)
			iBeta := strings.Index(sel, beta.ID)
			if !(iNone < iAlpha && iAlpha < iBeta) {
				t.Errorf("project option order wrong: none=%d alpha=%d beta=%d", iNone, iAlpha, iBeta)
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// 2. Quick-add /parse keeps open projects in the returned form partial.
	p.call("en", http.MethodPost, "/parse", url.Values{"text": {"250 lunch #food"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		sel := selectChunk(t, body, "project_id")
		mustContain(t, sel, `<option value="`+alpha.ID+`">alpha Effort</option>`, `<option value="`+beta.ID+`">Beta Effort</option>`)
		mustNotContain(t, sel, closed.ID, foreign.ID)
	})

	// 3. Create expense with open project persists and renders in Recent.
	p.call("en", http.MethodPost, "/expenses", url.Values{
		"amount":      {"350"},
		"category_id": {food},
		"occurred_on": {"2026-12-06"},
		"note":        {"tiles"},
		"project_id":  {beta.ID},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Beta Effort", `aria-label="Project: Beta Effort"`)
	})

	// 4. Forged closed project or foreign/invalid project on create returns 422 with keyed error.
	for _, tc := range []struct {
		name      string
		projectID string
		wantKey   string
	}{
		{"closed", closed.ID, "error.project.closed"},
		{"foreign", foreign.ID, "error.project.invalid"},
		{"unknown", "nonexistent123", "error.project.invalid"},
	} {
		t.Run("forged_"+tc.name, func(t *testing.T) {
			for _, lang := range []string{"en", "ta"} {
				tr := p.tr(lang)
				p.call(lang, http.MethodPost, "/expenses", url.Values{
					"amount":      {"120"},
					"category_id": {food},
					"occurred_on": {"2026-12-06"},
					"project_id":  {tc.projectID},
				}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, esc(tr.T(tc.wantKey)), `aria-invalid="true"`)
				})
			}
		})
	}
}

func TestExpenseEditClosedProjectKeptRule(t *testing.T) {
	p := newProjEnv(t)
	food := p.foodID()

	openProj := p.createProject(ledger.ProjectInput{Name: "Garden"})
	closedProj := p.createProject(ledger.ProjectInput{Name: "Wedding"})
	otherClosed := p.createProject(ledger.ProjectInput{Name: "Old Trip"})

	entry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount:     "500",
		CategoryID: food,
		OccurredOn: "2026-12-05",
		Note:       "flowers",
		ProjectID:  closedProj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.CloseProject(t.Context(), p.acc, closedProj.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.CloseProject(t.Context(), p.acc, otherClosed.ID); err != nil {
		t.Fatal(err)
	}

	// 1. Both inline HTMX edit and standalone edit page render "{name} (closed)" selected,
	// alongside None and open projects, while hiding unrelated closed projects.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		wantClosedOpt := `<option value="` + closedProj.ID + `" selected>` + esc(tr.T("form.project_closed_option", "name", closedProj.Name)) + `</option>`
		for _, htmx := range []bool{true, false} {
			p.call(lang, http.MethodGet, "/expenses/"+entry.ID+"/edit", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				sel := selectChunk(t, body, "edit-project-"+entry.ID)
				mustContain(t, sel,
					`<option value="">`+esc(tr.T("form.project_none"))+`</option>`,
					`<option value="`+openProj.ID+`">Garden</option>`,
					wantClosedOpt,
				)
				mustNotContain(t, sel, otherClosed.ID, "Old Trip")
				if lang == "ta" && !htmx {
					assertLocalized(t, enKeys(t), body, true)
				}
			})
		}
	}

	// 2. Validation error on another field keeps the closed project option selected.
	p.call("en", http.MethodPut, "/expenses/"+entry.ID, url.Values{
		"amount":      {"0"},
		"category_id": {food},
		"occurred_on": {"2026-12-05"},
		"note":        {"flowers"},
		"project_id":  {closedProj.ID},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		sel := selectChunk(t, body, "edit-project-"+entry.ID)
		mustContain(t, sel, `<option value="`+closedProj.ID+`" selected>Wedding (closed)</option>`)
	})

	// 3. Updating amount/note keeps the closed project link unchanged.
	p.call("en", http.MethodPut, "/expenses/"+entry.ID, url.Values{
		"amount":      {"750"},
		"category_id": {food},
		"occurred_on": {"2026-12-05"},
		"note":        {"flowers updated"},
		"project_id":  {closedProj.ID},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Wedding", `aria-label="Project: Wedding"`, "flowers updated")
	})
	got, err := p.svc.Get(t.Context(), p.acc, entry.ID)
	if err != nil || got.ProjectID != closedProj.ID || got.AmountMinor != 75000 {
		t.Fatalf("after closed-project edit: entry = %+v (err=%v)", got, err)
	}

	// 4. Forged switch to a DIFFERENT closed project returns 422 and never adds the forged option.
	p.call("en", http.MethodPut, "/expenses/"+entry.ID, url.Values{
		"amount":      {"750"},
		"category_id": {food},
		"occurred_on": {"2026-12-05"},
		"project_id":  {otherClosed.ID},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(p.tr("en").T("error.project.closed")))
		sel := selectChunk(t, body, "edit-project-"+entry.ID)
		mustContain(t, sel, closedProj.ID)
		mustNotContain(t, sel, otherClosed.ID)
	})

	// 5. Switching from closed project to an open project, then to None succeeds.
	p.call("en", http.MethodPut, "/expenses/"+entry.ID, url.Values{
		"amount":      {"750"},
		"category_id": {food},
		"occurred_on": {"2026-12-05"},
		"project_id":  {openProj.ID},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Garden")
	})
	p.call("en", http.MethodPut, "/expenses/"+entry.ID, url.Values{
		"amount":      {"750"},
		"category_id": {food},
		"occurred_on": {"2026-12-05"},
		"project_id":  {""},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "expense-project", "Garden")
	})
}

func TestExpenseRowProjectDisplayAllViews(t *testing.T) {
	p := newProjEnv(t)
	food := p.foodID()

	proj := p.createProject(ledger.ProjectInput{Name: "Kitchen Remodel"})

	bothEntry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "150", CategoryID: food, OccurredOn: "2026-12-05",
		Note: "both-active", ProjectID: proj.ID, Tags: []string{"Cabinets", "Paint"},
	})
	if err != nil {
		t.Fatal(err)
	}
	projOnlyEntry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "200", CategoryID: food, OccurredOn: "2026-12-04",
		Note: "proj-only-active", ProjectID: proj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	plainEntry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "90", CategoryID: food, OccurredOn: "2026-12-03",
		Note: "plain-active",
	})
	if err != nil {
		t.Fatal(err)
	}
	trashedEntry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "300", CategoryID: food, OccurredOn: "2026-12-02",
		Note: "trashed-proj", ProjectID: proj.ID, Tags: []string{"Refund"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trashedEntry.ID); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		wantProjSpan := `<span class="expense-project" aria-label="` + esc(tr.T("expense.project_aria", "name", proj.Name)) + `">Kitchen Remodel</span>`

		// 1. Ledger rows.
		p.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rBoth := extractExpenseRowHTML(t, body, bothEntry.ID)
			mustContain(t, rBoth, `<div class="expense-labels">`, wantProjSpan, `<li class="tag-chip">Cabinets</li>`)
			rProjOnly := extractExpenseRowHTML(t, body, projOnlyEntry.ID)
			mustContain(t, rProjOnly, `<div class="expense-labels">`, wantProjSpan)
			mustNotContain(t, rProjOnly, "tag-chips", "tag-chip")
			rPlain := extractExpenseRowHTML(t, body, plainEntry.ID)
			mustNotContain(t, rPlain, "expense-labels", "expense-project", "tag-chips")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})

		// 2. Add page Recent list.
		p.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			recentHTML := body[strings.Index(body, `id="recent-list"`):]
			rBoth := extractExpenseRowHTML(t, recentHTML, bothEntry.ID)
			mustContain(t, rBoth, wantProjSpan, `<li class="tag-chip">Cabinets</li>`)
			rProjOnly := extractExpenseRowHTML(t, recentHTML, projOnlyEntry.ID)
			mustContain(t, rProjOnly, wantProjSpan)
			rPlain := extractExpenseRowHTML(t, recentHTML, plainEntry.ID)
			mustNotContain(t, rPlain, "expense-labels", "expense-project")
		})

		// 3. Dashboard Recent card.
		p.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			_, cards := dashCards(body)
			recentCard := cards["dashboard-recent-heading"]
			articles := regexp.MustCompile(`(?s)<article class="expense-row">.*?</article>`).FindAllString(recentCard, -1)
			if len(articles) != 3 {
				t.Fatalf("dashboard recent articles = %d, want 3", len(articles))
			}
			for _, a := range articles {
				switch {
				case strings.Contains(a, "both-active"):
					mustContain(t, a, wantProjSpan, `<li class="tag-chip">Cabinets</li>`)
				case strings.Contains(a, "proj-only-active"):
					mustContain(t, a, wantProjSpan)
					mustNotContain(t, a, "tag-chips")
				case strings.Contains(a, "plain-active"):
					mustNotContain(t, a, "expense-labels", "expense-project", "tag-chips")
				default:
					t.Errorf("unexpected dashboard recent article: %s", a)
				}
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})

		// 4. Trash rows.
		p.call(lang, http.MethodGet, "/trash", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rTrashed := extractTrashRowHTML(t, body, trashedEntry.ID)
			mustContain(t, rTrashed, wantProjSpan, `<li class="tag-chip">Refund</li>`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestLedgerProjectFilterCombinationsAndPaging(t *testing.T) {
	p := newProjEnv(t)
	food := p.foodID()
	rent := getSeededCategoryID(t, p.app, p.acc, "Rent")

	openProj := p.createProject(ledger.ProjectInput{Name: "Renovation"})
	closedProj := p.createProject(ledger.ProjectInput{Name: "Closed Trip"})
	otherAcc, _ := createSecondAccountUser(t, p.app)
	foreignProj, err := p.svc.CreateProject(t.Context(), otherAcc, ledger.ProjectInput{Name: "Foreign Proj"})
	if err != nil {
		t.Fatal(err)
	}

	// Create 28 entries in openProj in Dec 2026 to exercise keyset paging (>25 rows),
	// with one matching Category=Food, Tag=Materials, Query="paint" in a sub-range.
	var wantNotes []string
	var targetEntry ledger.Entry
	for i := 1; i <= 28; i++ {
		cat := rent
		var tags []string
		note := fmt.Sprintf("reno-%02d", i)
		day := fmt.Sprintf("2026-12-%02d", (i%28)+1)
		if i == 15 {
			cat = food
			tags = []string{"Materials"}
			note = "paint-target"
			day = "2026-12-15"
		}
		e, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
			Amount:     "100",
			CategoryID: cat,
			OccurredOn: day,
			Note:       note,
			ProjectID:  openProj.ID,
			Tags:       tags,
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 15 {
			targetEntry = e
		}
		wantNotes = append(wantNotes, note)
	}

	// One entry in closedProj, one with no project, and one trashed in openProj.
	if _, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "450", CategoryID: food, OccurredOn: "2026-12-10", Note: "closed-entry", ProjectID: closedProj.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.CloseProject(t.Context(), p.acc, closedProj.ID); err != nil {
		t.Fatal(err)
	}
	noProjEntry, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "75", CategoryID: food, OccurredOn: "2026-12-12", Note: "unlinked-entry",
	})
	if err != nil {
		t.Fatal(err)
	}
	trashedInProj, err := p.svc.Create(t.Context(), p.acc, p.user, ledger.Input{
		Amount: "999", CategoryID: food, OccurredOn: "2026-12-11", Note: "trashed-reno", ProjectID: openProj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trashedInProj.ID); err != nil {
		t.Fatal(err)
	}

	var matTagID string
	tags, _ := p.svc.ListTags(t.Context(), p.acc)
	for _, tg := range tags {
		if tg.Name == "Materials" {
			matTagID = tg.ID
		}
	}

	// 1. Project filter dropdown options (All, No project, open, closed labelled, foreign hidden).
	p.call("en", http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		sel := selectChunk(t, body, "filter-project")
		mustContain(t, sel,
			`<option value="" selected>All</option>`,
			`<option value="none">No project</option>`,
			`<option value="`+openProj.ID+`">Renovation</option>`,
			`<option value="`+closedProj.ID+`">Closed Trip (closed)</option>`,
		)
		mustNotContain(t, sel, foreignProj.ID, "Foreign Proj")
	})

	// 2. "No project" filter returns only unlinked entries; updates badge, chip, header, export URL.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		noneLabel := tr.T("ledger.filter_project_none")
		p.call(lang, http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&project=none", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				"unlinked-entry",
				esc(tr.T("ledger.more_filters_count", "count", 1)),
				`<span>`+esc(noneLabel)+`</span>`,
				`aria-label="`+esc(tr.T("ledger.chip_remove_aria", "name", noneLabel))+`"`,
				esc(tr.T("ledger.total_this_filter", "amount", money.Format(7500, money.List))),
				`/export.csv?from=2026-12-01&amp;project=none&amp;to=2026-12-31`,
			)
			mustNotContain(t, body, "paint-target", "closed-entry", "trashed-reno")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
	p.call("en", http.MethodGet, "/export.csv?from=2026-12-01&to=2026-12-31&project=none", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		clean := strings.TrimPrefix(body, "\xEF\xBB\xBF")
		recs, err := csv.NewReader(strings.NewReader(clean)).ReadAll()
		if err != nil {
			t.Fatalf("parse export csv: %v", err)
		}
		if len(recs) != 2 || recs[1][4] != "unlinked-entry" {
			t.Fatalf("none export csv = %q, want header + unlinked-entry", recs)
		}
	})

	// 3. Closed project filter returns its entry.
	p.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&project="+closedProj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "closed-entry", `Total this filter: ₹450`, `<span>Closed Trip</span>`)
		mustNotContain(t, body, "unlinked-entry", "paint-target")
	})

	// 4. Combined with date range, Category, Tag, Search -> More filters (4), chip remove drops only project.
	combURL := fmt.Sprintf("/ledger?from=2026-12-10&to=2026-12-20&category=%s&tag=%s&project=%s&q=paint", food, matTagID, openProj.ID)
	p.call("en", http.MethodGet, combURL, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			"paint-target",
			`<summary>More filters (4)`,
			`<span>Renovation</span>`,
			fmt.Sprintf(`href="/ledger?category=%s&amp;from=2026-12-10&amp;q=paint&amp;tag=%s&amp;to=2026-12-20"`, food, matTagID),
			fmt.Sprintf(`/export.csv?category=%s&amp;from=2026-12-10&amp;project=%s&amp;q=paint&amp;tag=%s&amp;to=2026-12-20`, food, openProj.ID, matTagID),
		)
		mustNotContain(t, body, "reno-01", "closed-entry", "unlinked-entry")
	})

	// 5. Keyset paging ("Load more") across 28 entries in Renovation, both newest-first and oldest-first.
	loadMoreRe := regexp.MustCompile(`href="(/ledger\?[^"]*cursor=[^"]+)"`)
	for _, sortDir := range []string{"desc", "asc"} {
		t.Run("paging_"+sortDir, func(t *testing.T) {
			firstURL := "/ledger?from=2026-12-01&to=2026-12-31&project=" + openProj.ID
			if sortDir == "asc" {
				firstURL += "&sort=asc"
			}
			var nextURL string
			var seen []string
			noteRe := regexp.MustCompile(`(reno-\d\d|paint-target)`)
			p.call("en", http.MethodGet, firstURL, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `Total this filter: ₹2,800`, `28 expenses`)
				mustNotContain(t, body, "unlinked-entry", "closed-entry", "trashed-reno")
				seen = append(seen, noteRe.FindAllString(body, -1)...)
				m := loadMoreRe.FindStringSubmatch(body)
				if m == nil {
					t.Fatalf("Load more link missing for 28 entries (%s)", sortDir)
				}
				nextURL = strings.ReplaceAll(m[1], "&amp;", "&")
			})
			if len(seen) != 25 {
				t.Fatalf("page 1 notes = %d, want 25", len(seen))
			}
			p.call("en", http.MethodGet, nextURL, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				seen = append(seen, noteRe.FindAllString(body, -1)...)
				if loadMoreRe.MatchString(body) {
					t.Errorf("unexpected second Load more link")
				}
			})
			if len(seen) != 28 {
				t.Fatalf("total paged notes = %d, want 28", len(seen))
			}
			slices.Sort(seen)
			wantSorted := slices.Clone(wantNotes)
			slices.Sort(wantSorted)
			if !slices.Equal(seen, wantSorted) {
				t.Errorf("paged notes mismatch: got %v, want %v", seen, wantSorted)
			}
		})
	}

	// 6. HTMX delete on Ledger scoped by project=none updates #ledger-total to ₹0.
	call := langCall{
		method:  http.MethodDelete,
		url:     "/expenses/" + noProjEntry.ID,
		status:  http.StatusOK,
		cookie:  p.cookie("en"),
		headers: map[string]string{"HX-Request": "true", "HX-Current-URL": "http://example.invalid/ledger?from=2026-12-01&to=2026-12-31&project=none"},
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<span id="ledger-count" hx-swap-oob="true">0 expenses</span>`, `Total this filter: ₹0`)
		},
	}
	runLang(t, p.app, "htmx delete project=none", call)

	// 7. Foreign/deleted project ID in /ledger or /export.csv falls back to All.
	p.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&project="+foreignProj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "closed-entry", "paint-target", `<details class="more-filters">`)
		mustNotContain(t, body, foreignProj.ID)
	})
	_ = targetEntry
}

func TestSavedFilterProjectRoundTripAndLegacyFallback(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)
	food := e.foodID()
	ctx := context.Background()

	openProj, err := e.svc.CreateProject(ctx, e.acc, ledger.ProjectInput{Name: "Solar Roof"})
	if err != nil {
		t.Fatal(err)
	}
	tempProj, err := e.svc.CreateProject(ctx, e.acc, ledger.ProjectInput{Name: "Temp Effort"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(ctx, e.acc, e.user, ledger.Input{
		Amount: "500", CategoryID: food, OccurredOn: "2026-12-10", Note: "solar-panel", ProjectID: openProj.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(ctx, e.acc, e.user, ledger.Input{
		Amount: "150", CategoryID: food, OccurredOn: "2026-12-11", Note: "plain-coffee",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Round-trip saved filter with open project.
	var params url.Values
	e.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&project="+openProj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		params = hiddenSavedParams(t, body)
	})
	if params.Get("project") != openProj.ID {
		t.Fatalf("hidden project param = %q, want %q", params.Get("project"), openProj.ID)
	}
	params.Set("name", "Solar this month")
	params.Set("period", "this_month")
	e.call("en", http.MethodPost, "/filters", params, true, http.StatusOK, nil)

	// 2. Round-trip saved filter with "No project".
	e.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&project=none", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		params = hiddenSavedParams(t, body)
	})
	if params.Get("project") != ledger.ProjectFilterNone {
		t.Fatalf("hidden project=none param = %q", params.Get("project"))
	}
	params.Set("name", "Unlinked expenses")
	params.Set("period", "")
	e.call("en", http.MethodPost, "/filters", params, true, http.StatusOK, nil)

	// 3. Saved filter for tempProj, then delete tempProj -> applying falls back to All.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":    {"Temp filter"},
		"period":  {"this_month"},
		"project": {tempProj.ID},
	}, true, http.StatusOK, nil)

	list, err := e.svc.ListSavedFilters(ctx, e.acc)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ledger.SavedFilter{}
	for _, sf := range list {
		byName[sf.Name] = sf
	}

	// Apply Solar filter -> redirects with project=<openProj.ID> and filters to solar-panel only.
	e.call("en", http.MethodGet, "/filters/"+byName["Solar this month"].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if !strings.Contains(loc, "project="+openProj.ID) {
			t.Fatalf("apply Solar Location = %q, want project=%s", loc, openProj.ID)
		}
		e.call("en", http.MethodGet, loc, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "solar-panel")
			mustNotContain(t, body, "plain-coffee")
		})
	})

	// Apply Unlinked filter -> redirects with project=none and filters to plain-coffee only.
	e.call("en", http.MethodGet, "/filters/"+byName["Unlinked expenses"].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if !strings.Contains(loc, "project=none") {
			t.Fatalf("apply Unlinked Location = %q, want project=none", loc)
		}
		e.call("en", http.MethodGet, loc, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "plain-coffee")
			mustNotContain(t, body, "solar-panel")
		})
	})

	// Delete tempProj -> applying "Temp filter" falls back to All (no project query param, shows all rows).
	if _, err := e.svc.DeleteProject(ctx, e.acc, tempProj.ID); err != nil {
		t.Fatal(err)
	}
	e.call("en", http.MethodGet, "/filters/"+byName["Temp filter"].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, "project=") {
			t.Fatalf("deleted-project apply Location = %q, want no project param (All fallback)", loc)
		}
		e.call("en", http.MethodGet, loc, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "solar-panel", "plain-coffee")
		})
	})

	// 4. Old saved filter without project field & old /ledger?month=2026-12 link still work unchanged.
	sfCol, err := e.app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatal(err)
	}
	legacyRec := core.NewRecord(sfCol)
	legacyRec.Set("account", e.acc)
	legacyRec.Set("name", "Pre-NS-054")
	legacyRec.Set("period", "this_month")
	legacyRec.Set("category", food)
	if err := e.app.Save(legacyRec); err != nil {
		t.Fatal(err)
	}
	e.call("en", http.MethodGet, "/filters/"+legacyRec.Id+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, "project=") {
			t.Fatalf("legacy apply Location = %q, want no project param", loc)
		}
		e.call("en", http.MethodGet, loc, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "solar-panel", "plain-coffee")
		})
	})
	e.call("en", http.MethodGet, "/ledger?month=2026-12&category="+food, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "solar-panel", "plain-coffee", `<option value="" selected>All</option>`)
	})
}
