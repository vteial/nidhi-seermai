package ui

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// maxBillNameLength is the B2 UI limit on bill names in runes.
	maxBillNameLength = 40

	billFocusEdit   = "edit"
	billFocusResume = "resume"
	billFocusPay    = "pay"
)

type billFormErrors struct {
	Name          string
	Amount        string
	CategoryID    string
	PaymentMethod string
	ProjectID     string
	Cycle         string
	DueDate       string
	Note          string
	Tags          string
}

type billFormView struct {
	Values        bills.Input
	Errors        billFormErrors
	HasErrors     bool
	Focus         bool
	ClosedProject *ledger.Project
	// TagsRaw is the Tags field text: the bill's default tags on a fresh Edit
	// form, or what the owner typed after a validation error.
	TagsRaw        string
	TagSuggestions []string
	// DateIsDefault marks a fresh Add bill form whose due date is today, so form
	// drafts (NS-071) may restore a changed date.
	DateIsDefault bool
}

type billPayFormView struct {
	BillID     string
	BillName   string
	DueDate    string
	Values     ledger.Input
	Errors     expenseFormErrors
	HasErrors  bool
	Categories []ledger.Category
	Projects   []ledger.Project
	Inline     bool
	Focus      bool
	// TagsRaw keeps the typed Tags value across a validation error.
	TagsRaw        string
	TagSuggestions []string
	// DateIsDefault marks a fresh form whose payment date is today (NS-071).
	DateIsDefault bool
}

type billRowView struct {
	ID              string
	Name            string
	AmountFormatted string
	CategoryName    string
	PaymentKey      string
	ProjectName     string
	Tags            []string // default tag names in the same order as TagsNames
	TagsNames       string   // default tags joined by ", ", empty when none
	CycleKey        string
	DueDate         string
	DueDateText     string
	DueText         string
	Note            string
	Active          bool
	Settled         bool
	CanSkip         bool
	SkipConfirm     string
	BadgeKind       string
	BadgeKey        string

	Editing    bool
	EditForm   billFormView
	Paying     bool
	PayForm    *billPayFormView
	Categories []ledger.Category
	Projects   []ledger.Project
	Focus      string
}

type billSectionView struct {
	Kind       string
	HeadingKey string
	Rows       []billRowView
}

type billsView struct {
	AddForm          billFormView
	PayForm          *billPayFormView
	Categories       []ledger.Category
	Projects         []ledger.Project
	TagSuggestions   []string
	Sections         []billSectionView
	HasBills         bool
	Due30Formatted   string
	MonthlyFormatted string

	Status      string
	StatusError bool
	Fragment    bool
	IncludeAdd  bool
}

type billDeletedResponseView struct {
	ID               string
	Name             string
	Due30Formatted   string
	MonthlyFormatted string
}

func (h *Handler) billsService(app core.App) *bills.Service {
	return bills.New(app, h.loc, h.now)
}

func (h *Handler) billTranslator(e *core.RequestEvent) *i18n.Translator {
	return h.bundle.Translator(i18n.LangFromRequest(e.Request))
}

func (h *Handler) billNotFound(e *core.RequestEvent) error {
	return e.String(http.StatusNotFound, h.billTranslator(e).T("error.bill.not_found"))
}

func billInputFromForm(e *core.RequestEvent) bills.Input {
	return bills.Input{
		Name:          e.Request.FormValue("name"),
		Amount:        e.Request.FormValue("amount"),
		CategoryID:    e.Request.FormValue("category_id"),
		PaymentMethod: e.Request.FormValue("payment_method"),
		ProjectID:     e.Request.FormValue("project_id"),
		Cycle:         bills.Cycle(e.Request.FormValue("cycle")),
		DueDate:       e.Request.FormValue("due_date"),
		Note:          e.Request.FormValue("note"),
	}
}

func defaultBillAddForm(today time.Time) billFormView {
	return billFormView{
		Values: bills.Input{
			Cycle:   bills.CycleMonthly,
			DueDate: today.Format(bills.DateLayout),
		},
		DateIsDefault: true,
	}
}

// billTagsToLedger converts a bill's default tags for the shared tag helpers.
func billTagsToLedger(tags []bills.Tag) []ledger.Tag {
	if len(tags) == 0 {
		return nil
	}
	out := make([]ledger.Tag, len(tags))
	for i, t := range tags {
		out[i] = ledger.Tag{ID: t.ID, Name: t.Name}
	}
	return out
}

func billTagsNames(tags []bills.Tag) ([]string, string) {
	return tagNamesFromEntry(billTagsToLedger(tags))
}

func billCycleKey(c bills.Cycle) string {
	switch c {
	case bills.CycleMonthly:
		return "bills.cycle.monthly"
	case bills.CycleQuarterly:
		return "bills.cycle.quarterly"
	case bills.CycleYearly:
		return "bills.cycle.yearly"
	case bills.CycleOnce:
		return "bills.cycle.once"
	default:
		return "bills.cycle.monthly"
	}
}

func toBillRowView(tr *i18n.Translator, b bills.Bill, today time.Time, cats []ledger.Category, settled bool) billRowView {
	dateLong := formatDateLong(tr, b.DueDateString())
	var badgeKind, badgeKey, dueText, skipConfirm string
	var canSkip bool
	if !b.Active {
		if settled {
			badgeKind = "settled"
			badgeKey = "bills.status_settled"
		} else {
			badgeKind = "paused"
			badgeKey = "bills.status_paused"
		}
		dueText = tr.T("bills.due_on", "date", dateLong)
	} else {
		switch bills.Status(b.DueDate, today) {
		case bills.StatusOverdue:
			badgeKind = "overdue"
			badgeKey = "bills.status_overdue"
			dueText = tr.T("bills.overdue_since", "date", dateLong)
		case bills.StatusDueSoon:
			badgeKind = "due-soon"
			badgeKey = "bills.status_due_soon"
			dueText = tr.T("bills.due_on", "date", dateLong)
		default:
			badgeKind = "upcoming"
			badgeKey = "bills.status_upcoming"
			dueText = tr.T("bills.due_on", "date", dateLong)
		}
		if b.Cycle != bills.CycleOnce {
			if nextDue, ok := bills.NextDue(b.DueDate, b.Cycle, b.AnchorDay); ok {
				canSkip = true
				skipConfirm = tr.T("bills.skip_confirm",
					"name", b.Name,
					"date", formatDateLong(tr, nextDue.Format(bills.DateLayout)),
				)
			}
		}
	}

	tags, tagsNames := billTagsNames(b.Tags)

	return billRowView{
		ID:              b.ID,
		Name:            b.Name,
		AmountFormatted: money.Format(b.AmountMinor, money.List),
		CategoryName:    b.CategoryName,
		PaymentKey:      paymentMethodKey(b.PaymentMethod),
		ProjectName:     b.ProjectName,
		Tags:            tags,
		TagsNames:       tagsNames,
		CycleKey:        billCycleKey(b.Cycle),
		DueDate:         b.DueDateString(),
		DueDateText:     dateLong,
		DueText:         dueText,
		Note:            b.Note,
		Active:          b.Active,
		Settled:         settled,
		CanSkip:         canSkip,
		SkipConfirm:     skipConfirm,
		BadgeKind:       badgeKind,
		BadgeKey:        badgeKey,
		Categories:      cats,
	}
}

func (h *Handler) loadBillsView(e *core.RequestEvent, accountID string) (billsView, time.Time, error) {
	ctx := e.Request.Context()
	bsvc := h.billsService(e.App)
	lsvc := h.ledgerService(e.App)

	today, err := bsvc.Today()
	if err != nil {
		return billsView{}, time.Time{}, err
	}
	allBills, err := bsvc.List(ctx, accountID, bills.ListOptions{})
	if err != nil {
		return billsView{}, time.Time{}, err
	}
	cats, err := lsvc.Categories(ctx, accountID)
	if err != nil {
		return billsView{}, time.Time{}, err
	}
	projects, err := lsvc.ListOpenProjects(ctx, accountID)
	if err != nil {
		return billsView{}, time.Time{}, err
	}
	paidIDs, err := bsvc.PaidBillIDs(ctx, accountID)
	if err != nil {
		return billsView{}, time.Time{}, err
	}
	tagSuggestions, err := h.tagSuggestions(ctx, lsvc, accountID)
	if err != nil {
		return billsView{}, time.Time{}, err
	}

	tr := h.billTranslator(e)
	var overdueRows, dueSoonRows, upcomingRows, pausedRows []billRowView
	for _, b := range allBills {
		settled := !b.Active && b.Cycle == bills.CycleOnce && paidIDs[b.ID]
		rv := toBillRowView(tr, b, today, cats, settled)
		rv.Projects = projects
		switch rv.BadgeKind {
		case "overdue":
			overdueRows = append(overdueRows, rv)
		case "due-soon":
			dueSoonRows = append(dueSoonRows, rv)
		case "upcoming":
			upcomingRows = append(upcomingRows, rv)
		case "paused", "settled":
			pausedRows = append(pausedRows, rv)
		}
	}

	var sections []billSectionView
	for _, sec := range []struct {
		kind, heading string
		rows          []billRowView
	}{
		{"overdue", "bills.status_overdue", overdueRows},
		{"due_soon", "bills.status_due_soon", dueSoonRows},
		{"upcoming", "bills.status_upcoming", upcomingRows},
		{"paused", "bills.status_paused", pausedRows},
	} {
		if len(sec.rows) > 0 {
			sections = append(sections, billSectionView{
				Kind:       sec.kind,
				HeadingKey: sec.heading,
				Rows:       sec.rows,
			})
		}
	}

	due30 := bills.Due30(allBills, today)
	monthly := bills.MonthlyNormalized(allBills)

	addForm := defaultBillAddForm(today)
	addForm.TagSuggestions = tagSuggestions

	return billsView{
		AddForm:          addForm,
		Categories:       cats,
		Projects:         projects,
		TagSuggestions:   tagSuggestions,
		Sections:         sections,
		HasBills:         len(allBills) > 0,
		Due30Formatted:   money.Format(due30, money.List),
		MonthlyFormatted: money.Format(monthly, money.List),
	}, today, nil
}

func findBillRow(sections []billSectionView, id string) *billRowView {
	for si := range sections {
		for ri := range sections[si].Rows {
			if sections[si].Rows[ri].ID == id {
				return &sections[si].Rows[ri]
			}
		}
	}
	return nil
}

func (h *Handler) renderBills(e *core.RequestEvent, status int, view billsView, includeAdd bool) error {
	if isHTMX(e.Request) {
		view.Fragment = true
		view.IncludeAdd = includeAdd
		return h.renderer.renderPartial(e, status, "bills_response", view)
	}
	return h.renderer.render(e, status, "bills", pageData{
		TitleKey:  "bills.title",
		ShowNav:   true,
		ActiveNav: "bills",
		Bills:     view,
	})
}

func mapBillValidationErrors(tr *i18n.Translator, ve *bills.ValidationError) billFormErrors {
	var out billFormErrors
	for _, f := range ve.Fields {
		switch f.Field {
		case "name":
			if f.Reason == bills.ReasonNameTooLong {
				out.Name = tr.T("error.bill_name.too_long", "max", maxBillNameLength)
			} else {
				out.Name = tr.T("error.bill_name.required")
			}
		case "amount":
			out.Amount = tr.T(moneyReasonKey(f.MoneyReason))
		case "category":
			switch f.Reason {
			case bills.ReasonCategoryRequired:
				out.CategoryID = tr.T("error.category.required")
			case bills.ReasonCategoryArchived:
				out.CategoryID = tr.T("error.category.archived")
			default:
				out.CategoryID = tr.T("error.category.invalid")
			}
		case "payment_method":
			out.PaymentMethod = tr.T("error.payment_method.invalid")
		case "project":
			if f.Reason == bills.ReasonProjectClosed {
				out.ProjectID = tr.T("error.project.closed")
			} else {
				out.ProjectID = tr.T("error.project.invalid")
			}
		case "cycle":
			out.Cycle = tr.T("error.bill_cycle.invalid")
		case "due_date":
			out.DueDate = tr.T("error.bill_due_date.invalid")
		case "note":
			out.Note = tr.T("error.note.too_long")
		case "tags":
			out.Tags = tr.T("error.tag.too_many", "max", ledger.MaxTagsPerEntry)
		}
	}
	return out
}

// billTagsError renders the Tags field error for a failed ledger.ValidateTagNames.
func billTagsError(tr *i18n.Translator, err error) string {
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		return ""
	}
	fe := mapValidationErrors(ve)
	if fe.Tags == "" {
		return ""
	}
	if fe.TagsMax > 0 {
		return tr.T(fe.Tags, "max", fe.TagsMax)
	}
	return tr.T(fe.Tags)
}

// errBillTagsDryRun rolls back a save that only ran to collect the bill's own
// validation errors next to a tag error.
var errBillTagsDryRun = errors.New("bill save rolled back after tag validation error")

// saveBill validates the typed tag names, resolves them (creating the unknown
// ones) and creates the bill (id == "") or updates it, in one transaction on
// Services built on the transaction app. A tag is therefore created only when
// the bill save succeeds. The Tags field always replaces the bill's tags, so an
// empty field clears them.
//
// failed is true when the form must be re-rendered with formErrs (422). Other
// errors, including bills.ErrNotFound, are returned as err.
func (h *Handler) saveBill(e *core.RequestEvent, tr *i18n.Translator, accountID, id string, in bills.Input, tagsRaw string) (saved bills.Bill, formErrs billFormErrors, failed bool, err error) {
	ctx := e.Request.Context()
	names, tagErr := ledger.ValidateTagNames(parseTagsInput(tagsRaw))
	tagText := ""
	if tagErr != nil {
		tagText = billTagsError(tr, tagErr)
	}

	if utf8.RuneCountInString(strings.TrimSpace(in.Name)) > maxBillNameLength {
		if id != "" {
			if _, err := h.billsService(e.App).Get(ctx, accountID, id); err != nil {
				return bills.Bill{}, billFormErrors{}, false, err
			}
		}
		formErrs = h.validateRemainingBillFields(e.App, tr, accountID, in)
		formErrs.Tags = tagText
		return bills.Bill{}, formErrs, true, nil
	}

	err = e.App.RunInTransaction(func(tx core.App) error {
		if tagErr == nil {
			tags, err := h.ledgerService(tx).ResolveTags(ctx, accountID, names)
			if err != nil {
				return err
			}
			in.TagIDs = make([]string, len(tags))
			for i, t := range tags {
				in.TagIDs[i] = t.ID
			}
		}
		var err error
		if id == "" {
			saved, err = h.billsService(tx).Create(ctx, accountID, in)
		} else {
			saved, err = h.billsService(tx).Update(ctx, accountID, id, in)
		}
		if err != nil {
			return err
		}
		if tagErr != nil {
			return errBillTagsDryRun
		}
		return nil
	})
	switch {
	case err == nil:
		return saved, billFormErrors{}, false, nil
	case errors.Is(err, errBillTagsDryRun):
		return bills.Bill{}, billFormErrors{Tags: tagText}, true, nil
	}
	var ve *bills.ValidationError
	if errors.As(err, &ve) {
		formErrs = mapBillValidationErrors(tr, ve)
		if tagText != "" {
			formErrs.Tags = tagText
		}
		return bills.Bill{}, formErrs, true, nil
	}
	return bills.Bill{}, billFormErrors{}, false, err
}

// validateRemainingBillFields validates all non-name bill fields when the UI
// rejects a name longer than maxBillNameLength before calling internal/bills.
func (h *Handler) validateRemainingBillFields(app core.App, tr *i18n.Translator, accountID string, in bills.Input) billFormErrors {
	var out billFormErrors
	out.Name = tr.T("error.bill_name.too_long", "max", maxBillNameLength)

	if _, err := money.Parse(in.Amount); err != nil {
		var pe *money.ParseError
		var mr money.Reason
		if errors.As(err, &pe) {
			mr = pe.Reason
		}
		out.Amount = tr.T(moneyReasonKey(mr))
	}

	catID := strings.TrimSpace(in.CategoryID)
	if catID == "" {
		out.CategoryID = tr.T("error.category.required")
	} else {
		cat, err := app.FindFirstRecordByFilter(
			"categories",
			"id = {:id} && account = {:account}",
			dbx.Params{"id": catID, "account": accountID},
		)
		if err != nil || cat == nil {
			out.CategoryID = tr.T("error.category.invalid")
		} else if cat.GetBool("archived") {
			out.CategoryID = tr.T("error.category.archived")
		}
	}

	pm := strings.TrimSpace(in.PaymentMethod)
	if pm != "" {
		validPM := false
		for _, allowed := range bills.ValidPaymentMethods {
			if pm == allowed {
				validPM = true
				break
			}
		}
		if !validPM {
			out.PaymentMethod = tr.T("error.payment_method.invalid")
		}
	}

	cycle := bills.Cycle(strings.TrimSpace(string(in.Cycle)))
	if !cycle.IsValid() {
		out.Cycle = tr.T("error.bill_cycle.invalid")
	}

	dateStr := strings.TrimSpace(in.DueDate)
	if dateStr == "" {
		out.DueDate = tr.T("error.bill_due_date.invalid")
	} else if parsed, err := time.ParseInLocation(bills.DateLayout, dateStr, h.loc); err != nil || parsed.Format(bills.DateLayout) != dateStr {
		out.DueDate = tr.T("error.bill_due_date.invalid")
	}

	if utf8.RuneCountInString(strings.TrimSpace(in.Note)) > bills.MaxNoteLength {
		out.Note = tr.T("error.note.too_long")
	}

	return out
}

func (h *Handler) handleBillsGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	in := billInputFromForm(e)
	tagsRaw := e.Request.FormValue("tags")
	tr := h.billTranslator(e)

	created, formErrs, failed, err := h.saveBill(e, tr, sess.AccountID, "", in, tagsRaw)
	if err != nil {
		return h.internalError(e, err)
	}

	if failed {
		view, _, err := h.loadBillsView(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		view.AddForm = billFormView{
			Values:         in,
			Errors:         formErrs,
			HasErrors:      true,
			Focus:          true,
			TagsRaw:        tagsRaw,
			TagSuggestions: view.TagSuggestions,
		}
		return h.renderBills(e, http.StatusUnprocessableEntity, view, true)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	view.AddForm.Focus = true
	view.Status = tr.T("bills.added_status", "name", created.Name)
	return h.renderBills(e, http.StatusOK, view, true)
}

func billEditFormForBill(b bills.Bill) billFormView {
	return billFormView{
		Values: bills.Input{
			Name:          b.Name,
			Amount:        money.FormValue(b.AmountMinor),
			CategoryID:    b.CategoryID,
			PaymentMethod: b.PaymentMethod,
			ProjectID:     b.ProjectID,
			Cycle:         b.Cycle,
			DueDate:       b.DueDateString(),
			Note:          b.Note,
		},
		Focus:   true,
		TagsRaw: formatTagsInput(billTagsToLedger(b.Tags)),
	}
}

func (h *Handler) handleBillEditGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	bsvc := h.billsService(e.App)

	b, err := bsvc.Get(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	row := findBillRow(view.Sections, id)
	if row == nil {
		return h.billNotFound(e)
	}
	row.Editing = true
	row.EditForm = billEditFormForBill(b)
	row.EditForm.TagSuggestions = view.TagSuggestions
	closedProj, err := closedProjectForEntry(ctx, h.ledgerService(e.App), sess.AccountID, ledger.Entry{ProjectID: b.ProjectID}, view.Projects)
	if err != nil {
		return h.internalError(e, err)
	}
	row.EditForm.ClosedProject = closedProj
	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "bill_row", *row)
	}
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillUpdate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	id := e.Request.PathValue("id")
	in := billInputFromForm(e)
	tagsRaw := e.Request.FormValue("tags")
	tr := h.billTranslator(e)
	ctx := e.Request.Context()

	updated, formErrs, failed, err := h.saveBill(e, tr, sess.AccountID, id, in, tagsRaw)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	if failed {
		view, _, err := h.loadBillsView(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		row := findBillRow(view.Sections, id)
		if row == nil {
			return h.billNotFound(e)
		}
		row.Editing = true
		closedProj, cpErr := closedProjectForEntry(ctx, h.ledgerService(e.App), sess.AccountID, ledger.Entry{ProjectID: in.ProjectID}, view.Projects)
		if cpErr != nil {
			return h.internalError(e, cpErr)
		}
		row.EditForm = billFormView{
			Values:         in,
			Errors:         formErrs,
			HasErrors:      true,
			Focus:          true,
			ClosedProject:  closedProj,
			TagsRaw:        tagsRaw,
			TagSuggestions: view.TagSuggestions,
		}
		return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if row := findBillRow(view.Sections, id); row != nil {
		row.Focus = billFocusEdit
	}
	view.Status = tr.T("bills.updated_status", "name", updated.Name)
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillPause(e *core.RequestEvent) error {
	return h.billSetActive(e, false)
}

func (h *Handler) handleBillResume(e *core.RequestEvent) error {
	return h.billSetActive(e, true)
}

func (h *Handler) billSetActive(e *core.RequestEvent, active bool) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	tr := h.billTranslator(e)

	b, err := h.billsService(e.App).SetActive(ctx, sess.AccountID, id, active)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	statusKey := "bills.paused_status"
	focus := billFocusResume
	if active {
		statusKey = "bills.resumed_status"
		focus = billFocusEdit
	}
	if row := findBillRow(view.Sections, id); row != nil {
		row.Focus = focus
	}
	view.Status = tr.T(statusKey, "name", b.Name)
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillDelete(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	bsvc := h.billsService(e.App)

	deleted, err := bsvc.SoftDelete(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	today, err := bsvc.Today()
	if err != nil {
		return h.internalError(e, err)
	}
	remaining, err := bsvc.List(ctx, sess.AccountID, bills.ListOptions{})
	if err != nil {
		return h.internalError(e, err)
	}

	return h.renderer.renderPartial(e, http.StatusOK, "bill_deleted_response", billDeletedResponseView{
		ID:               deleted.ID,
		Name:             deleted.Name,
		Due30Formatted:   money.Format(bills.Due30(remaining, today), money.List),
		MonthlyFormatted: money.Format(bills.MonthlyNormalized(remaining), money.List),
	})
}

func (h *Handler) handleBillRestore(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	tr := h.billTranslator(e)

	restored, err := h.billsService(e.App).Restore(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if row := findBillRow(view.Sections, id); row != nil {
		row.Focus = billFocusEdit
	}
	view.Status = tr.T("bills.restored_status", "name", restored.Name)
	return h.renderBills(e, http.StatusOK, view, false)
}

func isCategoryArchived(app core.App, accountID, catID string) bool {
	catID = strings.TrimSpace(catID)
	if catID == "" {
		return false
	}
	cat, err := app.FindFirstRecordByFilter(
		"categories",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": catID, "account": accountID},
	)
	return err == nil && cat != nil && cat.GetBool("archived")
}

func billPayFormForBill(b bills.Bill, today time.Time, cats []ledger.Category, projects []ledger.Project, tagSuggestions []string, inline bool) *billPayFormView {
	selectedCat := ""
	for _, c := range cats {
		if c.ID == b.CategoryID {
			selectedCat = b.CategoryID
			break
		}
	}
	// BP-3: only an open project is pre-filled; a closed one leaves None.
	selectedProject := ""
	for _, p := range projects {
		if p.ID == b.ProjectID {
			selectedProject = b.ProjectID
			break
		}
	}
	return &billPayFormView{
		BillID:   b.ID,
		BillName: b.Name,
		DueDate:  b.DueDateString(),
		Values: ledger.Input{
			Amount:        money.FormValue(b.AmountMinor),
			CategoryID:    selectedCat,
			OccurredOn:    today.Format(bills.DateLayout),
			PaymentMethod: b.PaymentMethod,
			ProjectID:     selectedProject,
			Note:          b.Note,
		},
		Categories: cats,
		Projects:   projects,
		Inline:     inline,
		Focus:      true,
		// A fresh form shows today as the payment date (NS-071 drafts).
		DateIsDefault: true,
		// The bill's default tags (BT-2). The owner may change them here; saving
		// the payment never writes them back to the bill.
		TagsRaw:        formatTagsInput(billTagsToLedger(b.Tags)),
		TagSuggestions: tagSuggestions,
	}
}

func billInputFromPayForm(e *core.RequestEvent) ledger.Input {
	return ledger.Input{
		Amount:        e.Request.FormValue("amount"),
		CategoryID:    e.Request.FormValue("category_id"),
		OccurredOn:    e.Request.FormValue("occurred_on"),
		PaymentMethod: e.Request.FormValue("payment_method"),
		ProjectID:     e.Request.FormValue("project_id"),
		Note:          e.Request.FormValue("note"),
		Tags:          parseTagsInput(e.Request.FormValue("tags")),
	}
}

func (h *Handler) handleBillPayGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	tr := h.billTranslator(e)
	bsvc := h.billsService(e.App)

	b, err := bsvc.Get(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	view, today, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if !b.Active {
		view.Status = tr.T("error.bill.inactive_pay")
		view.StatusError = true
		return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
	}

	inline := isHTMX(e.Request)
	tagSuggestions, err := h.tagSuggestions(ctx, h.ledgerService(e.App), sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	form := billPayFormForBill(b, today, view.Categories, view.Projects, tagSuggestions, inline)
	if inline {
		row := findBillRow(view.Sections, id)
		if row == nil {
			return h.billNotFound(e)
		}
		row.Paying = true
		row.PayForm = form
		return h.renderer.renderPartial(e, http.StatusOK, "bill_row", *row)
	}

	view.PayForm = form
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillPayPost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	tr := h.billTranslator(e)
	submittedIn := billInputFromPayForm(e)
	submittedDue := e.Request.FormValue("due")

	var (
		bill     bills.Bill
		entry    ledger.Entry
		advanced bills.Bill
	)

	err := e.App.RunInTransaction(func(txApp core.App) error {
		txBills := h.billsService(txApp)
		txLedger := h.ledgerService(txApp)

		b, err := txBills.Get(ctx, sess.AccountID, id)
		if err != nil {
			return err
		}
		bill = b
		if !b.Active {
			return bills.ErrInactive
		}
		if expected := strings.TrimSpace(submittedDue); expected == "" || expected != b.DueDateString() {
			return bills.ErrStale
		}

		// Attach bill relation strictly server-side from the account-scoped bill;
		// preserve archived-category validation if the owner leaves the blank selection unchanged.
		createIn := submittedIn
		createIn.BillID = b.ID
		createIn.PaidDue = b.DueDateString()
		if strings.TrimSpace(createIn.CategoryID) == "" && isCategoryArchived(txApp, sess.AccountID, b.CategoryID) {
			createIn.CategoryID = b.CategoryID
		}

		created, err := txLedger.Create(ctx, sess.AccountID, sess.User.Id, createIn)
		if err != nil {
			return err
		}
		entry = created

		adv, err := txBills.ApplyAdvance(ctx, sess.AccountID, b.ID, submittedDue, true)
		if err != nil {
			return err
		}
		advanced = adv
		return nil
	})
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		if errors.Is(err, bills.ErrInactive) {
			view, _, loadErr := h.loadBillsView(e, sess.AccountID)
			if loadErr != nil {
				return h.internalError(e, loadErr)
			}
			view.Status = tr.T("error.bill.inactive_pay")
			view.StatusError = true
			return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
		}
		if errors.Is(err, bills.ErrStale) {
			view, _, loadErr := h.loadBillsView(e, sess.AccountID)
			if loadErr != nil {
				return h.internalError(e, loadErr)
			}
			view.Status = tr.T("bills.stale")
			view.StatusError = true
			return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
		}
		var ve *ledger.ValidationError
		if errors.As(err, &ve) {
			view, _, loadErr := h.loadBillsView(e, sess.AccountID)
			if loadErr != nil {
				return h.internalError(e, loadErr)
			}
			tagSuggestions, tagErr := h.tagSuggestions(ctx, h.ledgerService(e.App), sess.AccountID)
			if tagErr != nil {
				return h.internalError(e, tagErr)
			}
			inline := isHTMX(e.Request)
			payForm := &billPayFormView{
				BillID:     bill.ID,
				BillName:   bill.Name,
				DueDate:    bill.DueDateString(),
				Values:     submittedIn,
				Errors:     mapValidationErrors(ve),
				HasErrors:  true,
				Categories: view.Categories,
				Projects:   view.Projects,
				Inline:     inline,
				Focus:      true,

				TagsRaw:        e.Request.FormValue("tags"),
				TagSuggestions: tagSuggestions,
			}
			if inline {
				row := findBillRow(view.Sections, id)
				if row == nil {
					return h.billNotFound(e)
				}
				row.Paying = true
				row.PayForm = payForm
			} else {
				view.PayForm = payForm
			}
			return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, today, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	savedAmt := money.Format(entry.AmountMinor, money.List)
	nextLong := formatDateLong(tr, advanced.DueDateString())
	switch {
	case advanced.Cycle == bills.CycleOnce:
		view.Status = tr.T("bills.paid_once_status", "name", advanced.Name, "amount", savedAmt)
	case bills.Status(advanced.DueDate, today) == bills.StatusOverdue:
		view.Status = tr.T("bills.paid_still_overdue_status", "name", advanced.Name, "amount", savedAmt, "date", nextLong)
	default:
		view.Status = tr.T("bills.paid_status", "name", advanced.Name, "amount", savedAmt, "date", nextLong)
	}
	if row := findBillRow(view.Sections, id); row != nil {
		if advanced.Active {
			row.Focus = billFocusPay
		} else {
			row.Focus = billFocusEdit
		}
	}
	return h.renderBills(e, http.StatusOK, view, false)
}

func (h *Handler) handleBillSkip(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	id := e.Request.PathValue("id")
	ctx := e.Request.Context()
	tr := h.billTranslator(e)
	submittedDue := e.Request.FormValue("due")
	fromDetail := e.Request.FormValue("return") == "detail"

	var advanced bills.Bill
	err := e.App.RunInTransaction(func(txApp core.App) error {
		adv, err := h.billsService(txApp).ApplyAdvance(ctx, sess.AccountID, id, submittedDue, false)
		if err != nil {
			return err
		}
		advanced = adv
		return nil
	})
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		if errors.Is(err, bills.ErrInactive) {
			if fromDetail {
				return h.renderBillDetailStatus(e, sess.AccountID, id, http.StatusUnprocessableEntity, tr.T("error.bill.inactive_pay"), true)
			}
			view, _, loadErr := h.loadBillsView(e, sess.AccountID)
			if loadErr != nil {
				return h.internalError(e, loadErr)
			}
			view.Status = tr.T("error.bill.inactive_pay")
			view.StatusError = true
			return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
		}
		if errors.Is(err, bills.ErrStale) {
			if fromDetail {
				return h.renderBillDetailStatus(e, sess.AccountID, id, http.StatusUnprocessableEntity, tr.T("bills.stale"), true)
			}
			view, _, loadErr := h.loadBillsView(e, sess.AccountID)
			if loadErr != nil {
				return h.internalError(e, loadErr)
			}
			view.Status = tr.T("bills.stale")
			view.StatusError = true
			return h.renderBills(e, http.StatusUnprocessableEntity, view, false)
		}
		return h.internalError(e, err)
	}

	if fromDetail {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/bills/"+id)
		}
		status := tr.T("bills.skipped_status", "name", advanced.Name, "date", formatDateLong(tr, advanced.DueDateString()))
		return h.renderBillDetailStatus(e, sess.AccountID, id, http.StatusOK, status, false)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills")
	}

	view, _, err := h.loadBillsView(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if row := findBillRow(view.Sections, id); row != nil {
		row.Focus = billFocusPay
	}
	view.Status = tr.T("bills.skipped_status", "name", advanced.Name, "date", formatDateLong(tr, advanced.DueDateString()))
	return h.renderBills(e, http.StatusOK, view, false)
}
