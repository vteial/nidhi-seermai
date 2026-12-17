package ui

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// maxImportBody is the request body cap for import uploads: the CSV limit
	// plus room for multipart framing.
	maxImportBody = ledger.MaxCSVBytes + 64<<10
	// previewRowLimit is how many rows the preview table shows.
	previewRowLimit = 100

	modeForm    = "form"
	modePreview = "preview"
	modeResult  = "result"
)

type importRowView struct {
	Line       int
	Date       string
	Amount     string
	Category   string
	PaymentKey string
	Note       string
	Tags       string
	Project    string
	StatusKey  string
	Status     string
}

type importErrorItemView struct {
	Field  string
	Reason string
}

type importErrorRowView struct {
	Line  int
	Items []importErrorItemView
}

type importPreviewView struct {
	CSVText        string
	Total          int
	OK             int
	Duplicates     int
	Errors         int
	NewTags        int
	NewProjects    int
	Shown          int
	Truncated      bool
	Rows           []importRowView
	ErrorRows      []importErrorRowView
	CanConfirm     bool
	NothingToDo    bool
	OnlyDuplicates bool
}

type importResultView struct {
	Created           int
	TagsCreated       int
	ProjectsCreated   int
	SkippedDuplicates int
	SkippedErrors     int
	HasLedger         bool
	LedgerURL         string
	LedgerLabel       string
}

type dataPageView struct {
	Mode      string
	ErrorText string
	Preview   importPreviewView
	Result    importResultView
}

func (h *Handler) handleDataGet(e *core.RequestEvent) error {
	return h.renderData(e, http.StatusOK, dataPageView{Mode: modeForm})
}

func (h *Handler) renderData(e *core.RequestEvent, status int, v dataPageView) error {
	return h.renderer.render(e, status, "data", pageData{
		TitleKey:  "data.title",
		ShowNav:   true,
		ActiveNav: "data",
		Data:      v,
	})
}

func (h *Handler) renderDataFileError(e *core.RequestEvent, key string, args ...any) error {
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderData(e, http.StatusUnprocessableEntity, dataPageView{
		Mode:      modeForm,
		ErrorText: tr.T(key, args...),
	})
}

// fileErrorKey maps a file-level ledger error to its i18n key and parameters.
func fileErrorKey(err error) (string, []any, bool) {
	var le *ledger.Error
	if !errors.As(err, &le) {
		return "", nil, false
	}
	switch le.Reason {
	case ledger.ReasonCSVTooLarge:
		return "import.file_error.too_large", nil, true
	case ledger.ReasonCSVTooManyRows:
		return "import.file_error.too_many_rows", nil, true
	case ledger.ReasonCSVEmpty:
		return "import.file_error.empty", nil, true
	case ledger.ReasonCSVEncoding:
		return "import.file_error.encoding", nil, true
	case ledger.ReasonCSVMissingColumn:
		return "import.file_error.missing_column", []any{"columns", le.Detail}, true
	case ledger.ReasonCSVMalformed:
		return "import.file_error.malformed", []any{"line", le.Detail}, true
	}
	return "", nil, false
}

// parseUpload applies the body cap and parses the multipart form. The caller
// must defer the returned cleanup. A non-empty key is a keyed user error (422).
func (h *Handler) parseUpload(e *core.RequestEvent) (cleanup func(), key string) {
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, maxImportBody)
	err := e.Request.ParseMultipartForm(multipartMemory)
	cleanup = func() {
		if e.Request.MultipartForm != nil {
			_ = e.Request.MultipartForm.RemoveAll()
		}
	}
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return cleanup, "import.file_error.too_large"
		}
		return cleanup, "import.file_error.unreadable"
	}
	return cleanup, ""
}

func (h *Handler) handleImportPost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	cleanup, key := h.parseUpload(e)
	defer cleanup()
	if key != "" {
		return h.renderDataFileError(e, key)
	}

	f, _, err := e.Request.FormFile("file")
	if err != nil {
		return h.renderDataFileError(e, "import.file_error.no_file")
	}
	defer f.Close()
	data, err := readCapped(f)
	if err != nil {
		return h.internalError(e, err)
	}

	svc := h.ledgerService(e.App)
	pv, err := svc.PreviewCSV(e.Request.Context(), sess.AccountID, strings.NewReader(string(data)))
	if err != nil {
		if k, args, ok := fileErrorKey(err); ok {
			return h.renderDataFileError(e, k, args...)
		}
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	view := buildPreviewView(tr, pv, string(data))
	return h.renderData(e, http.StatusOK, dataPageView{Mode: modePreview, Preview: view})
}

func (h *Handler) handleImportConfirmPost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	cleanup, key := h.parseUpload(e)
	defer cleanup()
	if key != "" {
		return h.renderDataFileError(e, key)
	}

	text := e.Request.FormValue("csv_text")
	if len(text) > ledger.MaxCSVBytes {
		return h.renderDataFileError(e, "import.file_error.too_large")
	}
	include := e.Request.FormValue("include_duplicates") != ""

	svc := h.ledgerService(e.App)
	res, err := svc.ImportCSV(e.Request.Context(), sess.AccountID, sess.User.Id, strings.NewReader(text), include)
	if err != nil {
		if k, args, ok := fileErrorKey(err); ok {
			return h.renderDataFileError(e, k, args...)
		}
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	rv := importResultView{
		Created:           res.Created,
		TagsCreated:       res.TagsCreated,
		ProjectsCreated:   res.ProjectsCreated,
		SkippedDuplicates: res.SkippedDuplicate,
		SkippedErrors:     res.SkippedError,
	}
	if res.Created > 0 && res.EarliestMonth != "" {
		rv.HasLedger = true
		rv.LedgerURL = "/ledger?" + url.Values{"month": {res.EarliestMonth}}.Encode()
		rv.LedgerLabel = tr.T("import.result.view_ledger", "month", formatMonthLabel(tr, res.EarliestMonth))
	}
	return h.renderData(e, http.StatusOK, dataPageView{Mode: modeResult, Result: rv})
}

// readCapped reads at most the CSV limit plus one byte, so the ledger service
// can report an oversized file with its own typed error.
func readCapped(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, ledger.MaxCSVBytes+1))
}

func buildPreviewView(tr *i18n.Translator, pv ledger.ImportPreview, text string) importPreviewView {
	v := importPreviewView{
		CSVText:     text,
		Total:       len(pv.Rows),
		OK:          pv.OK,
		Duplicates:  pv.Duplicates,
		Errors:      pv.Errors,
		NewTags:     pv.NewTags,
		NewProjects: pv.NewProjects,
	}
	for i, r := range pv.Rows {
		if i < previewRowLimit {
			v.Rows = append(v.Rows, toImportRowView(tr, r))
		}
		if r.Status == ledger.StatusError {
			v.ErrorRows = append(v.ErrorRows, toImportErrorRow(tr, r))
		}
	}
	v.Shown = len(v.Rows)
	v.Truncated = v.Total > v.Shown
	v.CanConfirm = pv.OK > 0 || pv.Duplicates > 0
	v.NothingToDo = pv.OK == 0 && pv.Duplicates == 0
	v.OnlyDuplicates = pv.OK == 0 && pv.Duplicates > 0
	return v
}

func toImportRowView(tr *i18n.Translator, r ledger.ImportRow) importRowView {
	rv := importRowView{
		Line:       r.Line,
		Category:   r.CategoryName,
		PaymentKey: paymentMethodKey(r.PaymentMethod),
		Note:       r.Note,
		Tags:       strings.Join(r.Tags, ", "),
		Project:    r.Project,
		Status:     string(r.Status),
		StatusKey:  "import.status." + string(r.Status),
	}
	if r.Date != "" {
		rv.Date = r.Date
	}
	if r.AmountMinor > 0 {
		rv.Amount = money.Format(r.AmountMinor, money.List)
	} else {
		rv.Amount = r.RawAmount
	}
	return rv
}

func toImportErrorRow(tr *i18n.Translator, r ledger.ImportRow) importErrorRowView {
	out := importErrorRowView{Line: r.Line}
	for _, e := range r.Errors {
		out.Items = append(out.Items, importErrorItemView{
			Field:  tr.T("import.field." + e.Field),
			Reason: tr.T(rowErrorKey(e)),
		})
	}
	return out
}

// rowErrorKey maps a keyed row error to its i18n key.
func rowErrorKey(e ledger.RowError) string {
	switch e.Reason {
	case ledger.ReasonInvalidAmount:
		return moneyReasonKey(e.MoneyReason)
	case ledger.ReasonDateRequired:
		return "import.row_error.date_required"
	case ledger.ReasonDateInvalid:
		return "import.row_error.date_invalid"
	case ledger.ReasonCategoryRequired:
		return "import.row_error.category_required"
	case ledger.ReasonCategoryInvalid:
		return "import.row_error.category_invalid"
	case ledger.ReasonCategoryArchived:
		return "import.row_error.category_archived"
	case ledger.ReasonPaymentMethodInvalid:
		return "import.row_error.payment_method_invalid"
	case ledger.ReasonNoteTooLong:
		return "import.row_error.note_too_long"
	case ledger.ReasonTagsTooMany:
		return "import.row_error.tags_too_many"
	case ledger.ReasonTagNameTooLong:
		return "import.row_error.tag_too_long"
	case ledger.ReasonTagNameInvalid:
		return "import.row_error.tag_invalid"
	case ledger.ReasonProjectNameTooLong:
		return "import.row_error.project_too_long"
	case ledger.ReasonProjectNameInvalid:
		return "import.row_error.project_invalid"
	case ledger.ReasonProjectClosed:
		return "import.row_error.project_closed"
	}
	return "import.row_error.unknown"
}

// --- export -------------------------------------------------------------------

func (h *Handler) handleExportGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	svc := h.ledgerService(e.App)
	q := e.Request.URL.Query()

	from := strings.TrimSpace(q.Get("from"))
	to := strings.TrimSpace(q.Get("to"))
	var month string
	var filenameScope string
	if from != "" || to != "" {
		if err := ledger.ValidateDateRange(from, to); err != nil {
			tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
			return e.String(http.StatusUnprocessableEntity, tr.T(rangeErrorKey(err)))
		}
		switch {
		case from != "" && to != "":
			filenameScope = from + "-to-" + to
		case from != "":
			filenameScope = "from-" + from
		default:
			filenameScope = "to-" + to
		}
	} else {
		// Same month rule as the ledger: absent or invalid means the current month.
		month = strings.TrimSpace(q.Get("month"))
		if month != ledger.ExportMonthAll {
			if t, err := time.Parse(ledger.MonthLayout, month); err != nil || t.Format(ledger.MonthLayout) != month {
				month = svc.CurrentMonth()
			}
		}
		filenameScope = month
	}

	minMinor, maxMinor, amountView := parseAmountBounds(q.Get("min"), q.Get("max"))
	if amountView.hasError() {
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		key := amountView.MinErrKey
		if key == "" {
			key = amountView.MaxErrKey
		}
		return e.String(http.StatusUnprocessableEntity, tr.T(key))
	}
	tagID := strings.TrimSpace(q.Get("tag"))
	if tagID != "" {
		var err error
		tagID, _, err = normalizeTagFilter(e.Request.Context(), svc, sess.AccountID, tagID)
		if err != nil {
			return h.internalError(e, err)
		}
	}
	projectID := strings.TrimSpace(q.Get("project"))
	if projectID != "" {
		var err error
		projectID, _, err = normalizeProjectFilter(e.Request.Context(), svc, sess.AccountID, projectID)
		if err != nil {
			return h.internalError(e, err)
		}
	}

	hd := e.Response.Header()
	hd.Set("Content-Type", "text/csv; charset=utf-8")
	hd.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nidhi-seermai-%s-%s.csv"`, filenameScope, svc.Today()))
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	e.Response.WriteHeader(http.StatusOK)

	_, err := svc.ExportCSV(e.Request.Context(), sess.AccountID, ledger.ExportFilter{
		Month:      month,
		From:       from,
		To:         to,
		CategoryID: q.Get("category"),
		TagID:      tagID,
		ProjectID:  projectID,
		Query:      q.Get("q"),
		MinMinor:   minMinor,
		MaxMinor:   maxMinor,
	}, e.Response)
	if err != nil {
		// The status line is already sent; log and end the body.
		h.logger.Error("csv export failed", "err", err)
	}
	return nil
}

func (h *Handler) handleImportSampleGet(e *core.RequestEvent) error {
	hd := e.Response.Header()
	hd.Set("Content-Type", "text/csv; charset=utf-8")
	hd.Set("Content-Disposition", `attachment; filename="nidhi-seermai-import-sample.csv"`)
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	e.Response.WriteHeader(http.StatusOK)
	if err := ledger.WriteSampleCSV(e.Response); err != nil {
		h.logger.Error("sample csv failed", "err", err)
	}
	return nil
}

// exportURL builds the link to /export.csv for the filter shown on the ledger.
func exportURL(month, from, to, category, tag, project, q string, minMinor, maxMinor *int64) string {
	v := url.Values{}
	applyFilterParams(v, month, from, to, category, tag, project, q)
	if minMinor != nil {
		v.Set("min", money.FormValue(*minMinor))
	}
	if maxMinor != nil {
		v.Set("max", money.FormValue(*maxMinor))
	}
	return "/export.csv?" + v.Encode()
}
