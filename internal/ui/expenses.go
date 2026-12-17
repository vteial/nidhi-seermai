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
	ProjectID     string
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
	Projects       []ledger.Project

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

	// Duplicate is set only on a form opened with Add?from=<entry> (DU-4): it
	// shows the hint line and selects the amount text on load.
	Duplicate bool

	// DateIsDefault is set when the date field shows the form's plain default
	// (today in the app timezone) and no typed or parsed date: form drafts (NS-071)
	// may then restore a date the owner changed.
	DateIsDefault bool
}

type expenseEditView struct {
	ID             string
	Values         ledger.Input
	TagsRaw        string
	TagSuggestions []string
	Errors         expenseFormErrors
	HasErrors      bool
	Categories     []ledger.Category
	Projects       []ledger.Project
	ClosedProject  *ledger.Project

	HasReceipt   bool
	ReceiptRetry bool
}

type expenseRowView struct {
	ID              string
	CategoryName    string
	AmountFormatted string
	OccurredOn      string
	DateShort       string
	DateLong        string
	Note            string
	PaymentKey      string
	ProjectName     string
	Tags            []string
	TagsNames       string
	ShowDate        bool
	ShowDuplicate   bool // Ledger and Add Recent rows (DR-1)
	HasReceipt      bool
	CanUndoPayment  bool
	UndoConfirm     string
}

type dateGroupView struct {
	Date    string
	Heading string
	Rows    []expenseRowView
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
	Count          int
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
	projects, err := svc.ListOpenProjects(ctx, sess.AccountID)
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

	form := h.emptyForm(svc, cats, projects, tags, h.defaultFormFocus())
	qa := h.quickAddFor(cats, "", "", true)
	if src, ok := h.duplicateSource(ctx, svc, sess.AccountID, e.Request.URL.Query().Get("from")); ok {
		form = h.duplicateForm(ctx, svc, src, cats, projects, tags)
		// The amount field holds the page's single autofocus.
		qa = h.quickAddFor(cats, "", "", false)
		qa.NoDraft = true
	}
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderer.render(e, http.StatusOK, "add", pageData{
		TitleKey:    "add.title",
		ShowNav:     true,
		ActiveNav:   "add",
		HideFab:     true,
		ExpenseForm: form,
		QuickAdd:    qa,
		Recent:      toRecentRowViews(tr, recentEntries),
	})
}

// duplicateSource returns the entry named by Add?from= when it is an active
// entry of the signed-in account. Anything else (empty, garbage, unknown,
// another account, Trash) is not an error: the caller shows the blank form.
func (h *Handler) duplicateSource(ctx context.Context, svc *ledger.Service, accountID, raw string) (ledger.Entry, bool) {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > 64 {
		return ledger.Entry{}, false
	}
	src, err := svc.Get(ctx, accountID, id)
	if err != nil {
		if !errors.Is(err, ledger.ErrNotFound) {
			h.logger.Warn("duplicate source lookup failed", "err", err)
		}
		return ledger.Entry{}, false
	}
	return src, true
}

// duplicateForm pre-fills the Add form from src (DU-3, DU-5). The date is
// today. The receipt, bill link and paid-due date are never copied, and an
// archived category or a closed project is left unselected.
func (h *Handler) duplicateForm(ctx context.Context, svc *ledger.Service, src ledger.Entry, cats []ledger.Category, projects []ledger.Project, tags []string) expenseFormData {
	form := h.emptyForm(svc, cats, projects, tags, focusAmount)
	form.Duplicate = true
	form.DateIsDefault = false // the Duplicate form takes no part in drafts
	form.Values.Amount = money.FormValue(src.AmountMinor)
	form.Values.Note = src.Note
	form.Values.PaymentMethod = src.PaymentMethod
	form.TagsRaw = formatTagsInput(src.Tags)
	for _, c := range cats {
		if c.ID == src.CategoryID && !c.Archived {
			form.Values.CategoryID = c.ID
			break
		}
	}
	for _, p := range projects {
		if p.ID == src.ProjectID {
			form.Values.ProjectID = p.ID
			break
		}
	}
	return form
}

// rowShowsDuplicate reports whether an htmx request was issued from a page whose
// expense rows carry the Duplicate action (/ledger or /add).
func rowShowsDuplicate(r *http.Request) bool {
	u, err := url.Parse(strings.TrimSpace(r.Header.Get("HX-Current-URL")))
	return err == nil && (u.Path == "/ledger" || u.Path == "/add")
}

// rowWithDuplicate marks a row re-rendered for a page with Duplicate (/ledger
// or /add) so htmx swaps keep the link.
func rowWithDuplicate(rv expenseRowView, r *http.Request) expenseRowView {
	rv.ShowDuplicate = rowShowsDuplicate(r)
	return rv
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
		projects, projErr := svc.ListOpenProjects(ctx, sess.AccountID)
		if projErr != nil {
			return h.internalError(e, projErr)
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
			Projects:       projects,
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
	projects, err := svc.ListOpenProjects(ctx, sess.AccountID)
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
		Form:     h.emptyForm(svc, cats, projects, tags, h.defaultFormFocus()),
		Saved:    toRowView(tr, entry, true),
		Recent:   toRecentRowViews(tr, recentEntries),
		QuickAdd: qa,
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
	return h.renderer.renderPartial(e, http.StatusOK, "expense_row", rowWithDuplicate(toRowView(tr, entry, false), e.Request))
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
	projects, err := svc.ListOpenProjects(ctx, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	closedProj, err := closedProjectForEntry(ctx, svc, sess.AccountID, entry, projects)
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
			ProjectID:     entry.ProjectID,
		},
		TagsRaw:        formatTagsInput(entry.Tags),
		TagSuggestions: tags,
		Categories:     cats,
		Projects:       projects,
		ClosedProject:  closedProj,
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
		projects, projErr := svc.ListOpenProjects(ctx, sess.AccountID)
		if projErr != nil {
			return h.internalError(e, projErr)
		}
		closedProj, cpErr := closedProjectForEntry(ctx, svc, sess.AccountID, current, projects)
		if cpErr != nil {
			return h.internalError(e, cpErr)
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
			Projects:       projects,
			ClosedProject:  closedProj,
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
		totalFormatted, count, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
		if err != nil {
			return h.internalError(e, err)
		}
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return h.renderer.renderPartial(e, http.StatusOK, "expense_row_with_total", expenseMutationResponseView{
			Row:            rowWithDuplicate(toRowView(tr, entry, onAdd), e.Request),
			IncludeTotal:   includeTotal,
			TotalFormatted: totalFormatted,
			Count:          count,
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
			Recent:  toRecentRowViews(tr, recentEntries),
		})
	}

	totalFormatted, count, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderer.renderPartial(e, http.StatusOK, "expense_deleted_row_with_total", expenseMutationResponseView{
		Row:            toRowView(tr, deleted, onAdd),
		IncludeTotal:   includeTotal,
		TotalFormatted: totalFormatted,
		Count:          count,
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
		totalFormatted, count, includeTotal, onAdd, err := ledgerTotalForRequest(ctx, svc, sess.AccountID, e.Request)
		if err != nil {
			return h.internalError(e, err)
		}
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return h.renderer.renderPartial(e, http.StatusOK, "expense_row_with_total", expenseMutationResponseView{
			Row:            rowWithDuplicate(toRowView(tr, restored, onAdd), e.Request),
			IncludeTotal:   includeTotal,
			TotalFormatted: totalFormatted,
			Count:          count,
		})
	}

	return e.Redirect(http.StatusSeeOther, "/ledger")
}

func listFilterFromValues(q url.Values) ledger.ListFilter {
	// An invalid bound is dropped here; the Ledger page and the export report it.
	minMinor, maxMinor, _ := parseAmountBounds(q.Get("min"), q.Get("max"))
	return ledger.ListFilter{
		MinMinor:   minMinor,
		MaxMinor:   maxMinor,
		Month:      q.Get("month"),
		From:       strings.TrimSpace(q.Get("from")),
		To:         strings.TrimSpace(q.Get("to")),
		CategoryID: q.Get("category"),
		TagID:      strings.TrimSpace(q.Get("tag")),
		ProjectID:  strings.TrimSpace(q.Get("project")),
		Query:      q.Get("q"),
		Sort:       ledger.NormalizeSort(q.Get("sort")),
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

func hasProjectID(projects []ledger.ProjectSummary, id string) bool {
	for _, p := range projects {
		if p.ID == id {
			return true
		}
	}
	return false
}

// normalizeProjectFilter resolves rawProject against accountID's projects.
// ProjectFilterNone ("none") stays intact; unknown, deleted, or foreign
// project IDs normalize to "" ("All") (PJ-11, PJ-12).
func normalizeProjectFilter(ctx context.Context, svc *ledger.Service, accountID, rawProject string) (string, []ledger.ProjectSummary, error) {
	projects, err := svc.ListProjects(ctx, accountID)
	if err != nil {
		return "", nil, err
	}
	id := strings.TrimSpace(rawProject)
	if id == ledger.ProjectFilterNone {
		return ledger.ProjectFilterNone, projects, nil
	}
	if id != "" && hasProjectID(projects, id) {
		return id, projects, nil
	}
	return "", projects, nil
}

func closedProjectForEntry(ctx context.Context, svc *ledger.Service, accountID string, entry ledger.Entry, openProjects []ledger.Project) (*ledger.Project, error) {
	if entry.ProjectID == "" {
		return nil, nil
	}
	for _, p := range openProjects {
		if p.ID == entry.ProjectID {
			return nil, nil
		}
	}
	ps, err := svc.GetProject(ctx, accountID, entry.ProjectID)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if ps.Status == ledger.ProjectStatusClosed {
		return &ps.Project, nil
	}
	return nil, nil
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

func ledgerTotalForRequest(ctx context.Context, svc *ledger.Service, accountID string, r *http.Request) (totalFormatted string, count int, includeTotal bool, onAddPage bool, err error) {
	filter, onAdd := ledgerFilterFromCurrentURL(r)
	if onAdd {
		return "", 0, false, true, nil
	}
	if filter.TagID != "" {
		filter.TagID, _, err = normalizeTagFilter(ctx, svc, accountID, filter.TagID)
		if err != nil {
			return "", 0, false, false, err
		}
	}
	if filter.ProjectID != "" {
		filter.ProjectID, _, err = normalizeProjectFilter(ctx, svc, accountID, filter.ProjectID)
		if err != nil {
			return "", 0, false, false, err
		}
	}
	res, _, _, err := listWithFallback(ctx, svc, accountID, filter, "", 1)
	if err != nil {
		return "", 0, false, false, err
	}
	return money.Format(res.TotalMinor, money.List), res.Count, true, false, nil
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
		ProjectID:     strings.TrimSpace(get("project_id")),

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
		case "project":
			if f.Reason == ledger.ReasonProjectClosed {
				out.ProjectID = "error.project.closed"
			} else {
				out.ProjectID = "error.project.invalid"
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
		DateLong:        formatDateLong(tr, e.OccurredOn),
		Note:            e.Note,
		PaymentKey:      paymentMethodKey(e.PaymentMethod),
		ProjectName:     e.ProjectName,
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

func toRecentRowViews(tr *i18n.Translator, entries []ledger.Entry) []expenseRowView {
	views := toRowViews(tr, entries, true)
	for i := range views {
		views[i].ShowDuplicate = true
	}
	return views
}

func groupRowsByDate(tr *i18n.Translator, entries []ledger.Entry, prevDate string) ([]dateGroupView, string) {
	var groups []dateGroupView
	lastDate := prevDate

	for _, e := range entries {
		rv := toRowView(tr, e, false)
		rv.ShowDuplicate = true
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
		"year", strconv.Itoa(t.Year()),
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

func applyFilterParams(v url.Values, month, from, to, category, tag, project, q string) {
	if from != "" || to != "" {
		if from != "" {
			v.Set("from", from)
		}
		if to != "" {
			v.Set("to", to)
		}
	} else if month != "" {
		v.Set("month", month)
	}
	if category != "" {
		v.Set("category", category)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if project != "" {
		v.Set("project", project)
	}
	if q != "" {
		v.Set("q", q)
	}
}
