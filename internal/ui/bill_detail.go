package ui

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

type billDetailView struct {
	Bill           billRowView
	Count          int
	TotalFormatted string
	HasPayments    bool
	LastPaidShort  string
	Rows           []expenseRowView
	LoadMoreURL    string

	Status      string
	StatusError bool
}

func (h *Handler) loadBillDetail(e *core.RequestEvent, accountID, billID, cursor string) (billDetailView, string, error) {
	ctx := e.Request.Context()
	bsvc := h.billsService(e.App)
	lsvc := h.ledgerService(e.App)

	b, err := bsvc.Get(ctx, accountID, billID)
	if err != nil {
		return billDetailView{}, "", err
	}

	today, err := bsvc.Today()
	if err != nil {
		return billDetailView{}, "", err
	}

	hist, err := lsvc.ListByBill(ctx, accountID, b.ID, cursor, ledger.BillHistoryPageSize)
	if err != nil && errors.Is(err, ledger.ErrCursorInvalid) {
		cursor = ""
		hist, err = lsvc.ListByBill(ctx, accountID, b.ID, "", ledger.BillHistoryPageSize)
	}
	if err != nil {
		return billDetailView{}, "", err
	}

	tr := h.billTranslator(e)
	settled := !b.Active && b.Cycle == bills.CycleOnce && hist.Count > 0
	row := toBillRowView(tr, b, today, nil, settled)

	loadMoreURL := ""
	if hist.NextCursor != "" {
		v := url.Values{}
		v.Set("cursor", hist.NextCursor)
		loadMoreURL = "/bills/" + b.ID + "?" + v.Encode()
	}

	lastPaidShort := ""
	if hist.Count > 0 && hist.LastOccurredOn != "" {
		lastPaidShort = formatDateShort(tr, hist.LastOccurredOn)
	}

	rows := toRowViews(tr, hist.Entries, true)
	for i, entry := range hist.Entries {
		if entry.DeletedAt != "" || entry.PaidDue == "" {
			continue
		}
		paidDue, parseErr := time.ParseInLocation(bills.DateLayout, entry.PaidDue, h.loc)
		if parseErr != nil || !bills.CanUndoPayment(b, paidDue) {
			continue
		}
		rows[i].CanUndoPayment = true
		rows[i].UndoConfirm = tr.T(
			"bills.undo_payment_confirm",
			"amount", rows[i].AmountFormatted,
			"date", rows[i].DateShort,
			"due", formatDateShort(tr, entry.PaidDue),
		)
		break
	}

	return billDetailView{
		Bill:           row,
		Count:          hist.Count,
		TotalFormatted: money.Format(hist.TotalMinor, money.List),
		HasPayments:    hist.Count > 0,
		LastPaidShort:  lastPaidShort,
		Rows:           rows,
		LoadMoreURL:    loadMoreURL,
	}, cursor, nil
}

func (h *Handler) handleBillDetailGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	cursor := strings.TrimSpace(e.Request.URL.Query().Get("cursor"))

	detail, usedCursor, err := h.loadBillDetail(e, sess.AccountID, id, cursor)
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}

	if isHTMX(e.Request) && usedCursor != "" {
		return h.renderer.renderPartial(e, http.StatusOK, "bill_history_rows", detail)
	}

	return h.renderer.render(e, http.StatusOK, "bill_detail", pageData{
		TitleKey:   "bills.detail_title",
		TitleName:  detail.Bill.Name,
		ShowNav:    true,
		ActiveNav:  "bills",
		BillDetail: detail,
	})
}

func (h *Handler) renderBillDetailStatus(e *core.RequestEvent, accountID, id string, statusCode int, statusText string, isErr bool) error {
	detail, _, err := h.loadBillDetail(e, accountID, id, "")
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		return h.internalError(e, err)
	}
	detail.Status = statusText
	detail.StatusError = isErr

	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, statusCode, "bill_detail_body", detail)
	}

	return h.renderer.render(e, statusCode, "bill_detail", pageData{
		TitleKey:   "bills.detail_title",
		TitleName:  detail.Bill.Name,
		ShowNav:    true,
		ActiveNav:  "bills",
		BillDetail: detail,
	})
}

func (h *Handler) handleBillPaymentUndo(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	billID := e.Request.PathValue("id")
	entryID := e.Request.PathValue("entry")
	submittedDue := strings.TrimSpace(e.Request.FormValue("due"))
	ctx := e.Request.Context()
	tr := h.billTranslator(e)

	var rewound bills.Bill
	err := e.App.RunInTransaction(func(txApp core.App) error {
		txBills := h.billsService(txApp)
		txLedger := h.ledgerService(txApp)

		b, err := txBills.Get(ctx, sess.AccountID, billID)
		if err != nil {
			return err
		}

		entry, err := txLedger.GetIncludingDeleted(ctx, sess.AccountID, entryID)
		if err != nil {
			return err
		}

		if entry.DeletedAt != "" || entry.BillID != b.ID || entry.PaidDue == "" {
			return bills.ErrStale
		}
		paidDue, parseErr := time.ParseInLocation(bills.DateLayout, entry.PaidDue, h.loc)
		if parseErr != nil || !bills.CanUndoPayment(b, paidDue) {
			return bills.ErrStale
		}
		if submittedDue == "" || submittedDue != b.DueDateString() {
			return bills.ErrStale
		}

		if _, err := txLedger.UndoPayment(ctx, sess.AccountID, entry.ID); err != nil {
			return err
		}
		rw, err := txBills.RewindDue(ctx, sess.AccountID, b.ID, entry.PaidDue, b.DueDateString())
		if err != nil {
			return err
		}
		rewound = rw
		return nil
	})
	if err != nil {
		if errors.Is(err, bills.ErrNotFound) {
			return h.billNotFound(e)
		}
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		if errors.Is(err, bills.ErrStale) || errors.Is(err, ledger.ErrNotUndoable) {
			return h.renderBillDetailStatus(e, sess.AccountID, billID, http.StatusUnprocessableEntity, tr.T("bills.stale"), true)
		}
		return h.internalError(e, err)
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/bills/"+billID)
	}

	status := tr.T("bills.undo_payment_status", "name", rewound.Name, "date", formatDateShort(tr, rewound.DueDateString()))
	return h.renderBillDetailStatus(e, sess.AccountID, billID, http.StatusOK, status, false)
}
