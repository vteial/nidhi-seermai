package ui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

type savedFilterRowView struct {
	ID          string
	Name        string
	PeriodLabel string
	AmountLabel string
}

type savedFilterParamsView struct {
	Month      string
	From       string
	To         string
	CategoryID string
	TagID      string
	ProjectID  string
	Query      string
	Min        string
	Max        string
}

type savedFiltersView struct {
	Rows        []savedFilterRowView
	NameValue   string
	PeriodValue string
	NameError   string
	Params      savedFilterParamsView
	Status      string
	Fragment    bool
	IncludeForm bool
}

func savedFilterParamsFromFilter(f ledger.ListFilter, resolvedMonth string) savedFilterParamsView {
	month := strings.TrimSpace(f.Month)
	if f.From == "" && f.To == "" && month == "" {
		month = resolvedMonth
	}
	if f.From != "" || f.To != "" {
		month = ""
	}
	var minStr, maxStr string
	if f.MinMinor != nil {
		minStr = money.FormValue(*f.MinMinor)
	}
	if f.MaxMinor != nil {
		maxStr = money.FormValue(*f.MaxMinor)
	}
	return savedFilterParamsView{
		Month:      month,
		From:       strings.TrimSpace(f.From),
		To:         strings.TrimSpace(f.To),
		CategoryID: strings.TrimSpace(f.CategoryID),
		TagID:      strings.TrimSpace(f.TagID),
		ProjectID:  strings.TrimSpace(f.ProjectID),
		Query:      strings.TrimSpace(f.Query),
		Min:        minStr,
		Max:        maxStr,
	}
}

func savedFilterPeriodLabel(tr *i18n.Translator, sf ledger.SavedFilter) string {
	switch sf.Period {
	case ledger.PeriodThisMonth:
		return tr.T("ledger.period_this_month")
	case ledger.PeriodLastMonth:
		return tr.T("ledger.period_last_month")
	case ledger.PeriodLast30:
		return tr.T("ledger.period_last_30")
	case ledger.PeriodLast90:
		return tr.T("ledger.period_last_90")
	case ledger.PeriodThisYear:
		return tr.T("ledger.period_this_year")
	case ledger.PeriodRange:
		if sf.FromDate != "" && sf.ToDate != "" {
			return tr.T("ledger.period_range_both", "from", sf.FromDate, "to", sf.ToDate)
		}
		if sf.FromDate != "" {
			return tr.T("ledger.period_range_from", "from", sf.FromDate)
		}
		if sf.ToDate != "" {
			return tr.T("ledger.period_range_to", "to", sf.ToDate)
		}
	}
	return ""
}

func (h *Handler) savedFilterRows(ctx context.Context, svc *ledger.Service, tr *i18n.Translator, accountID string) ([]savedFilterRowView, error) {
	list, err := svc.ListSavedFilters(ctx, accountID)
	if err != nil {
		return nil, err
	}
	rows := make([]savedFilterRowView, len(list))
	for i, sf := range list {
		amountLabel, _ := amountChipLabel(tr, ledger.ListFilter{
			MinMinor: sf.MinMinor,
			MaxMinor: sf.MaxMinor,
		})
		rows[i] = savedFilterRowView{
			ID:          sf.ID,
			Name:        sf.Name,
			PeriodLabel: savedFilterPeriodLabel(tr, sf),
			AmountLabel: amountLabel,
		}
	}
	return rows, nil
}

func (h *Handler) buildSavedFiltersView(ctx context.Context, svc *ledger.Service, tr *i18n.Translator, accountID string, filter ledger.ListFilter, resolvedMonth string) (savedFiltersView, error) {
	rows, err := h.savedFilterRows(ctx, svc, tr, accountID)
	if err != nil {
		return savedFiltersView{}, err
	}
	return savedFiltersView{
		Rows:   rows,
		Params: savedFilterParamsFromFilter(filter, resolvedMonth),
	}, nil
}

func savedFilterErrorText(tr *i18n.Translator, err error) (string, bool) {
	switch {
	case errors.Is(err, ledger.ErrSavedFilterNameRequired):
		return tr.T("error.saved_filter.required"), true
	case errors.Is(err, ledger.ErrSavedFilterNameTooLong):
		return tr.T("error.saved_filter.too_long", "max", ledger.MaxSavedFilterNameLength), true
	case errors.Is(err, ledger.ErrSavedFilterNameInvalid):
		return tr.T("error.saved_filter.invalid"), true
	case errors.Is(err, ledger.ErrSavedFilterNameDuplicate):
		return tr.T("error.saved_filter.duplicate"), true
	case errors.Is(err, ledger.ErrSavedFilterLimit):
		return tr.T("error.saved_filter.limit"), true
	case errors.Is(err, ledger.ErrSavedFilterPeriodInvalid):
		return tr.T("error.saved_filter.invalid"), true
	}
	if key := rangeErrorKey(err); key != "" {
		return tr.T(key), true
	}
	return "", false
}

// verifyAccountFilterRefs resolves catID against accountID's categories
// (including archived), tagID against accountID's tags, and projectID against
// accountID's projects (keeping "none"). Unknown or foreign IDs normalize to ""
// without error (SF-6, PJ-11, PJ-12).
func verifyAccountFilterRefs(ctx context.Context, svc *ledger.Service, accountID, catID, tagID, projectID string) (string, string, string, error) {
	catID = strings.TrimSpace(catID)
	if catID != "" {
		cats, err := svc.ListAllCategories(ctx, accountID)
		if err != nil {
			return "", "", "", err
		}
		found := false
		for _, c := range cats {
			if c.ID == catID {
				found = true
				break
			}
		}
		if !found {
			catID = ""
		}
	}

	tagID = strings.TrimSpace(tagID)
	if tagID != "" {
		var err error
		tagID, _, err = normalizeTagFilter(ctx, svc, accountID, tagID)
		if err != nil {
			return "", "", "", err
		}
	}

	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		var err error
		projectID, _, err = normalizeProjectFilter(ctx, svc, accountID, projectID)
		if err != nil {
			return "", "", "", err
		}
	}
	return catID, tagID, projectID, nil
}

// monthDateBounds returns the first and last YYYY-MM-DD dates for monthStr,
// falling back to svc.CurrentMonth() when monthStr is empty or invalid.
func monthDateBounds(svc *ledger.Service, monthStr string) (from, to string) {
	m := strings.TrimSpace(monthStr)
	t, err := time.Parse(ledger.MonthLayout, m)
	if err != nil || t.Format(ledger.MonthLayout) != m {
		m = svc.CurrentMonth()
		t, _ = time.Parse(ledger.MonthLayout, m)
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	return first.Format(ledger.DateLayout), last.Format(ledger.DateLayout)
}

func ledgerRedirectURL(svc *ledger.Service, month, from, to, categoryID, tagID, projectID, query string, minMinor, maxMinor *int64) string {
	v := url.Values{}
	if from == "" && to == "" && month == "" {
		month = svc.CurrentMonth()
	}
	applyFilterParams(v, month, from, to, categoryID, tagID, projectID, query)
	if minMinor != nil {
		v.Set("min", money.FormValue(*minMinor))
	}
	if maxMinor != nil {
		v.Set("max", money.FormValue(*maxMinor))
	}
	if enc := v.Encode(); enc != "" {
		return "/ledger?" + enc
	}
	return "/ledger"
}

func (h *Handler) handleFilterCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	ctx := e.Request.Context()
	svc := h.ledgerService(e.App)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	rawName := e.Request.FormValue("name")
	rawPeriod := strings.TrimSpace(e.Request.FormValue("period"))
	month := strings.TrimSpace(e.Request.FormValue("month"))
	from := strings.TrimSpace(e.Request.FormValue("from"))
	to := strings.TrimSpace(e.Request.FormValue("to"))
	rawCategory := strings.TrimSpace(e.Request.FormValue("category"))
	rawTag := strings.TrimSpace(e.Request.FormValue("tag"))
	rawProject := strings.TrimSpace(e.Request.FormValue("project"))
	query := strings.TrimSpace(e.Request.FormValue("q"))
	minMinor, maxMinor, _ := parseAmountBounds(e.Request.FormValue("min"), e.Request.FormValue("max"))

	verifiedCat, verifiedTag, verifiedProj, err := verifyAccountFilterRefs(ctx, svc, sess.AccountID, rawCategory, rawTag, rawProject)
	if err != nil {
		return h.internalError(e, err)
	}

	var savePeriod ledger.SavedFilterPeriod
	var saveFrom, saveTo string
	if rawPeriod == "" {
		// "As shown above": save From/To if either is filled, otherwise the whole selected month.
		savePeriod = ledger.PeriodRange
		if from != "" || to != "" {
			saveFrom = from
			saveTo = to
		} else {
			saveFrom, saveTo = monthDateBounds(svc, month)
		}
	} else {
		// Named period ignores any dates on screen.
		savePeriod = ledger.SavedFilterPeriod(rawPeriod)
	}

	created, createErr := svc.CreateSavedFilter(ctx, sess.AccountID, ledger.SavedFilterInput{
		Name:       rawName,
		Period:     savePeriod,
		FromDate:   saveFrom,
		ToDate:     saveTo,
		CategoryID: verifiedCat,
		TagID:      verifiedTag,
		ProjectID:  verifiedProj,
		Query:      query,
		MinMinor:   minMinor,
		MaxMinor:   maxMinor,
	})

	submittedFilter := ledger.ListFilter{
		Month:      month,
		From:       from,
		To:         to,
		CategoryID: verifiedCat,
		TagID:      verifiedTag,
		ProjectID:  verifiedProj,
		Query:      query,
		MinMinor:   minMinor,
		MaxMinor:   maxMinor,
	}

	if createErr == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, ledgerRedirectURL(svc, month, from, to, verifiedCat, verifiedTag, verifiedProj, query, minMinor, maxMinor))
		}
		rows, err := h.savedFilterRows(ctx, svc, tr, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		resolvedMonth := month
		if from == "" && to == "" && resolvedMonth == "" {
			resolvedMonth = svc.CurrentMonth()
		}
		return h.renderer.renderPartial(e, http.StatusOK, "saved_filters_response", savedFiltersView{
			Rows:        rows,
			Params:      savedFilterParamsFromFilter(submittedFilter, resolvedMonth),
			Status:      tr.T("ledger.saved_saved_status", "name", created.Name),
			Fragment:    true,
			IncludeForm: true,
		})
	}

	errText, ok := savedFilterErrorText(tr, createErr)
	if !ok {
		return h.internalError(e, createErr)
	}

	rows, rowsErr := h.savedFilterRows(ctx, svc, tr, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}

	resolvedMonth := month
	if from == "" && to == "" && resolvedMonth == "" {
		resolvedMonth = svc.CurrentMonth()
	}
	sfView := savedFiltersView{
		Rows:        rows,
		NameValue:   rawName,
		PeriodValue: rawPeriod,
		NameError:   errText,
		Params:      savedFilterParamsFromFilter(submittedFilter, resolvedMonth),
		Fragment:    isHTMX(e.Request),
		IncludeForm: true,
	}

	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusUnprocessableEntity, "saved_filters_response", sfView)
	}

	return h.renderLedgerWithSavedFilterError(e, ctx, svc, sess.AccountID, tr, submittedFilter, sfView)
}

func (h *Handler) renderLedgerWithSavedFilterError(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, tr *i18n.Translator, submitted ledger.ListFilter, sfView savedFiltersView) error {
	active := resolveLedgerRange(svc, submitted)
	res, active, _, err := listWithFallback(ctx, svc, accountID, active, "", ledger.DefaultPageSize)
	if err != nil {
		return h.internalError(e, err)
	}
	var tags []ledger.TagCount
	var tagsLoaded bool
	if active.TagID != "" {
		active.TagID, tags, err = normalizeTagFilter(ctx, svc, accountID, active.TagID)
		if err != nil {
			return h.internalError(e, err)
		}
		tagsLoaded = true
	}
	var projects []ledger.ProjectSummary
	var projectsLoaded bool
	if active.ProjectID != "" {
		active.ProjectID, projects, err = normalizeProjectFilter(ctx, svc, accountID, active.ProjectID)
		if err != nil {
			return h.internalError(e, err)
		}
		projectsLoaded = true
	}
	return h.renderLedgerPage(e, ledgerPageModel{
		Status:         http.StatusUnprocessableEntity,
		Account:        accountID,
		Form:           active,
		Range:          ledgerRangeView{From: active.From, To: active.To},
		Active:         active,
		Res:            res,
		Tags:           tags,
		TagsLoaded:     tagsLoaded,
		Projects:       projects,
		ProjectsLoaded: projectsLoaded,
		Saved:          &sfView,
	})
}

func (h *Handler) handleFilterApply(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	svc := h.ledgerService(e.App)

	sf, err := svc.GetSavedFilter(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	from, to, err := svc.ResolveSavedFilterRange(sf)
	if err != nil {
		return h.internalError(e, err)
	}

	catID, tagID, projID, err := verifyAccountFilterRefs(ctx, svc, sess.AccountID, sf.CategoryID, sf.TagID, sf.ProjectID)
	if err != nil {
		return h.internalError(e, err)
	}

	v := url.Values{}
	if from != "" {
		v.Set("from", from)
	}
	if to != "" {
		v.Set("to", to)
	}
	if catID != "" {
		v.Set("category", catID)
	}
	if tagID != "" {
		v.Set("tag", tagID)
	}
	if projID != "" {
		v.Set("project", projID)
	}
	if sf.MinMinor != nil {
		v.Set("min", money.FormValue(*sf.MinMinor))
	}
	if sf.MaxMinor != nil {
		v.Set("max", money.FormValue(*sf.MaxMinor))
	}
	if sf.Query != "" {
		v.Set("q", sf.Query)
	}

	target := "/ledger"
	if enc := v.Encode(); enc != "" {
		target += "?" + enc
	}
	return e.Redirect(http.StatusSeeOther, target)
}

func (h *Handler) handleFilterDelete(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	svc := h.ledgerService(e.App)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	deleted, err := svc.DeleteSavedFilter(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		prev := previousLedgerFilter(e.Request)
		target := "/ledger"
		if prev.Month != "" || prev.From != "" || prev.To != "" || prev.CategoryID != "" || prev.TagID != "" || prev.ProjectID != "" || prev.Query != "" || prev.MinMinor != nil || prev.MaxMinor != nil {
			target = ledgerRedirectURL(svc, prev.Month, prev.From, prev.To, prev.CategoryID, prev.TagID, prev.ProjectID, prev.Query, prev.MinMinor, prev.MaxMinor)
		}
		return e.Redirect(http.StatusSeeOther, target)
	}

	rows, err := h.savedFilterRows(ctx, svc, tr, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderer.renderPartial(e, http.StatusOK, "saved_filters_response", savedFiltersView{
		Rows:     rows,
		Status:   tr.T("ledger.saved_deleted_status", "name", deleted.Name),
		Fragment: true,
	})
}
