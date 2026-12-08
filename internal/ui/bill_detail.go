package ui

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/oorangadi/internal/bills"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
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

	return billDetailView{
		Bill:           row,
		Count:          hist.Count,
		TotalFormatted: money.Format(hist.TotalMinor, money.List),
		HasPayments:    hist.Count > 0,
		LastPaidShort:  lastPaidShort,
		Rows:           toRowViews(tr, hist.Entries, true),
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
