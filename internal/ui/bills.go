package ui

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/oorangadi/internal/bills"
	"github.com/vteial/oorangadi/internal/i18n"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
)

const (
	// maxBillNameLength is the B2 UI limit on bill names in runes.
	maxBillNameLength = 40

	billFocusEdit   = "edit"
	billFocusResume = "resume"
)

type billFormErrors struct {
	Name          string
	Amount        string
	CategoryID    string
	PaymentMethod string
	Cycle         string
	DueDate       string
	Note          string
}

type billFormView struct {
	Values    bills.Input
	Errors    billFormErrors
	HasErrors bool
	Focus     bool
}

type billRowView struct {
	ID              string
	Name            string
	AmountFormatted string
	CategoryName    string
	PaymentKey      string
	CycleKey        string
	DueText         string
	Note            string
	Active          bool
	BadgeKind       string
	BadgeKey        string

	Editing    bool
	EditForm   billFormView
	Categories []ledger.Category
	Focus      string
}

type billSectionView struct {
	Kind       string
	HeadingKey string
	Rows       []billRowView
}

type billsView struct {
	AddForm          billFormView
	Categories       []ledger.Category
	Sections         []billSectionView
	HasBills         bool
	Due30Formatted   string
	MonthlyFormatted string

	Status     string
	Fragment   bool
	IncludeAdd bool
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
	}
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

func toBillRowView(tr *i18n.Translator, b bills.Bill, today time.Time, cats []ledger.Category) billRowView {
	dateShort := formatDateShort(tr, b.DueDateString())
	var badgeKind, badgeKey, dueText string
	if !b.Active {
		badgeKind = "paused"
		badgeKey = "bills.status_paused"
		dueText = tr.T("bills.due_on", "date", dateShort)
	} else {
		switch bills.Status(b.DueDate, today) {
		case bills.StatusOverdue:
			badgeKind = "overdue"
			badgeKey = "bills.status_overdue"
			dueText = tr.T("bills.overdue_since", "date", dateShort)
		case bills.StatusDueSoon:
			badgeKind = "due-soon"
			badgeKey = "bills.status_due_soon"
			dueText = tr.T("bills.due_on", "date", dateShort)
		default:
			badgeKind = "upcoming"
			badgeKey = "bills.status_upcoming"
			dueText = tr.T("bills.due_on", "date", dateShort)
		}
	}

	return billRowView{
		ID:              b.ID,
		Name:            b.Name,
		AmountFormatted: money.Format(b.AmountMinor, money.List),
		CategoryName:    b.CategoryName,
		PaymentKey:      paymentMethodKey(b.PaymentMethod),
		CycleKey:        billCycleKey(b.Cycle),
		DueText:         dueText,
		Note:            b.Note,
		Active:          b.Active,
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

	tr := h.billTranslator(e)
	var overdueRows, dueSoonRows, upcomingRows, pausedRows []billRowView
	for _, b := range allBills {
		rv := toBillRowView(tr, b, today, cats)
		switch rv.BadgeKind {
		case "overdue":
			overdueRows = append(overdueRows, rv)
		case "due-soon":
			dueSoonRows = append(dueSoonRows, rv)
		case "upcoming":
			upcomingRows = append(upcomingRows, rv)
		case "paused":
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

	return billsView{
		AddForm:          defaultBillAddForm(today),
		Categories:       cats,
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
		case "cycle":
			out.Cycle = tr.T("error.bill_cycle.invalid")
		case "due_date":
			out.DueDate = tr.T("error.bill_due_date.invalid")
		case "note":
			out.Note = tr.T("error.note.too_long")
		}
	}
	return out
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
	tr := h.billTranslator(e)
	bsvc := h.billsService(e.App)
	ctx := e.Request.Context()

	var (
		created  bills.Bill
		formErrs billFormErrors
		failed   bool
	)

	if utf8.RuneCountInString(strings.TrimSpace(in.Name)) > maxBillNameLength {
		failed = true
		formErrs = h.validateRemainingBillFields(e.App, tr, sess.AccountID, in)
	} else {
		var err error
		created, err = bsvc.Create(ctx, sess.AccountID, in)
		if err != nil {
			var ve *bills.ValidationError
			if !errors.As(err, &ve) {
				return h.internalError(e, err)
			}
			failed = true
			formErrs = mapBillValidationErrors(tr, ve)
		}
	}

	if failed {
		view, _, err := h.loadBillsView(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		view.AddForm = billFormView{
			Values:    in,
			Errors:    formErrs,
			HasErrors: true,
			Focus:     true,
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
			Cycle:         b.Cycle,
			DueDate:       b.DueDateString(),
			Note:          b.Note,
		},
		Focus: true,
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
	tr := h.billTranslator(e)
	bsvc := h.billsService(e.App)
	ctx := e.Request.Context()

	var (
		updated  bills.Bill
		formErrs billFormErrors
		failed   bool
	)

	if utf8.RuneCountInString(strings.TrimSpace(in.Name)) > maxBillNameLength {
		if _, err := bsvc.Get(ctx, sess.AccountID, id); err != nil {
			if errors.Is(err, bills.ErrNotFound) {
				return h.billNotFound(e)
			}
			return h.internalError(e, err)
		}
		failed = true
		formErrs = h.validateRemainingBillFields(e.App, tr, sess.AccountID, in)
	} else {
		var err error
		updated, err = bsvc.Update(ctx, sess.AccountID, id, in)
		if err != nil {
			if errors.Is(err, bills.ErrNotFound) {
				return h.billNotFound(e)
			}
			var ve *bills.ValidationError
			if !errors.As(err, &ve) {
				return h.internalError(e, err)
			}
			failed = true
			formErrs = mapBillValidationErrors(tr, ve)
		}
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
		row.EditForm = billFormView{
			Values:    in,
			Errors:    formErrs,
			HasErrors: true,
			Focus:     true,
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
