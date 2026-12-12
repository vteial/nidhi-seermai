package ui

import (
	"context"
	"errors"
	"fmt"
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

type expenseFormErrors struct {
	Amount        string
	CategoryID    string
	OccurredOn    string
	PaymentMethod string
	Note          string
	Tags          string
	TagsMax       int
	Receipt       string
	ReceiptMaxMB  int
}

type expenseFormData struct {
	Values         ledger.Input
	TagsRaw        string
	TagSuggestions []string
	Errors         expenseFormErrors
	HasErrors      bool
	Categories     []ledger.Category

	// Focus names the one element with autofocus ("" for none); Check marks
	// fields the quick-add parser was unsure about; AI is set only on forms
	// produced by /parse (or re-rendered after a failed save of such a form).
	Focus string
	Check attentionView
	AI    *aiMetaView

	// ReceiptRetry asks the user to choose the receipt file again (browsers
	// empty file inputs on a re-render); AttachHint reminds Add-page users that a
	// quick-add parse swaps the form, which drops a chosen file.
	ReceiptRetry bool
	AttachHint   bool
}

type expenseEditView struct {
	ID             string
	Values         ledger.Input
	TagsRaw        string
	TagSuggestions []string
	Errors         expenseFormErrors
	HasErrors      bool
	Categories     []ledger.Category

	HasReceipt   bool
	ReceiptRetry bool
}

type expenseRowView struct {
	ID              string
	CategoryName    string
	AmountFormatted string
	OccurredOn      string
	DateShort       string
	Note            string
	PaymentKey      string
	Tags            []string
	TagsNames       string
	ShowDate        bool
	HasReceipt      bool
	CanUndoPayment  bool
	UndoConfirm     string
}

type dateGroupView struct {
	Date    string
	Heading string
	Rows    []expenseRowView
}

type monthOptionView struct {
	Value string
	Label string
}

type ledgerResultsView struct {
	TotalFormatted string
	Groups         []dateGroupView
	LoadMoreURL    string
	// ExportURL is the /export.csv link carrying the filter on screen.
	ExportURL string
}

type ledgerRangeView struct {
	From        string
	To          string
	ErrorKey    string
	InvalidFrom bool
	InvalidTo   bool
	OOB         bool
}

type ledgerResultsWithRangeView struct {
	Results     ledgerResultsView
	Range       ledgerRangeView
	SavedParams savedFilterParamsView
}

type ledgerPageView struct {
	Months           []monthOptionView
	SelectedMonth    string
	Range            ledgerRangeView
	Categories       []ledger.Category
	SelectedCategory string
	Tags             []ledger.TagCount
	SelectedTag      string
	Query            string
	Results          ledgerResultsView
	SavedFilters     savedFiltersView
}

type expenseCreateResponseView struct {
	Form     expenseFormData
	Saved    expenseRowView
	Recent   []expenseRowView
	QuickAdd quickAddView
}

type addUndoneResponseView struct {
	Deleted expenseRowView
	Recent  []expenseRowView
}

type expenseMutationResponseView struct {
	Row            expenseRowView
	IncludeTotal   bool
	TotalFormatted string
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") != ""
}

func (h *Handler) handleAddGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	cats, err := svc.Categories(ctx, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	tags, err := h.tagSuggestions(ctx, svc, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	recentEntries, err := svc.Recent(ctx, sess.AccountID, ledger.DefaultRecentLimit)
	if err != nil {
		return h.internalError(e, err)
	}

	form := h.emptyForm(svc, cats, tags, h.defaultFormFocus())
	qa := h.quickAddFor(cats, "", "", true)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderer.render(e, http.StatusOK, "add", pageData{
		TitleKey:    "add.title",
		ShowNav:     true,
		ActiveNav:   "add",
		HideFab:     true,
		ExpenseForm: form,
		QuickAdd:    qa,
		Recent:      toRowViews(tr, recentEntries, true),
	})
}

func (h *Handler) handleExpenseCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	sub := h.readExpenseForm(e)
	defer sub.cleanup()
	in := sub.In
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	var entry ledger.Entry
	var errs expenseFormErrors
	failed := false
	if sub.ReceiptErrKey != "" {
		failed = true
		errs.Receipt = sub.ReceiptErrKey
		errs.ReceiptMaxMB = sub.ReceiptErrMaxMB
	} else {
		var err error
		entry, err = svc.Create(ctx, sess.AccountID, sess.User.Id, in)
		if err != nil {
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				return h.internalError(e, err)
			}
			failed = true
			errs = mapValidationErrors(ve)
		}
	}

	if failed {
		cats, catErr := svc.Categories(ctx, sess.AccountID)
		if catErr != nil {
			return h.internalError(e, catErr)
		}
		tags, tagErr := h.tagSuggestions(ctx, svc, sess.AccountID)
		if tagErr != nil {
			return h.internalError(e, tagErr)
		}
		formData := expenseFormData{
			Values:         in,
			TagsRaw:        sub.TagsRaw,
			TagSuggestions: tags,
			Errors:         errs,
			HasErrors:      true,
			Categories:     cats,
			Focus:          focusAmount,
			AI:             aiMetaFromInput(in),
			ReceiptRetry:   sub.FileSent && errs.Receipt == "",
			AttachHint:     h.parser != nil,
		}
		if isHTMX(e.Request) {
			return h.renderer.renderPartial(e, http.StatusUnprocessableEntity, "expense_form", formData)
		}
		// The form holds the page's single autofocus after a failed save.
		return h.renderAddPage(e, http.StatusUnprocessableEntity, svc, sess.AccountID, formData, h.quickAddFor(cats, "", "", false))
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/add")
	}

	cats, err := svc.Categories(ctx, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	tags, err := h.tagSuggestions(ctx, svc, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	recentEntries, err := svc.Recent(ctx, sess.AccountID, ledger.DefaultRecentLimit)
	if err != nil {
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	// After a save, focus returns to the quick-add box (UI-DESIGN 5.1) when it exists.
	qa := h.quickAddFor(cats, "", "", true)
	qa.OOB = true
	return h.renderer.renderPartial(e, http.StatusOK, "expense_create_response", expenseCreateResponseView{
		Form:     h.emptyForm(svc, cats, tags, h.defaultFormFocus()),
		Saved:    toRowView(tr, entry, true),
		Recent:   toRowViews(tr, recentEntries, true),
		QuickAdd: qa,
	})
}

func (h *Handler) handleLedgerGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()
	q := e.Request.URL.Query()

	filter := listFilterFromValues(q)
	cursor := q.Get("cursor")
	lastDate := q.Get("last_date")

	if rangeErr := ledger.ValidateDateRange(filter.From, filter.To); rangeErr != nil {
		rangeView := ledgerRangeViewFromError(q.Get("from"), q.Get("to"), rangeErr)
		if isHTMX(e.Request) && e.Request.Header.Get("HX-Target") == "ledger-results" {
			e.Response.Header().Set("HX-Retarget", "#ledger-range-fields")
			e.Response.Header().Set("HX-Reswap", "outerHTML")
			e.Response.Header().Set("HX-Push-Url", "false")
			return h.renderer.renderPartial(e, http.StatusUnprocessableEntity, "ledger_range_fields", rangeView)
		}
		return h.renderLedgerWithRangeError(e, ctx, svc, sess.AccountID, filter, rangeView)
	}

	var tags []ledger.TagCount
	var tagsLoaded bool
	if filter.TagID != "" {
		var err error
		filter.TagID, tags, err = normalizeTagFilter(ctx, svc, sess.AccountID, filter.TagID)
		if err != nil {
			return h.internalError(e, err)
		}
		tagsLoaded = true
	}

	res, filter, cursor, err := listWithFallback(ctx, svc, sess.AccountID, filter, cursor, ledger.DefaultPageSize)
	if err != nil {
		return h.internalError(e, err)
	}
	if cursor == "" {
		lastDate = ""
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	groups, pageLastDate := groupRowsByDate(tr, res.Entries, lastDate)

	loadMoreURL := ""
	if res.NextCursor != "" {
		loadMoreURL = buildLoadMoreURL(res.Month, filter.From, filter.To, filter.CategoryID, filter.TagID, filter.Query, res.NextCursor, pageLastDate)
	}

	resultsView := ledgerResultsView{
		TotalFormatted: money.Format(res.TotalMinor, money.List),
		Groups:         groups,
		LoadMoreURL:    loadMoreURL,
		ExportURL:      exportURL(res.Month, filter.From, filter.To, filter.CategoryID, filter.TagID, filter.Query),
	}

	// htmx "Load more" appends the next page of rows + updated button.
	if isHTMX(e.Request) && cursor != "" {
		return h.renderer.renderPartial(e, http.StatusOK, "ledger_page_rows", resultsView)
	}

	// htmx filter submit swaps #ledger-results and clears any previous range error via OOB.
	if isHTMX(e.Request) && e.Request.Header.Get("HX-Target") == "ledger-results" {
		return h.renderer.renderPartial(e, http.StatusOK, "ledger_results_with_range", ledgerResultsWithRangeView{
			Results: resultsView,
			Range: ledgerRangeView{
				From: filter.From,
				To:   filter.To,
				OOB:  true,
			},
			SavedParams: savedFilterParamsFromFilter(filter, res.Month, true),
		})
	}

	return h.renderLedgerPage(e, ctx, svc, sess.AccountID, http.StatusOK, tr, res, filter, ledgerRangeView{
		From: filter.From,
		To:   filter.To,
	}, resultsView, tags, tagsLoaded)
}

func (h *Handler) renderLedgerWithRangeError(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, submitted ledger.ListFilter, rangeView ledgerRangeView) error {
	fallbackFilter := previousLedgerFilter(e.Request)
	usePrev := (fallbackFilter.Month != "" || fallbackFilter.From != "" || fallbackFilter.To != "" || fallbackFilter.CategoryID != "" || fallbackFilter.TagID != "" || fallbackFilter.Query != "") &&
		ledger.ValidateDateRange(fallbackFilter.From, fallbackFilter.To) == nil
	if !usePrev {
		fallbackFilter = submitted
		fallbackFilter.From = ""
		fallbackFilter.To = ""
	}

	var tags []ledger.TagCount
	var tagsLoaded bool
	if fallbackFilter.TagID != "" {
		var err error
		fallbackFilter.TagID, tags, err = normalizeTagFilter(ctx, svc, accountID, fallbackFilter.TagID)
		if err != nil {
			return h.internalError(e, err)
		}
		tagsLoaded = true
	}

	res, fallbackFilter, _, err := listWithFallback(ctx, svc, accountID, fallbackFilter, "", ledger.DefaultPageSize)
	if err != nil {
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	groups, pageLastDate := groupRowsByDate(tr, res.Entries, "")
	loadMoreURL := ""
	if res.NextCursor != "" {
		loadMoreURL = buildLoadMoreURL(res.Month, fallbackFilter.From, fallbackFilter.To, fallbackFilter.CategoryID, fallbackFilter.TagID, fallbackFilter.Query, res.NextCursor, pageLastDate)
	}
	resultsView := ledgerResultsView{
		TotalFormatted: money.Format(res.TotalMinor, money.List),
		Groups:         groups,
		LoadMoreURL:    loadMoreURL,
		ExportURL:      exportURL(res.Month, fallbackFilter.From, fallbackFilter.To, fallbackFilter.CategoryID, fallbackFilter.TagID, fallbackFilter.Query),
	}

	// Keep the user's submitted non-range controls in the form while rendering the valid fallback list.
	displayFilter := submitted
	if displayFilter.TagID != "" {
		if !tagsLoaded {
			var tagErr error
			displayFilter.TagID, tags, tagErr = normalizeTagFilter(ctx, svc, accountID, displayFilter.TagID)
			if tagErr != nil {
				return h.internalError(e, tagErr)
			}
			tagsLoaded = true
		} else if !hasTagID(tags, displayFilter.TagID) {
			displayFilter.TagID = ""
		}
	}

	return h.renderLedgerPage(e, ctx, svc, accountID, http.StatusUnprocessableEntity, tr, res, displayFilter, rangeView, resultsView, tags, tagsLoaded)
}

func (h *Handler) renderLedgerPage(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, status int, tr *i18n.Translator, res ledger.ListResult, filter ledger.ListFilter, rangeView ledgerRangeView, resultsView ledgerResultsView, tags []ledger.TagCount, tagsLoaded bool) error {
	return h.renderLedgerPageWithSaved(e, ctx, svc, accountID, status, tr, res, filter, rangeView, resultsView, tags, tagsLoaded, nil)
}

func (h *Handler) renderLedgerPageWithSaved(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, status int, tr *i18n.Translator, res ledger.ListResult, filter ledger.ListFilter, rangeView ledgerRangeView, resultsView ledgerResultsView, tags []ledger.TagCount, tagsLoaded bool, savedOverride *savedFiltersView) error {
	months, err := svc.Months(ctx, accountID)
	if err != nil {
		return h.internalError(e, err)
	}
	monthOpts := make([]monthOptionView, 0, len(months))
	seenSelected := false
	for _, m := range months {
		if m == res.Month {
			seenSelected = true
		}
		monthOpts = append(monthOpts, monthOptionView{
			Value: m,
			Label: formatMonthLabel(tr, m),
		})
	}
	if !seenSelected && res.Month != "" {
		monthOpts = append([]monthOptionView{{Value: res.Month, Label: formatMonthLabel(tr, res.Month)}}, monthOpts...)
	}

	// The filter lists archived categories too (active first), so entries in
	// an archived category can still be filtered. Forms keep active only.
	cats, err := svc.ListAllCategories(ctx, accountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if !tagsLoaded {
		tags, err = svc.ListTags(ctx, accountID)
		if err != nil {
			return h.internalError(e, err)
		}
	}

	var sfView savedFiltersView
	if savedOverride != nil {
		sfView = *savedOverride
	} else {
		sfView, err = h.buildSavedFiltersView(ctx, svc, tr, accountID, filter, res.Month)
		if err != nil {
			return h.internalError(e, err)
		}
	}

	return h.renderer.render(e, status, "ledger", pageData{
		TitleKey:  "ledger.title",
		ShowNav:   true,
		ActiveNav: "ledger",
		Wide:      true,
		Ledger: ledgerPageView{
			Months:           monthOpts,
			SelectedMonth:    res.Month,
			Range:            rangeView,
			Categories:       cats,
			SelectedCategory: filter.CategoryID,
			Tags:             tags,
			SelectedTag:      filter.TagID,
			Query:            filter.Query,
			Results:          resultsView,
			SavedFilters:     sfView,
		},
	})
}

func (h *Handler) handleExpenseRowGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	svc := h.ledgerService(e.App)
	entry, err := svc.Get(e.Request.Context(), sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/ledger")
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderer.renderPartial(e, http.StatusOK, "expense_row", toRowView(tr, entry, false))
}

func (h *Handler) handleExpenseEditGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	entry, err := svc.Get(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	cats, err := svc.Categories(ctx, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	tags, err := h.tagSuggestions(ctx, svc, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}

	editView := expenseEditView{
		ID: entry.ID,
		Values: ledger.Input{
			Amount:        money.FormValue(entry.AmountMinor),
			CategoryID:    entry.CategoryID,
			OccurredOn:    entry.OccurredOn,
			PaymentMethod: entry.PaymentMethod,
			Note:          entry.Note,
		},
		TagsRaw:        formatTagsInput(entry.Tags),
		TagSuggestions: tags,
		Categories:     cats,
		HasReceipt:     entry.ReceiptName != "",
	}

	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "expense_edit_row", editView)
	}

	return h.renderer.render(e, http.StatusOK, "edit", pageData{
		TitleKey:  "expense.edit_title",
		ShowNav:   true,
		ActiveNav: "ledger",
		HideFab:   true,
		EditForm:  editView,
	})
}

func (h *Handler) handleExpenseUpdate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	sub := h.readExpenseForm(e)
	defer sub.cleanup()
	in := sub.In
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	var entry ledger.Entry
	var errs expenseFormErrors
	failed := false
	if sub.ReceiptErrKey != "" {
		// Make sure the entry exists and belongs to the caller before re-rendering.
		if _, err := svc.Get(ctx, sess.AccountID, id); err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.notFound(e)
			}
			return h.internalError(e, err)
		}
		failed = true
		errs.Receipt = sub.ReceiptErrKey
		errs.ReceiptMaxMB = sub.ReceiptErrMaxMB
	} else {
		var err error
		entry, err = svc.Update(ctx, sess.AccountID, id, in)
		if err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.notFound(e)
			}
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				return h.internalError(e, err)
			}
			failed = true
			errs = mapValidationErrors(ve)
		}
	}

	if failed {
		current, err := svc.Get(ctx, sess.AccountID, id)
		if err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.notFound(e)
			}
			return h.internalError(e, err)
		}
		cats, catErr := svc.Categories(ctx, sess.AccountID)
		if catErr != nil {
			return h.internalError(e, catErr)
		}
		tags, tagErr := h.tagSuggestions(ctx, svc, sess.AccountID)
		if tagErr != nil {
			return h.internalError(e, tagErr)
		}
		editView := expenseEditView{
			ID:             id,
			Values:         in,
			TagsRaw:        sub.TagsRaw,
			TagSuggestions: tags,
			Errors:         errs,
			HasErrors:      true,
			Categories:     cats,
			HasReceipt:     current.ReceiptName != "",
			ReceiptRetry:   sub.FileSent && errs.Receipt == "",
		}
		if isHTMX(e.Request) {
			return h.renderer.renderPartial(e, http.StatusUnprocessableEntity, "expense_edit_row", editView)
		}
		return h.renderer.render(e, http.StatusUnprocessableEntity, "edit", pageData{
			TitleKey:  "expense.edit_title",
			ShowNav:   true,
			ActiveNav: "ledger",
			HideFab:   true,
			EditForm:  editView,
		})
	}

	if isHTMX(e.Request) {
		totalFormatted, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
		if err != nil {
			return h.internalError(e, err)
		}
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return h.renderer.renderPartial(e, http.StatusOK, "expense_row_with_total", expenseMutationResponseView{
			Row:            toRowView(tr, entry, onAdd),
			IncludeTotal:   includeTotal,
			TotalFormatted: totalFormatted,
		})
	}

	return e.Redirect(http.StatusSeeOther, "/ledger")
}

func (h *Handler) handleExpenseDelete(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	deleted, err := svc.SoftDelete(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		if e.Request.URL.Query().Get("from") == "add" {
			return e.Redirect(http.StatusSeeOther, "/add")
		}
		return e.Redirect(http.StatusSeeOther, "/ledger")
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	if e.Request.URL.Query().Get("from") == "add" {
		recentEntries, err := svc.Recent(ctx, sess.AccountID, ledger.DefaultRecentLimit)
		if err != nil {
			return h.internalError(e, err)
		}
		return h.renderer.renderPartial(e, http.StatusOK, "add_undone_response", addUndoneResponseView{
			Deleted: toRowView(tr, deleted, true),
			Recent:  toRowViews(tr, recentEntries, true),
		})
	}

	totalFormatted, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderer.renderPartial(e, http.StatusOK, "expense_deleted_row_with_total", expenseMutationResponseView{
		Row:            toRowView(tr, deleted, onAdd),
		IncludeTotal:   includeTotal,
		TotalFormatted: totalFormatted,
	})
}

func (h *Handler) handleExpenseRestore(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	restored, err := svc.Restore(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}

	if e.Request.URL.Query().Get("from") == "trash" {
		return h.handleTrashRestore(e, ctx, svc, sess.AccountID, restored)
	}

	if isHTMX(e.Request) {
		totalFormatted, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
		if err != nil {
			return h.internalError(e, err)
		}
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return h.renderer.renderPartial(e, http.StatusOK, "expense_row_with_total", expenseMutationResponseView{
			Row:            toRowView(tr, restored, onAdd),
			IncludeTotal:   includeTotal,
			TotalFormatted: totalFormatted,
		})
	}

	return e.Redirect(http.StatusSeeOther, "/ledger")
}

func listFilterFromValues(q url.Values) ledger.ListFilter {
	return ledger.ListFilter{
		Month:      q.Get("month"),
		From:       strings.TrimSpace(q.Get("from")),
		To:         strings.TrimSpace(q.Get("to")),
		CategoryID: q.Get("category"),
		TagID:      strings.TrimSpace(q.Get("tag")),
		Query:      q.Get("q"),
	}
}

func rangeErrorKey(err error) string {
	switch {
	case errors.Is(err, ledger.ErrRangeFromInvalid):
		return "error.range.from_invalid"
	case errors.Is(err, ledger.ErrRangeToInvalid):
		return "error.range.to_invalid"
	case errors.Is(err, ledger.ErrRangeOrder):
		return "error.range.order"
	case errors.Is(err, ledger.ErrRangeTooWide):
		return "error.range.too_wide"
	default:
		return ""
	}
}

func ledgerRangeViewFromError(from, to string, err error) ledgerRangeView {
	rv := ledgerRangeView{
		From:     from,
		To:       to,
		ErrorKey: rangeErrorKey(err),
	}
	switch {
	case errors.Is(err, ledger.ErrRangeFromInvalid):
		rv.InvalidFrom = true
	case errors.Is(err, ledger.ErrRangeToInvalid):
		rv.InvalidTo = true
	case errors.Is(err, ledger.ErrRangeOrder), errors.Is(err, ledger.ErrRangeTooWide):
		rv.InvalidFrom = true
		rv.InvalidTo = true
	}
	return rv
}

func previousLedgerFilter(r *http.Request) ledger.ListFilter {
	for _, raw := range []string{r.Header.Get("HX-Current-URL"), r.Header.Get("Referer")} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Path != "/ledger" {
			continue
		}
		if u.Host != "" && r.Host != "" && !strings.EqualFold(u.Host, r.Host) {
			continue
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			continue
		}
		return listFilterFromValues(q)
	}
	return ledger.ListFilter{}
}

func hasTagID(tags []ledger.TagCount, id string) bool {
	for _, t := range tags {
		if t.ID == id {
			return true
		}
	}
	return false
}

// normalizeTagFilter resolves rawTag against accountID's tags. Unknown,
// deleted, or another account's tag ID normalizes to "" ("All") (TG-9).
func normalizeTagFilter(ctx context.Context, svc *ledger.Service, accountID, rawTag string) (string, []ledger.TagCount, error) {
	tags, err := svc.ListTags(ctx, accountID)
	if err != nil {
		return "", nil, err
	}
	id := strings.TrimSpace(rawTag)
	if id != "" && hasTagID(tags, id) {
		return id, tags, nil
	}
	return "", tags, nil
}

func listWithFallback(ctx context.Context, svc *ledger.Service, accountID string, filter ledger.ListFilter, cursor string, limit int) (ledger.ListResult, ledger.ListFilter, string, error) {
	res, err := svc.List(ctx, accountID, filter, cursor, limit)
	if err == nil {
		return res, filter, cursor, nil
	}
	if rangeErrorKey(err) != "" {
		filter.From = ""
		filter.To = ""
		cursor = ""
		res, err = svc.List(ctx, accountID, filter, "", limit)
		if err == nil {
			return res, filter, cursor, nil
		}
	}
	if errors.Is(err, ledger.ErrMonthInvalid) || errors.Is(err, ledger.ErrCursorInvalid) {
		// Fall back to the current month without cursor on bogus query parameters.
		if errors.Is(err, ledger.ErrMonthInvalid) {
			filter.Month = svc.CurrentMonth()
		}
		cursor = ""
		res, err = svc.List(ctx, accountID, filter, "", limit)
	}
	return res, filter, cursor, err
}

// ledgerFilterFromCurrentURL extracts the active ledger filter from htmx's HX-Current-URL header.
// If the header is absent, unparseable, or not /ledger, it falls back to the current month with
// no filters. Requests originating from /add or /trash report non-ledger so no orphan
// #ledger-total OOB swap is emitted where the total element does not exist.
func ledgerFilterFromCurrentURL(r *http.Request) (ledger.ListFilter, bool) {
	raw := strings.TrimSpace(r.Header.Get("HX-Current-URL"))
	if raw == "" {
		return ledger.ListFilter{}, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ledger.ListFilter{}, false
	}
	if u.Path == "/add" || u.Path == "/trash" {
		return ledger.ListFilter{}, true
	}
	if u.Path != "/ledger" || u.RawQuery == "" {
		return ledger.ListFilter{}, false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ledger.ListFilter{}, false
	}
	return listFilterFromValues(q), false
}

func ledgerTotalForRequest(ctx context.Context, svc *ledger.Service, accountID string, r *http.Request) (totalFormatted string, includeTotal bool, onAddPage bool, err error) {
	filter, onAdd := ledgerFilterFromCurrentURL(r)
	if onAdd {
		return "", false, true, nil
	}
	if filter.TagID != "" {
		filter.TagID, _, err = normalizeTagFilter(ctx, svc, accountID, filter.TagID)
		if err != nil {
			return "", false, false, err
		}
	}
	res, _, _, err := listWithFallback(ctx, svc, accountID, filter, "", 1)
	if err != nil {
		return "", false, false, err
	}
	return money.Format(res.TotalMinor, money.List), true, false, nil
}

func (h *Handler) notFound(e *core.RequestEvent) error {
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return e.String(http.StatusNotFound, tr.T("expense.not_found"))
}

func (h *Handler) internalError(e *core.RequestEvent, err error) error {
	h.logger.Error("ui handler error", "path", e.Request.URL.Path, "err", err)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return e.String(http.StatusInternalServerError, tr.T("error.internal"))
}

func inputFromValues(get func(string) string) ledger.Input {
	return ledger.Input{
		Amount:        get("amount"),
		CategoryID:    get("category_id"),
		OccurredOn:    get("occurred_on"),
		PaymentMethod: get("payment_method"),
		Note:          get("note"),
		Tags:          parseTagsInput(get("tags")),

		// Untrusted quick-add metadata (FR-AI8); only Create reads it.
		AISourceText:    get("ai_source_text"),
		AIConfidencePct: aiConfidenceFromForm(get("ai_confidence")),
	}
}

func mapValidationErrors(ve *ledger.ValidationError) expenseFormErrors {
	var out expenseFormErrors
	for _, f := range ve.Fields {
		switch f.Field {
		case "amount":
			out.Amount = moneyReasonKey(f.MoneyReason)
		case "category":
			switch f.Reason {
			case ledger.ReasonCategoryRequired:
				out.CategoryID = "error.category.required"
			case ledger.ReasonCategoryArchived:
				out.CategoryID = "error.category.archived"
			default:
				out.CategoryID = "error.category.invalid"
			}
		case "occurred_on":
			if f.Reason == ledger.ReasonDateRequired {
				out.OccurredOn = "error.date.required"
			} else {
				out.OccurredOn = "error.date.invalid"
			}
		case "payment_method":
			out.PaymentMethod = "error.payment_method.invalid"
		case "note":
			out.Note = "error.note.too_long"
		case "tags":
			switch f.Reason {
			case ledger.ReasonTagNameTooLong:
				out.Tags = "error.tag.too_long"
				out.TagsMax = ledger.MaxTagNameLength
			case ledger.ReasonTagsTooMany:
				out.Tags = "error.tag.too_many"
				out.TagsMax = ledger.MaxTagsPerEntry
			case ledger.ReasonTagNameRequired:
				out.Tags = "error.tag.required"
			default:
				out.Tags = "error.tag.invalid_char"
			}
		case "receipt":
			switch f.Reason {
			case ledger.ReasonReceiptPhotoTooLarge:
				out.Receipt = "error.receipt.over_max"
				out.ReceiptMaxMB = 25
			case ledger.ReasonReceiptTooLarge:
				out.Receipt = "error.receipt.over_max"
				out.ReceiptMaxMB = 5
			case ledger.ReasonReceiptPixels:
				out.Receipt = "error.receipt.pixels"
			case ledger.ReasonReceiptEmpty:
				out.Receipt = "error.receipt.empty"
			default:
				out.Receipt = "error.receipt.type"
			}
		}
	}
	return out
}

func moneyReasonKey(r money.Reason) string {
	switch r {
	case money.ReasonEmpty:
		return "error.amount.empty"
	case money.ReasonNegative:
		return "error.amount.negative"
	case money.ReasonZero:
		return "error.amount.zero"
	case money.ReasonInvalidChar:
		return "error.amount.invalid_char"
	case money.ReasonInvalidComma:
		return "error.amount.invalid_comma"
	case money.ReasonTooManyDots:
		return "error.amount.too_many_dots"
	case money.ReasonTooPrecise:
		return "error.amount.too_precise"
	case money.ReasonTooLarge:
		return "error.amount.too_large"
	default:
		return "error.amount.no_digits"
	}
}

func paymentMethodKey(pm string) string {
	switch pm {
	case "cash":
		return "payment.cash"
	case "card":
		return "payment.card"
	case "upi":
		return "payment.upi"
	case "other":
		return "payment.other"
	default:
		return ""
	}
}

func toRowView(tr *i18n.Translator, e ledger.Entry, showDate bool) expenseRowView {
	tagNames, tagsJoined := tagNamesFromEntry(e.Tags)
	return expenseRowView{
		ID:              e.ID,
		CategoryName:    e.CategoryName,
		AmountFormatted: money.Format(e.AmountMinor, money.List),
		OccurredOn:      e.OccurredOn,
		DateShort:       formatDateShort(tr, e.OccurredOn),
		Note:            e.Note,
		PaymentKey:      paymentMethodKey(e.PaymentMethod),
		Tags:            tagNames,
		TagsNames:       tagsJoined,
		ShowDate:        showDate,
		HasReceipt:      e.ReceiptName != "",
	}
}

func toRowViews(tr *i18n.Translator, entries []ledger.Entry, showDate bool) []expenseRowView {
	views := make([]expenseRowView, len(entries))
	for i, e := range entries {
		views[i] = toRowView(tr, e, showDate)
	}
	return views
}

func groupRowsByDate(tr *i18n.Translator, entries []ledger.Entry, prevDate string) ([]dateGroupView, string) {
	var groups []dateGroupView
	lastDate := prevDate

	for _, e := range entries {
		rv := toRowView(tr, e, false)
		if len(groups) == 0 || groups[len(groups)-1].Date != e.OccurredOn {
			heading := ""
			if e.OccurredOn != lastDate {
				heading = formatDateHeading(tr, e.OccurredOn)
			}
			groups = append(groups, dateGroupView{
				Date:    e.OccurredOn,
				Heading: heading,
				Rows:    []expenseRowView{rv},
			})
		} else {
			groups[len(groups)-1].Rows = append(groups[len(groups)-1].Rows, rv)
		}
		lastDate = e.OccurredOn
	}

	return groups, lastDate
}

func formatDateHeading(tr *i18n.Translator, dateStr string) string {
	t, err := time.Parse(ledger.DateLayout, dateStr)
	if err != nil {
		return dateStr
	}
	wdKey := fmt.Sprintf("weekday.short.%d", int(t.Weekday()))
	monKey := fmt.Sprintf("month.short.%02d", int(t.Month()))
	return tr.T("date.heading",
		"weekday", tr.T(wdKey),
		"day", strconv.Itoa(t.Day()),
		"month", tr.T(monKey),
	)
}

func formatDateShort(tr *i18n.Translator, dateStr string) string {
	t, err := time.Parse(ledger.DateLayout, dateStr)
	if err != nil {
		return dateStr
	}
	monKey := fmt.Sprintf("month.short.%02d", int(t.Month()))
	return tr.T("date.short",
		"day", strconv.Itoa(t.Day()),
		"month", tr.T(monKey),
	)
}

func formatMonthLabel(tr *i18n.Translator, monthStr string) string {
	t, err := time.Parse(ledger.MonthLayout, monthStr)
	if err != nil {
		return monthStr
	}
	monKey := fmt.Sprintf("month.short.%02d", int(t.Month()))
	return tr.T("date.month_year",
		"month", tr.T(monKey),
		"year", strconv.Itoa(t.Year()),
	)
}

func applyFilterParams(v url.Values, month, from, to, category, tag, q string) {
	if from != "" || to != "" {
		if from != "" {
			v.Set("from", from)
		}
		if to != "" {
			v.Set("to", to)
		}
	} else {
		v.Set("month", month)
	}
	if category != "" {
		v.Set("category", category)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if q != "" {
		v.Set("q", q)
	}
}

func buildLoadMoreURL(month, from, to, category, tag, q, cursor, lastDate string) string {
	v := url.Values{}
	applyFilterParams(v, month, from, to, category, tag, q)
	v.Set("cursor", cursor)
	if lastDate != "" {
		v.Set("last_date", lastDate)
	}
	return "/ledger?" + v.Encode()
}
