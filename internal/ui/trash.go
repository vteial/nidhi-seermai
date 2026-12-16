package ui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

type trashRowView struct {
	ID               string
	CategoryName     string
	AmountFormatted  string
	DateShort        string
	DateLong         string
	DeletedDateShort string
	Note             string
	PaymentKey       string
	ProjectName      string
	Tags             []string
	TagsNames        string
}

type trashPageView struct {
	Rows        []trashRowView
	LoadMoreURL string
}

type trashRestoredResponseView struct {
	Row     expenseRowView
	IsEmpty bool
}

func (h *Handler) handleTrashGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()
	cursor := strings.TrimSpace(e.Request.URL.Query().Get("cursor"))

	res, err := svc.Trash(ctx, sess.AccountID, cursor, ledger.DefaultPageSize)
	if err != nil {
		if errors.Is(err, ledger.ErrCursorInvalid) {
			cursor = ""
			res, err = svc.Trash(ctx, sess.AccountID, "", ledger.DefaultPageSize)
		}
		if err != nil {
			return h.internalError(e, err)
		}
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	rows := make([]trashRowView, 0, len(res.Entries))
	for _, entry := range res.Entries {
		tagNames, tagsJoined := tagNamesFromEntry(entry.Tags)
		rows = append(rows, trashRowView{
			ID:               entry.ID,
			CategoryName:     entry.CategoryName,
			AmountFormatted:  money.Format(entry.AmountMinor, money.List),
			DateShort:        formatDateShort(tr, entry.OccurredOn),
			DateLong:         formatDateLong(tr, entry.OccurredOn),
			DeletedDateShort: formatTrashDeletedDate(tr, h.loc, entry.DeletedAt),
			Note:             entry.Note,
			PaymentKey:       paymentMethodKey(entry.PaymentMethod),
			ProjectName:      entry.ProjectName,
			Tags:             tagNames,
			TagsNames:        tagsJoined,
		})
	}

	loadMoreURL := ""
	if res.NextCursor != "" {
		v := url.Values{}
		v.Set("cursor", res.NextCursor)
		loadMoreURL = "/trash?" + v.Encode()
	}

	trashView := trashPageView{
		Rows:        rows,
		LoadMoreURL: loadMoreURL,
	}

	if isHTMX(e.Request) && cursor != "" {
		return h.renderer.renderPartial(e, http.StatusOK, "trash_page_rows", trashView)
	}

	return h.renderer.render(e, http.StatusOK, "trash", pageData{
		TitleKey:  "trash.title",
		ShowNav:   true,
		ActiveNav: "trash",
		Trash:     trashView,
	})
}

func (h *Handler) handleTrashRestore(e *core.RequestEvent, ctx context.Context, svc *ledger.Service, accountID string, restored ledger.Entry) error {
	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/trash")
	}

	rem, err := svc.Trash(ctx, accountID, "", 1)
	if err != nil {
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderer.renderPartial(e, http.StatusOK, "trash_restored_response", trashRestoredResponseView{
		Row:     toRowView(tr, restored, false),
		IsEmpty: len(rem.Entries) == 0,
	})
}

func formatTrashDeletedDate(tr *i18n.Translator, loc *time.Location, rawDeletedAt string) string {
	rawDeletedAt = strings.TrimSpace(rawDeletedAt)
	if rawDeletedAt == "" {
		return ""
	}
	if t, err := time.Parse(types.DefaultDateLayout, rawDeletedAt); err == nil {
		return formatDateShort(tr, t.In(loc).Format(ledger.DateLayout))
	}
	if t, err := time.Parse(time.RFC3339, rawDeletedAt); err == nil {
		return formatDateShort(tr, t.In(loc).Format(ledger.DateLayout))
	}
	if len(rawDeletedAt) >= 10 {
		return formatDateShort(tr, rawDeletedAt[:10])
	}
	return rawDeletedAt
}
