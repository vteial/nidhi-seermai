package ui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// headerSeparator joins the parts of the Ledger result header (V1X-SHELL.md
// LF-9). It is punctuation, not a translated string.
const headerSeparator = " · "

type ledgerResultsView struct {
	TotalFormatted string
	Count          int
	// HeaderParts are the filter names before the count: range, category,
	// #tag and search chip, in that order (LF-9).
	HeaderParts []string
	// Chips are the removable extra filters, rendered inside the sticky header block.
	Chips       []ledgerChipView
	Groups      []dateGroupView
	LoadMoreURL string
	// Sort control (LF-10): the link flips the direction and keeps the rest.
	SortHref  string
	SortText  string
	SortAria  string
	SortArrow string
	// ExportURL is the /export.csv link carrying the filter on screen (EX-1, EX-2).
	ExportURL string
}

type ledgerRangeView struct {
	From        string
	To          string
	ErrorKey    string
	InvalidFrom bool
	InvalidTo   bool
}

// ledgerAmountView is what the Min and Max amount inputs show: the text as
// typed, and the message key beside each field when the text is not valid (AM-3).
type ledgerAmountView struct {
	Min       string
	Max       string
	MinErrKey string
	MaxErrKey string
}

func (v ledgerAmountView) hasError() bool { return v.MinErrKey != "" || v.MaxErrKey != "" }

// amountViewFromFilter shows the bounds of a valid filter in canonical rupee text.
func amountViewFromFilter(f ledger.ListFilter) ledgerAmountView {
	var v ledgerAmountView
	if f.MinMinor != nil {
		v.Min = money.FormValue(*f.MinMinor)
	}
	if f.MaxMinor != nil {
		v.Max = money.FormValue(*f.MaxMinor)
	}
	return v
}

// parseAmountBounds reads the typed Min and Max (AM-1 to AM-3). Blank means no
// bound. A bound that is not an amount is dropped and reported beside its field.
// When Min is more than Max, both bounds are dropped and the message goes beside
// Min. The returned pointers are the bounds that may be applied to the query.
func parseAmountBounds(minRaw, maxRaw string) (minMinor, maxMinor *int64, view ledgerAmountView) {
	view.Min = strings.TrimSpace(minRaw)
	view.Max = strings.TrimSpace(maxRaw)
	if view.Min != "" {
		if n, err := money.Parse(view.Min); err != nil {
			view.MinErrKey = amountParseErrorKey(err)
		} else {
			minMinor = &n
		}
	}
	if view.Max != "" {
		if n, err := money.Parse(view.Max); err != nil {
			view.MaxErrKey = amountParseErrorKey(err)
		} else {
			maxMinor = &n
		}
	}
	if minMinor != nil && maxMinor != nil && *minMinor > *maxMinor {
		view.MinErrKey = "error.amount_filter.min_over_max"
		minMinor, maxMinor = nil, nil
	}
	return minMinor, maxMinor, view
}

func amountParseErrorKey(err error) string {
	var pe *money.ParseError
	if errors.As(err, &pe) {
		return moneyReasonKey(pe.Reason)
	}
	return "error.amount.invalid_char"
}

type ledgerPickView struct {
	Label   string
	Href    string
	Current bool
}

type ledgerChipView struct {
	Label       string
	RemoveLabel string
	Href        string
}

type ledgerPageView struct {
	Range            ledgerRangeView
	DefaultFrom      string
	DefaultTo        string
	Sort             string
	Picks            []ledgerPickView
	Categories       []ledger.Category
	SelectedCategory string
	Tags             []ledger.TagCount
	SelectedTag      string
	Projects         []ledger.ProjectSummary
	SelectedProject  string
	Query            string
	MoreCount        int
	Amount           ledgerAmountView
	Results          ledgerResultsView
	SavedFilters     savedFiltersView
}

// ledgerLinkParams is the set of /ledger query parameters a link can carry.
// Sort is written only when it is "asc" (desc is the default).
type ledgerLinkParams struct {
	From, To, Sort, Category, Tag, Project, Q string
	// Min and Max are canonical rupee text (money.FormValue), empty when unset.
	Min, Max string
}

func linkParamsFromFilter(f ledger.ListFilter) ledgerLinkParams {
	av := amountViewFromFilter(f)
	return ledgerLinkParams{
		Min:      av.Min,
		Max:      av.Max,
		From:     f.From,
		To:       f.To,
		Sort:     ledger.NormalizeSort(f.Sort),
		Category: f.CategoryID,
		Tag:      f.TagID,
		Project:  f.ProjectID,
		Q:        f.Query,
	}
}

func (p ledgerLinkParams) values() url.Values {
	v := url.Values{}
	if p.From != "" {
		v.Set("from", p.From)
	}
	if p.To != "" {
		v.Set("to", p.To)
	}
	if p.Sort == ledger.SortAsc {
		v.Set("sort", ledger.SortAsc)
	}
	if p.Category != "" {
		v.Set("category", p.Category)
	}
	if p.Tag != "" {
		v.Set("tag", p.Tag)
	}
	if p.Project != "" {
		v.Set("project", p.Project)
	}
	if p.Q != "" {
		v.Set("q", p.Q)
	}
	if p.Min != "" {
		v.Set("min", p.Min)
	}
	if p.Max != "" {
		v.Set("max", p.Max)
	}
	return v
}

func (p ledgerLinkParams) URL() string {
	if enc := p.values().Encode(); enc != "" {
		return "/ledger?" + enc
	}
	return "/ledger"
}

func buildLoadMoreURL(f ledger.ListFilter, cursor, lastDate string) string {
	v := linkParamsFromFilter(f).values()
	v.Set("cursor", cursor)
	if lastDate != "" {
		v.Set("last_date", lastDate)
	}
	return "/ledger?" + v.Encode()
}

// ledgerPicks computes the six quick-pick links in APP_TZ (LF-3). The pick that
// equals the range on screen is marked current.
func ledgerPicks(tr *i18n.Translator, now time.Time, active ledger.ListFilter) []ledgerPickView {
	y, m := now.Year(), now.Month()
	first := func(year int, month time.Month) time.Time {
		return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	}
	last := func(year int, month time.Month) time.Time {
		return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	}
	type pick struct {
		key      string
		from, to time.Time
	}
	picks := []pick{
		{"ledger.period_this_month", first(y, m), last(y, m)},
		{"ledger.period_last_month", first(y, m-1), last(y, m-1)},
		{"ledger.pick_2_months", first(y, m-1), last(y, m)},
		{"ledger.pick_3_months", first(y, m-2), last(y, m)},
		{"ledger.pick_6_months", first(y, m-5), last(y, m)},
		{"ledger.period_this_year", first(y, time.January), last(y, time.December)},
	}
	base := linkParamsFromFilter(active)
	out := make([]ledgerPickView, 0, len(picks))
	for _, p := range picks {
		lp := base
		lp.From = p.from.Format(ledger.DateLayout)
		lp.To = p.to.Format(ledger.DateLayout)
		out = append(out, ledgerPickView{
			Label:   tr.T(p.key),
			Href:    lp.URL(),
			Current: lp.From == active.From && lp.To == active.To,
		})
	}
	return out
}

// formatDateLong renders 2026-12-01 as "1 Dec 2026" using the existing month
// and date.short strings.
func formatDateLong(tr *i18n.Translator, dateStr string) string {
	t, err := time.Parse(ledger.DateLayout, dateStr)
	if err != nil {
		return dateStr
	}
	return formatDateShort(tr, dateStr) + " " + strconv.Itoa(t.Year())
}

func categoryNameByID(cats []ledger.Category, id string) (string, bool) {
	for _, c := range cats {
		if c.ID == id {
			return c.Name, true
		}
	}
	return "", false
}

func tagNameByID(tags []ledger.TagCount, id string) (string, bool) {
	for _, t := range tags {
		if t.ID == id {
			return t.Name, true
		}
	}
	return "", false
}

func projectFilterLabel(tr *i18n.Translator, projects []ledger.ProjectSummary, id string) (string, bool) {
	if id == "" {
		return "", false
	}
	if id == ledger.ProjectFilterNone {
		return tr.T("ledger.filter_project_none"), true
	}
	for _, p := range projects {
		if p.ID == id {
			return p.Name, true
		}
	}
	return "", false
}

// ledgerHeaderParts builds the filter names of the result header (LF-9, PJ-11).
func ledgerHeaderParts(tr *i18n.Translator, active ledger.ListFilter, cats []ledger.Category, tags []ledger.TagCount, projects []ledger.ProjectSummary) []string {
	var parts []string
	switch {
	case active.From != "" && active.To != "":
		parts = append(parts, tr.T("ledger.period_range_both", "from", formatDateLong(tr, active.From), "to", formatDateLong(tr, active.To)))
	case active.From != "":
		parts = append(parts, tr.T("ledger.period_range_from", "from", formatDateLong(tr, active.From)))
	case active.To != "":
		parts = append(parts, tr.T("ledger.period_range_to", "to", formatDateLong(tr, active.To)))
	}
	if name, ok := categoryNameByID(cats, active.CategoryID); ok && active.CategoryID != "" {
		parts = append(parts, name)
	}
	if name, ok := tagNameByID(tags, active.TagID); ok && active.TagID != "" {
		parts = append(parts, "#"+name)
	}
	if label, ok := projectFilterLabel(tr, projects, active.ProjectID); ok {
		parts = append(parts, label)
	}
	if label, ok := amountChipLabel(tr, active); ok {
		parts = append(parts, label)
	}
	if q := strings.TrimSpace(active.Query); q != "" {
		parts = append(parts, tr.T("ledger.search_chip", "q", q))
	}
	return parts
}

// amountChipLabel is the text of the amount chip and of the result line (AM-4).
func amountChipLabel(tr *i18n.Translator, f ledger.ListFilter) (string, bool) {
	switch {
	case f.MinMinor != nil && f.MaxMinor != nil:
		return tr.T("ledger.amount_chip_range", "min", money.Format(*f.MinMinor, money.List), "max", money.Format(*f.MaxMinor, money.List)), true
	case f.MinMinor != nil:
		return tr.T("ledger.amount_chip_min", "amount", money.Format(*f.MinMinor, money.List)), true
	case f.MaxMinor != nil:
		return tr.T("ledger.amount_chip_max", "amount", money.Format(*f.MaxMinor, money.List)), true
	}
	return "", false
}

// ledgerChips lists one removable chip per active extra filter (LF-6, PJ-11). The
// date range is not a chip.
func ledgerChips(tr *i18n.Translator, active ledger.ListFilter, cats []ledger.Category, tags []ledger.TagCount, projects []ledger.ProjectSummary) []ledgerChipView {
	var chips []ledgerChipView
	base := linkParamsFromFilter(active)
	if name, ok := categoryNameByID(cats, active.CategoryID); ok && active.CategoryID != "" {
		lp := base
		lp.Category = ""
		chips = append(chips, ledgerChipView{Label: name, RemoveLabel: tr.T("ledger.chip_remove_aria", "name", name), Href: lp.URL()})
	}
	if name, ok := tagNameByID(tags, active.TagID); ok && active.TagID != "" {
		lp := base
		lp.Tag = ""
		chips = append(chips, ledgerChipView{Label: "#" + name, RemoveLabel: tr.T("ledger.chip_remove_aria", "name", name), Href: lp.URL()})
	}
	if label, ok := projectFilterLabel(tr, projects, active.ProjectID); ok {
		lp := base
		lp.Project = ""
		chips = append(chips, ledgerChipView{Label: label, RemoveLabel: tr.T("ledger.chip_remove_aria", "name", label), Href: lp.URL()})
	}
	if label, ok := amountChipLabel(tr, active); ok {
		lp := base
		lp.Min, lp.Max = "", ""
		chips = append(chips, ledgerChipView{Label: label, RemoveLabel: tr.T("ledger.chip_remove_aria", "name", label), Href: lp.URL()})
	}
	if q := strings.TrimSpace(active.Query); q != "" {
		lp := base
		lp.Q = ""
		label := tr.T("ledger.search_chip", "q", q)
		chips = append(chips, ledgerChipView{Label: label, RemoveLabel: tr.T("ledger.chip_remove_aria", "name", label), Href: lp.URL()})
	}
	return chips
}

// ledgerRowsView builds the part of the results that Load more also needs.
func ledgerRowsView(tr *i18n.Translator, res ledger.ListResult, active ledger.ListFilter, lastDate string) ledgerResultsView {
	groups, pageLastDate := groupRowsByDate(tr, res.Entries, lastDate)
	loadMoreURL := ""
	if res.NextCursor != "" {
		loadMoreURL = buildLoadMoreURL(active, res.NextCursor, pageLastDate)
	}
	return ledgerResultsView{
		TotalFormatted: money.Format(res.TotalMinor, money.List),
		Count:          res.Count,
		Groups:         groups,
		LoadMoreURL:    loadMoreURL,
	}
}

// ledgerSortControl fills the sort link of the result header (LF-10).
func ledgerSortControl(tr *i18n.Translator, v *ledgerResultsView, active ledger.ListFilter) {
	lp := linkParamsFromFilter(active)
	if lp.Sort == ledger.SortAsc {
		v.SortText = tr.T("ledger.sort_oldest")
		v.SortAria = tr.T("ledger.sort_to_newest_aria")
		v.SortArrow = "↑"
		lp.Sort = ledger.SortDesc
	} else {
		v.SortText = tr.T("ledger.sort_newest")
		v.SortAria = tr.T("ledger.sort_to_oldest_aria")
		v.SortArrow = "↓"
		lp.Sort = ledger.SortAsc
	}
	v.SortHref = lp.URL()
}

// ledgerRequiredError reports the empty-bound error for a submitted form
// (f=1) that has exactly one of From and To (LF-4).
func ledgerRequiredError(marker bool, from, to string) (string, bool) {
	if !marker || (from == "") == (to == "") {
		return "", false
	}
	if from == "" {
		return "error.range.from_required", true
	}
	return "error.range.to_required", true
}

func (h *Handler) handleLedgerGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	q := e.Request.URL.Query()
	form := listFilterFromValues(q)
	cursor := q.Get("cursor")
	lastDate := q.Get("last_date")
	marker := q.Get("f") == "1"
	_, _, amount := parseAmountBounds(q.Get("min"), q.Get("max"))

	if key, bad := ledgerRequiredError(marker, form.From, form.To); bad {
		rv := ledgerRangeView{From: form.From, To: form.To, ErrorKey: key, InvalidFrom: form.From == "", InvalidTo: form.To == ""}
		return h.renderLedgerWithRangeError(e, ctx, svc, sess.AccountID, form, rv, amount)
	}
	if rangeErr := ledger.ValidateDateRange(form.From, form.To); rangeErr != nil {
		return h.renderLedgerWithRangeError(e, ctx, svc, sess.AccountID, form, ledgerRangeViewFromError(form.From, form.To, rangeErr), amount)
	}

	active := resolveLedgerRange(svc, form)
	var tags []ledger.TagCount
	var tagsLoaded bool
	if active.TagID != "" {
		var err error
		active.TagID, tags, err = normalizeTagFilter(ctx, svc, sess.AccountID, active.TagID)
		if err != nil {
			return h.internalError(e, err)
		}
		tagsLoaded = true
	}
	var projects []ledger.ProjectSummary
	var projectsLoaded bool
	if active.ProjectID != "" {
		var err error
		active.ProjectID, projects, err = normalizeProjectFilter(ctx, svc, sess.AccountID, active.ProjectID)
		if err != nil {
			return h.internalError(e, err)
		}
		projectsLoaded = true
	}
	res, active, cursor, err := listWithFallback(ctx, svc, sess.AccountID, active, cursor, ledger.DefaultPageSize)
	if err != nil {
		return h.internalError(e, err)
	}
	if cursor == "" {
		lastDate = ""
	}
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	// htmx "Load more" appends the next page of rows and the updated button.
	if isHTMX(e.Request) && cursor != "" {
		return h.renderer.renderPartial(e, http.StatusOK, "ledger_page_rows", ledgerRowsView(tr, res, active, lastDate))
	}
	// A bad amount is reported beside its field. The list is the one without
	// the invalid bound(s), so it is never an empty result (AM-3).
	status := http.StatusOK
	if amount.hasError() {
		status = http.StatusUnprocessableEntity
	}
	return h.renderLedgerPage(e, ledgerPageModel{
		Status:         status,
		Amount:         amount,
		Account:        sess.AccountID,
		Form:           active,
		Range:          ledgerRangeView{From: active.From, To: active.To},
		Active:         active,
		Res:            res,
		LastDate:       lastDate,
		Tags:           tags,
		TagsLoaded:     tagsLoaded,
		Projects:       projects,
		ProjectsLoaded: projectsLoaded,
	})
}

// resolveLedgerRange makes the date range explicit (default month, month
// conversion). A bad month falls back to the current month.
func resolveLedgerRange(svc *ledger.Service, f ledger.ListFilter) ledger.ListFilter {
	out, err := svc.ResolveRange(f)
	if err != nil {
		f.Month = ""
		out, _ = svc.ResolveRange(f)
	}
	return out
}

// renderLedgerWithRangeError answers 422 with the range error and keeps the
// previous results: the filter of the page the request came from, or the
// default month when there is none.
func (h *Handler) renderLedgerWithRangeError(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, submitted ledger.ListFilter, rangeView ledgerRangeView, amount ledgerAmountView) error {
	fallback := previousLedgerFilter(e.Request)
	usePrev := (fallback.Month != "" || fallback.From != "" || fallback.To != "" || fallback.CategoryID != "" || fallback.TagID != "" || fallback.ProjectID != "" || fallback.Query != "" || fallback.MinMinor != nil || fallback.MaxMinor != nil) &&
		ledger.ValidateDateRange(fallback.From, fallback.To) == nil
	if !usePrev {
		fallback = submitted
		fallback.From = ""
		fallback.To = ""
		fallback.Month = ""
	}
	fallback = resolveLedgerRange(svc, fallback)

	var tags []ledger.TagCount
	var tagsLoaded bool
	if fallback.TagID != "" {
		var err error
		fallback.TagID, tags, err = normalizeTagFilter(ctx, svc, accountID, fallback.TagID)
		if err != nil {
			return h.internalError(e, err)
		}
		tagsLoaded = true
	}
	var projects []ledger.ProjectSummary
	var projectsLoaded bool
	if fallback.ProjectID != "" {
		var err error
		fallback.ProjectID, projects, err = normalizeProjectFilter(ctx, svc, accountID, fallback.ProjectID)
		if err != nil {
			return h.internalError(e, err)
		}
		projectsLoaded = true
	}
	res, fallback, _, err := listWithFallback(ctx, svc, accountID, fallback, "", ledger.DefaultPageSize)
	if err != nil {
		return h.internalError(e, err)
	}

	// The form keeps the submitted extras and sort.
	form := submitted
	if form.TagID != "" {
		if !tagsLoaded {
			var tagErr error
			form.TagID, tags, tagErr = normalizeTagFilter(ctx, svc, accountID, form.TagID)
			if tagErr != nil {
				return h.internalError(e, tagErr)
			}
			tagsLoaded = true
		} else if !hasTagID(tags, form.TagID) {
			form.TagID = ""
		}
	}
	if form.ProjectID != "" {
		if !projectsLoaded {
			var projErr error
			form.ProjectID, projects, projErr = normalizeProjectFilter(ctx, svc, accountID, form.ProjectID)
			if projErr != nil {
				return h.internalError(e, projErr)
			}
			projectsLoaded = true
		} else if form.ProjectID != ledger.ProjectFilterNone && !hasProjectID(projects, form.ProjectID) {
			form.ProjectID = ""
		}
	}
	return h.renderLedgerPage(e, ledgerPageModel{
		Status:         http.StatusUnprocessableEntity,
		Amount:         amount,
		Account:        accountID,
		Form:           form,
		Range:          rangeView,
		Active:         fallback,
		Res:            res,
		Tags:           tags,
		TagsLoaded:     tagsLoaded,
		Projects:       projects,
		ProjectsLoaded: projectsLoaded,
	})
}

// ledgerPageModel is everything renderLedgerPage needs.
type ledgerPageModel struct {
	Status  int
	Account string
	// Form is the filter the form controls show (extras and sort).
	Form ledger.ListFilter
	// Range is what the From and To inputs show, with any error.
	Range ledgerRangeView
	// Amount is what the Min and Max inputs show, with any error. The zero value
	// means "show the bounds of Form".
	Amount ledgerAmountView
	// Active is the resolved filter the results were computed for.
	Active         ledger.ListFilter
	Res            ledger.ListResult
	LastDate       string
	Tags           []ledger.TagCount
	TagsLoaded     bool
	Projects       []ledger.ProjectSummary
	ProjectsLoaded bool
	Saved          *savedFiltersView
}

func (h *Handler) renderLedgerPage(e *core.RequestEvent, m ledgerPageModel) error {
	ctx := e.Request.Context()
	svc := h.ledgerService(e.App)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	// The filter lists archived categories too (active first), so entries in
	// an archived category can still be filtered. Forms keep active only.
	cats, err := svc.ListAllCategories(ctx, m.Account)
	if err != nil {
		return h.internalError(e, err)
	}
	tags := m.Tags
	if !m.TagsLoaded {
		tags, err = svc.ListTags(ctx, m.Account)
		if err != nil {
			return h.internalError(e, err)
		}
	}
	projects := m.Projects
	if !m.ProjectsLoaded {
		projects, err = svc.ListProjects(ctx, m.Account)
		if err != nil {
			return h.internalError(e, err)
		}
	}

	results := ledgerRowsView(tr, m.Res, m.Active, m.LastDate)
	results.HeaderParts = ledgerHeaderParts(tr, m.Active, cats, tags, projects)
	ledgerSortControl(tr, &results, m.Active)
	results.ExportURL = exportURL("", m.Active.From, m.Active.To, m.Active.CategoryID, m.Active.TagID, m.Active.ProjectID, m.Active.Query, m.Active.MinMinor, m.Active.MaxMinor)

	var saved savedFiltersView
	if m.Saved != nil {
		saved = *m.Saved
	} else {
		shown := m.Form
		shown.From, shown.To = m.Range.From, m.Range.To
		saved, err = h.buildSavedFiltersView(ctx, svc, tr, m.Account, shown, "")
		if err != nil {
			return h.internalError(e, err)
		}
	}

	// Chip links keep the range on screen and drop one extra filter.
	chipFilter := m.Form
	chipFilter.From, chipFilter.To = m.Active.From, m.Active.To

	results.Chips = ledgerChips(tr, chipFilter, cats, tags, projects)
	moreCount := 0
	if _, ok := categoryNameByID(cats, m.Form.CategoryID); ok && m.Form.CategoryID != "" {
		moreCount++
	}
	if m.Form.TagID != "" {
		moreCount++
	}
	if _, ok := projectFilterLabel(tr, projects, m.Form.ProjectID); ok {
		moreCount++
	}
	if strings.TrimSpace(m.Form.Query) != "" {
		moreCount++
	}
	amountView := m.Amount
	if amountView == (ledgerAmountView{}) {
		amountView = amountViewFromFilter(m.Form)
	}
	if amountView.Min != "" || amountView.Max != "" {
		moreCount++ // Min and Max count as one filter
	}

	now := svc.Clock()
	defaultFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format(ledger.DateLayout)
	defaultTo := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format(ledger.DateLayout)

	return h.renderer.render(e, m.Status, "ledger", pageData{
		TitleKey:  "ledger.title",
		ShowNav:   true,
		ActiveNav: "ledger",
		Ledger: ledgerPageView{
			Range:            m.Range,
			DefaultFrom:      defaultFrom,
			DefaultTo:        defaultTo,
			Sort:             ledger.NormalizeSort(m.Form.Sort),
			Picks:            ledgerPicks(tr, now, m.Active),
			Categories:       cats,
			SelectedCategory: m.Form.CategoryID,
			Tags:             tags,
			SelectedTag:      m.Form.TagID,
			Projects:         projects,
			SelectedProject:  m.Form.ProjectID,
			Query:            m.Form.Query,
			MoreCount:        moreCount,
			Amount:           amountView,
			Results:          results,
			SavedFilters:     saved,
		},
	})
}
