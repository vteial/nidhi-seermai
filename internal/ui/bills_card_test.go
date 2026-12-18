package ui_test

import (
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

// extractBillCardDiv extracts the element whose class attribute contains
// className (matching exact whitespace-separated token) along with its start index.
func extractBillCardDiv(t testing.TB, html, className string) (int, string) {
	t.Helper()
	re := regexp.MustCompile(`<div\s+class="([^"]*)"`)
	for _, loc := range re.FindAllStringSubmatchIndex(html, -1) {
		classes := strings.Fields(html[loc[2]:loc[3]])
		found := false
		for _, c := range classes {
			if c == className {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		start := loc[0]
		depth := 0
		for i := start; i < len(html); {
			if strings.HasPrefix(html[i:], "<div") && (i+4 == len(html) || html[i+4] == ' ' || html[i+4] == '>') {
				depth++
				i += 4
				continue
			}
			if strings.HasPrefix(html[i:], "</div>") {
				depth--
				i += len("</div>")
				if depth == 0 {
					return start, html[start:i]
				}
				continue
			}
			i++
		}
		t.Fatalf("unclosed <div class=%q> in:\n%s", className, html)
	}
	t.Fatalf("<div class=%q> not found in:\n%s", className, html)
	return -1, ""
}

func hasBillCardDiv(html, className string) bool {
	re := regexp.MustCompile(`<div\s+class="([^"]*)"`)
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		for _, c := range strings.Fields(m[1]) {
			if c == className {
				return true
			}
		}
	}
	return false
}

var (
	reAnchorHref  = regexp.MustCompile(`<a\b[^>]*\bhref="([^"]+)"`)
	reFormAction  = regexp.MustCompile(`<form\b[^>]*\baction="([^"]+)"`)
	reAnchorClass = regexp.MustCompile(`<a\b[^>]*\bclass="([^"]*)"[^>]*>`)
)

func extractActionsSet(html string) (hrefs, actions []string) {
	for _, m := range reAnchorHref.FindAllStringSubmatch(html, -1) {
		hrefs = append(hrefs, m[1])
	}
	for _, m := range reFormAction.FindAllStringSubmatch(html, -1) {
		actions = append(actions, m[1])
	}
	sort.Strings(hrefs)
	sort.Strings(actions)
	return hrefs, actions
}

type billCardExpect struct {
	badgeKind   string
	badgeKey    string
	dueText     string
	catName     string
	cycleKey    string
	paymentKey  string
	note        string
	projectName string
	tags        []string
	active      bool
	settled     bool
	canSkip     bool
	skipConfirm string
	dueDate     string
}

func assertBillCardStructure(t testing.TB, tr *i18n.Translator, rowHTML string, id, name string, exp billCardExpect) {
	t.Helper()

	// Legacy wrapper classes must not appear in the Bills list row.
	mustNotContain(t, rowHTML,
		`class="bill-row-top"`, `class="bill-row-bottom"`, `class="bill-actions"`,
		`class="bill-meta`,
	)

	headIdx, head := extractBillCardDiv(t, rowHTML, "card-row-head")
	metaIdx, meta := extractBillCardDiv(t, rowHTML, "card-row-meta")
	mainIdx, mainActions := extractBillCardDiv(t, rowHTML, "bill-row-main-actions")
	secIdx, secActions := extractBillCardDiv(t, rowHTML, "bill-row-secondary-actions")

	// Row 4 and Row 5 must also carry the shared card-row-actions class.
	if !hasBillCardDiv(rowHTML[mainIdx:mainIdx+len(mainActions)], "card-row-actions") {
		t.Errorf("row 4 must carry card-row-actions class:\n%s", mainActions)
	}
	if !hasBillCardDiv(rowHTML[secIdx:secIdx+len(secActions)], "card-row-actions") {
		t.Errorf("row 5 must carry card-row-actions class:\n%s", secActions)
	}

	// Row 1: bill-title (bill-name + bill-badge) before amount.
	titleIdx := strings.Index(head, `class="bill-title"`)
	nameIdx := strings.Index(head, `class="bill-name"`)
	badgeIdx := strings.Index(head, `class="bill-badge bill-badge-`+exp.badgeKind+`"`)
	amtIdx := strings.Index(head, `class="amount"`)
	if !(titleIdx >= 0 && nameIdx > titleIdx && badgeIdx > nameIdx && amtIdx > badgeIdx) {
		t.Errorf("row 1 order wrong (want title > name > badge > amount):\n%s", head)
	}
	mustContain(t, head, esc(name), esc(tr.T(exp.badgeKey)))

	// Row 2: details muted, no controls, exact order due · category · cycle · payment · note.
	mustNotContain(t, meta, "<form", "<button", "<a ")
	var parts []string
	if exp.dueText != "" {
		parts = append(parts, esc(exp.dueText))
	}
	if exp.catName != "" {
		parts = append(parts, esc(exp.catName))
	}
	if exp.cycleKey != "" {
		parts = append(parts, esc(tr.T(exp.cycleKey)))
	}
	if exp.paymentKey != "" {
		parts = append(parts, esc(tr.T(exp.paymentKey)))
	}
	if exp.note != "" {
		parts = append(parts, esc(exp.note))
	}
	wantMeta := strings.Join(parts, " · ")
	innerStart := strings.Index(meta, ">")
	innerEnd := strings.LastIndex(meta, "</div>")
	if innerStart < 0 || innerEnd <= innerStart {
		t.Fatalf("malformed meta div:\n%s", meta)
	}
	gotMeta := strings.TrimSpace(meta[innerStart+1 : innerEnd])
	if gotMeta != wantMeta {
		t.Errorf("row 2 meta = %q, want %q", gotMeta, wantMeta)
	}

	// Row 3: expense-labels present iff project or tags exist.
	wantLabels := exp.projectName != "" || len(exp.tags) > 0
	if wantLabels {
		labelsIdx, labels := extractBillCardDiv(t, rowHTML, "expense-labels")
		if !(headIdx < metaIdx && metaIdx < labelsIdx && labelsIdx < mainIdx && mainIdx < secIdx) {
			t.Errorf("5-row DOM order wrong: head=%d meta=%d labels=%d main=%d sec=%d\n%s", headIdx, metaIdx, labelsIdx, mainIdx, secIdx, rowHTML)
		}
		projIdx := strings.Index(labels, `class="expense-project"`)
		tagsIdx := strings.Index(labels, `class="tag-chips"`)
		if exp.projectName != "" {
			if projIdx < 0 {
				t.Errorf("missing expense-project in row 3:\n%s", labels)
			}
			mustContain(t, labels,
				`aria-label="`+esc(tr.T("expense.project_aria", "name", exp.projectName))+`"`,
				`>`+esc(exp.projectName)+`</span>`,
			)
		} else if projIdx >= 0 {
			t.Errorf("unexpected expense-project in row 3:\n%s", labels)
		}
		if len(exp.tags) > 0 {
			if tagsIdx < 0 {
				t.Errorf("missing tag-chips in row 3:\n%s", labels)
			}
			if exp.projectName != "" && !(projIdx < tagsIdx) {
				t.Errorf("project must precede tag-chips:\n%s", labels)
			}
			lastPos := tagsIdx
			for _, tg := range exp.tags {
				chip := `<li class="tag-chip">` + esc(tg) + `</li>`
				pos := strings.Index(labels, chip)
				if pos < 0 || pos <= lastPos {
					t.Errorf("tag chip %q missing or out of order in row 3:\n%s", tg, labels)
				}
				lastPos = pos
			}
		} else if tagsIdx >= 0 {
			t.Errorf("unexpected tag-chips in row 3:\n%s", labels)
		}
	} else {
		if hasBillCardDiv(rowHTML, "expense-labels") {
			t.Errorf("unexpected expense-labels when bill has no project or tags:\n%s", rowHTML)
		}
		if !(headIdx < metaIdx && metaIdx < mainIdx && mainIdx < secIdx) {
			t.Errorf("4-row (no labels) DOM order wrong: head=%d meta=%d main=%d sec=%d\n%s", headIdx, metaIdx, mainIdx, secIdx, rowHTML)
		}
	}

	// Row 4: Delete first (left, quiet, icon-delete), Mark paid second (right, filled, active only).
	delAction := `action="/bills/` + id + `/delete"`
	payHref := `href="/bills/` + id + `/pay"`
	delIdx := strings.Index(mainActions, delAction)
	if delIdx < 0 {
		t.Errorf("Delete form missing from row 4:\n%s", mainActions)
	}
	mustContain(t, mainActions,
		`hx-post="/bills/`+id+`/delete"`,
		`hx-confirm="`+esc(tr.T("bills.delete_confirm", "name", name))+`"`,
		`hx-target="#bill-row-`+id+`"`,
		`hx-swap="outerHTML"`,
		`aria-label="`+esc(tr.T("bills.delete_aria", "name", name))+`"`,
		`class="secondary outline btn-compact"`,
		`class="icon"`,
		esc(tr.T("bills.delete")),
	)
	if exp.active {
		payIdx := strings.Index(mainActions, payHref)
		if payIdx < 0 {
			t.Errorf("Mark paid missing from row 4 for active bill:\n%s", mainActions)
		} else if !(delIdx < payIdx) {
			t.Errorf("Delete must come before Mark paid in row 4: del=%d pay=%d\n%s", delIdx, payIdx, mainActions)
		}
		mustContain(t, mainActions,
			`hx-get="/bills/`+id+`/pay"`,
			`hx-target="#bill-row-`+id+`"`,
			`hx-swap="outerHTML"`,
			`aria-label="`+esc(tr.T("bills.mark_paid_aria", "name", name))+`"`,
			`>`+esc(tr.T("bills.mark_paid"))+`</a>`,
		)
		// Mark paid must be filled (btn-compact without secondary or outline).
		payTagStart := strings.LastIndex(mainActions[:payIdx+1], "<a")
		payTagEnd := payTagStart + strings.Index(mainActions[payTagStart:], ">") + 1
		payTag := mainActions[payTagStart:payTagEnd]
		m := reAnchorClass.FindStringSubmatch(payTag)
		if m == nil {
			t.Fatalf("Mark paid anchor missing class:\n%s", payTag)
		}
		classes := strings.Fields(m[1])
		hasCompact := false
		for _, c := range classes {
			if c == "btn-compact" {
				hasCompact = true
			}
			if c == "secondary" || c == "outline" {
				t.Errorf("Mark paid must be filled (no %q class): %s", c, payTag)
			}
		}
		if !hasCompact {
			t.Errorf("Mark paid must have btn-compact class: %s", payTag)
		}
	} else {
		mustNotContain(t, mainActions, "/pay", esc(tr.T("bills.mark_paid")))
	}
	// Row 4 must hold no secondary actions.
	mustNotContain(t, mainActions, "/skip", "/edit", "/pause", "/resume", `href="/bills/`+id+`"`)

	// Row 5: Skip (if active && CanSkip), History, Edit, Pause (active) or Resume (paused, not settled).
	// Mark paid and Delete must never appear in row 5.
	mustNotContain(t, secActions, "/pay", "/delete", esc(tr.T("bills.mark_paid")), esc(tr.T("bills.delete")))

	skipIdx := strings.Index(secActions, `action="/bills/`+id+`/skip"`)
	histIdx := strings.Index(secActions, `href="/bills/`+id+`"`)
	editIdx := strings.Index(secActions, `href="/bills/`+id+`/edit"`)
	pauseIdx := strings.Index(secActions, `action="/bills/`+id+`/pause"`)
	resumeIdx := strings.Index(secActions, `action="/bills/`+id+`/resume"`)

	if histIdx < 0 {
		t.Errorf("History missing from row 5:\n%s", secActions)
	}
	if editIdx < 0 {
		t.Errorf("Edit missing from row 5:\n%s", secActions)
	}
	if !(histIdx < editIdx) {
		t.Errorf("History must precede Edit in row 5: hist=%d edit=%d\n%s", histIdx, editIdx, secActions)
	}
	mustContain(t, secActions,
		`aria-label="`+esc(tr.T("bills.history_aria", "name", name))+`"`,
		`>`+esc(tr.T("bills.history_link"))+`</a>`,
		`hx-get="/bills/`+id+`/edit"`,
		`hx-target="#bill-row-`+id+`"`,
		`hx-swap="outerHTML"`,
		`aria-label="`+esc(tr.T("bills.edit_aria", "name", name))+`"`,
		esc(tr.T("bills.edit")),
	)

	if exp.active && exp.canSkip {
		if skipIdx < 0 || !(skipIdx < histIdx) {
			t.Errorf("Skip must precede History in row 5: skip=%d hist=%d\n%s", skipIdx, histIdx, secActions)
		}
		mustContain(t, secActions,
			`hx-post="/bills/`+id+`/skip"`,
			`hx-confirm="`+esc(exp.skipConfirm)+`"`,
			`hx-target="#bills-body"`,
			`hx-swap="outerHTML"`,
			`<input type="hidden" name="due" value="`+exp.dueDate+`">`,
			`aria-label="`+esc(tr.T("bills.skip_aria", "name", name))+`"`,
			esc(tr.T("bills.skip")),
		)
	} else if skipIdx >= 0 {
		t.Errorf("unexpected Skip in row 5:\n%s", secActions)
	}

	switch {
	case exp.active:
		if pauseIdx < 0 || !(editIdx < pauseIdx) {
			t.Errorf("Pause must follow Edit in row 5 for active bill: edit=%d pause=%d\n%s", editIdx, pauseIdx, secActions)
		}
		if resumeIdx >= 0 {
			t.Errorf("unexpected Resume for active bill:\n%s", secActions)
		}
		mustContain(t, secActions,
			`hx-post="/bills/`+id+`/pause"`,
			`hx-target="#bills-body"`,
			`hx-swap="outerHTML"`,
			`aria-label="`+esc(tr.T("bills.pause_aria", "name", name))+`"`,
			esc(tr.T("bills.pause")),
		)
	case !exp.settled:
		if resumeIdx < 0 || !(editIdx < resumeIdx) {
			t.Errorf("Resume must follow Edit in row 5 for paused bill: edit=%d resume=%d\n%s", editIdx, resumeIdx, secActions)
		}
		if pauseIdx >= 0 {
			t.Errorf("unexpected Pause for paused bill:\n%s", secActions)
		}
		mustContain(t, secActions,
			`hx-post="/bills/`+id+`/resume"`,
			`hx-target="#bills-body"`,
			`hx-swap="outerHTML"`,
			`aria-label="`+esc(tr.T("bills.resume_aria", "name", name))+`"`,
			`class="icon"`,
			esc(tr.T("bills.resume")),
		)
	default:
		if pauseIdx >= 0 || resumeIdx >= 0 {
			t.Errorf("settled bill must have neither Pause nor Resume:\n%s", secActions)
		}
	}

	// Action parity: exact set of links and forms matches pre-NS-097 contract per state.
	gotHrefs, gotActions := extractActionsSet(rowHTML)
	var wantHrefs, wantActions []string
	wantHrefs = append(wantHrefs, "/bills/"+id, "/bills/"+id+"/edit")
	if exp.active {
		wantHrefs = append(wantHrefs, "/bills/"+id+"/pay")
	}
	wantActions = append(wantActions, "/bills/"+id+"/delete")
	if exp.active {
		wantActions = append(wantActions, "/bills/"+id+"/pause")
		if exp.canSkip {
			wantActions = append(wantActions, "/bills/"+id+"/skip")
		}
	} else if !exp.settled {
		wantActions = append(wantActions, "/bills/"+id+"/resume")
	}
	sort.Strings(wantHrefs)
	sort.Strings(wantActions)
	if !reflect.DeepEqual(gotHrefs, wantHrefs) {
		t.Errorf("row hrefs = %v, want %v", gotHrefs, wantHrefs)
	}
	if !reflect.DeepEqual(gotActions, wantActions) {
		t.Errorf("row form actions = %v, want %v", gotActions, wantActions)
	}
}

func TestBillsFiveRowCardEnAndTa(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	proj := b.project("House Upgrade")

	resolved, err := b.lsvc.ResolveTags(t.Context(), b.acc, []string{"home", "utility", "auto-debit"})
	if err != nil {
		t.Fatal(err)
	}
	tagIDs := make([]string, len(resolved))
	for i, tg := range resolved {
		tagIDs[i] = tg.ID
	}

	overdue := b.createBill(bills.Input{
		Name:          "Rent",
		Amount:        "12000",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-09",
		PaymentMethod: "upi",
		Note:          "Owner UPI",
	})
	dueSoon := b.createBill(bills.Input{
		Name:      "Internet",
		Amount:    "999",
		Cycle:     bills.CycleMonthly,
		DueDate:   "2026-12-12",
		ProjectID: proj.ID,
		TagIDs:    tagIDs,
	})
	upcoming := b.createBill(bills.Input{
		Name:    "Insurance",
		Amount:  "4500",
		Cycle:   bills.CycleYearly,
		DueDate: "2026-12-25",
	})
	oneTime := b.createBill(bills.Input{
		Name:    "Passport",
		Amount:  "1500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-18",
		Note:    "One-time fee",
	})
	paused := b.createBill(bills.Input{
		Name:    "Club",
		Amount:  "800",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}
	settled := b.createBill(bills.Input{
		Name:    "Deposit",
		Amount:  "2500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-11",
	})
	b.call("en", http.MethodPost, "/bills/"+settled.ID+"/pay", url.Values{
		"amount":      {"2500"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-11"},
	}, true, http.StatusOK, nil)

	const catName = "Bills & Utilities"

	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			tr := b.tr(lang)
			b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				assertBillCardStructure(t, tr, billRowHTML(t, body, overdue.ID), overdue.ID, overdue.Name, billCardExpect{
					badgeKind:   "overdue",
					badgeKey:    "bills.status_overdue",
					dueText:     tr.T("bills.overdue_since", "date", formatDateLongTest(tr, "2026-12-09")),
					catName:     catName,
					cycleKey:    "bills.cycle.monthly",
					paymentKey:  "payment.upi",
					note:        "Owner UPI",
					active:      true,
					canSkip:     true,
					skipConfirm: tr.T("bills.skip_confirm", "name", overdue.Name, "date", formatDateLongTest(tr, "2027-01-09")),
					dueDate:     "2026-12-09",
				})
				assertBillCardStructure(t, tr, billRowHTML(t, body, dueSoon.ID), dueSoon.ID, dueSoon.Name, billCardExpect{
					badgeKind:   "due-soon",
					badgeKey:    "bills.status_due_soon",
					dueText:     tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-12")),
					catName:     catName,
					cycleKey:    "bills.cycle.monthly",
					projectName: "House Upgrade",
					tags:        []string{"auto-debit", "home", "utility"},
					active:      true,
					canSkip:     true,
					skipConfirm: tr.T("bills.skip_confirm", "name", dueSoon.Name, "date", formatDateLongTest(tr, "2027-01-12")),
					dueDate:     "2026-12-12",
				})
				assertBillCardStructure(t, tr, billRowHTML(t, body, upcoming.ID), upcoming.ID, upcoming.Name, billCardExpect{
					badgeKind:   "upcoming",
					badgeKey:    "bills.status_upcoming",
					dueText:     tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-25")),
					catName:     catName,
					cycleKey:    "bills.cycle.yearly",
					active:      true,
					canSkip:     true,
					skipConfirm: tr.T("bills.skip_confirm", "name", upcoming.Name, "date", formatDateLongTest(tr, "2027-12-25")),
					dueDate:     "2026-12-25",
				})
				assertBillCardStructure(t, tr, billRowHTML(t, body, oneTime.ID), oneTime.ID, oneTime.Name, billCardExpect{
					badgeKind: "upcoming",
					badgeKey:  "bills.status_upcoming",
					dueText:   tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-18")),
					catName:   catName,
					cycleKey:  "bills.cycle.once",
					note:      "One-time fee",
					active:    true,
					canSkip:   false,
				})
				assertBillCardStructure(t, tr, billRowHTML(t, body, paused.ID), paused.ID, paused.Name, billCardExpect{
					badgeKind: "paused",
					badgeKey:  "bills.status_paused",
					dueText:   tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-15")),
					catName:   catName,
					cycleKey:  "bills.cycle.monthly",
					active:    false,
					settled:   false,
				})
				assertBillCardStructure(t, tr, billRowHTML(t, body, settled.ID), settled.ID, settled.Name, billCardExpect{
					badgeKind: "settled",
					badgeKey:  "bills.status_settled",
					dueText:   tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-11")),
					catName:   catName,
					cycleKey:  "bills.cycle.once",
					active:    false,
					settled:   true,
				})

				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, true)
				}
			})
		})
	}
}

func TestBillsCardFocusAndUnchangedSurfaces(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := b.createBill(bills.Input{
		Name:    "Water",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})

	// Pause moves focus to Resume button in row 5.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pause", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		row := billRowHTML(t, body, bill.ID)
		_, sec := extractBillCardDiv(t, row, "bill-row-secondary-actions")
		if !regexp.MustCompile(`(?s)action="/bills/` + regexp.QuoteMeta(bill.ID) + `/resume".*?<button[^>]*autofocus`).MatchString(sec) {
			t.Errorf("Resume button lost autofocus after Pause:\n%s", sec)
		}
	})

	// Resume moves focus to Edit link in row 5.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/resume", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		row := billRowHTML(t, body, bill.ID)
		_, sec := extractBillCardDiv(t, row, "bill-row-secondary-actions")
		if !regexp.MustCompile(`(?s)<a\b[^>]*href="/bills/` + regexp.QuoteMeta(bill.ID) + `/edit"[^>]*autofocus`).MatchString(sec) {
			t.Errorf("Edit link lost autofocus after Resume:\n%s", sec)
		}
	})

	// Dashboard Due soon block still uses its own legacy bill-row-top/bottom/actions markup.
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="bill-row-top"`, `class="bill-row-bottom"`, `class="bill-actions"`)
		mustNotContain(t, body, `bill-row-main-actions`, `bill-row-secondary-actions`)
	})

	// Bill detail page still uses bill-detail-actions.
	b.call("en", http.MethodGet, "/bills/"+bill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="bill-actions bill-detail-actions"`)
		mustNotContain(t, body, `bill-row-main-actions`, `bill-row-secondary-actions`)
	})
}
