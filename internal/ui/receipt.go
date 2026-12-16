package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

const (
	// maxRequestBytes caps a create or update body: the 25 MiB photo receipt plus form fields (RC-6).
	maxRequestBytes = 26 << 20
	// multipartMemory is how much of a multipart body stays in memory; larger parts go to temp files.
	multipartMemory = 1 << 20
	// recoverPrefixBytes is how much of the body is kept so typed values survive a failed parse.
	recoverPrefixBytes = 256 << 10
	maxRecoveredValue  = 64 << 10
)

// expenseSubmission is a parsed create or update request.
type expenseSubmission struct {
	In ledger.Input
	// TagsRaw preserves what the user typed in the Tags field on validation errors.
	TagsRaw string
	// ReceiptErrKey is set when the body could not be accepted (over the cap or unreadable).
	ReceiptErrKey string
	// ReceiptErrMaxMB is the {max} parameter for error.receipt.over_max (0 when unused).
	ReceiptErrMaxMB int
	// FileSent reports that the browser sent a receipt file with this request.
	FileSent bool
	cleanup  func()
}

// prefixRecorder remembers the first bytes of a body for value recovery.
type prefixRecorder struct {
	rc  io.ReadCloser
	buf bytes.Buffer
	max int
}

func (p *prefixRecorder) Read(b []byte) (int, error) {
	n, err := p.rc.Read(b)
	if n > 0 && p.buf.Len() < p.max {
		room := min(p.max-p.buf.Len(), n)
		p.buf.Write(b[:room])
	}
	return n, err
}

func (p *prefixRecorder) Close() error { return p.rc.Close() }

// readExpenseForm parses a create or update body, urlencoded or multipart. The
// body is capped, large multipart parts spill to temp files, and the caller must
// run the returned cleanup (it removes those temp files). Typed values are kept
// on every error so the form can be re-rendered.
func (h *Handler) readExpenseForm(e *core.RequestEvent) *expenseSubmission {
	r := e.Request
	sub := &expenseSubmission{cleanup: func() {}}
	r.Body = http.MaxBytesReader(e.Response, r.Body, maxRequestBytes)

	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isMultipart := mediaType == "multipart/form-data"

	var recorder *prefixRecorder
	if isMultipart {
		recorder = &prefixRecorder{rc: r.Body, max: recoverPrefixBytes}
		r.Body = recorder
	}

	var err error
	if isMultipart {
		err = r.ParseMultipartForm(multipartMemory)
	} else {
		err = r.ParseForm()
	}
	if form := r.MultipartForm; form != nil {
		sub.cleanup = func() { _ = form.RemoveAll() }
	}

	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			sub.ReceiptErrKey = "error.receipt.over_max"
			sub.ReceiptErrMaxMB = 25
		} else {
			sub.ReceiptErrKey = "error.receipt.type"
		}
		if isMultipart {
			vals := recoverMultipartValues(recorder.buf.Bytes(), params["boundary"])
			sub.In = inputFromValues(vals.Get)
			sub.TagsRaw = vals.Get("tags")
		}
		return sub
	}

	sub.In = inputFromValues(r.FormValue)
	sub.TagsRaw = r.FormValue("tags")
	sub.In.RemoveReceipt = r.FormValue("remove_receipt") != ""

	if isMultipart {
		file, header, ferr := r.FormFile("receipt")
		if ferr == nil {
			_ = file.Close()
			f, nerr := filesystem.NewFileFromMultipart(header)
			if nerr != nil {
				sub.ReceiptErrKey = "error.receipt.type"
				return sub
			}
			sub.FileSent = true
			sub.In.Receipt = f
		}
	}
	return sub
}

// recoverMultipartValues reads the plain text fields from the captured start of a
// multipart body, stopping at the first part it cannot read. File parts are skipped.
func recoverMultipartValues(prefix []byte, boundary string) url.Values {
	vals := url.Values{}
	if boundary == "" {
		return vals
	}
	mr := multipart.NewReader(bytes.NewReader(prefix), boundary)
	for {
		part, err := mr.NextPart()
		if err != nil {
			return vals
		}
		if part.FileName() != "" || part.FormName() == "" {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(part, maxRecoveredValue))
		vals.Add(part.FormName(), string(b))
	}
}

// receiptFrameCSP is the app CSP with same-origin framing allowed so a browser's
// built-in PDF viewer can show the file.
var receiptFrameCSP = strings.Replace(contentSecurityPolicy, "frame-ancestors 'none'", "frame-ancestors 'self'", 1)

// handleReceiptGet serves a receipt through the signed-in session only (FR-A2).
func (h *Handler) handleReceiptGet(e *core.RequestEvent) error {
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
	rc, contentType, _, err := svc.OpenReceipt(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}
	defer rc.Close()

	ext := ledger.ReceiptExtension(contentType)
	disposition := "inline"
	if ext == "" {
		ext = "bin"
		disposition = "attachment"
	}
	if e.Request.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}

	hdr := e.Response.Header()
	hdr.Set("Content-Type", contentType)
	hdr.Set("Content-Disposition", fmt.Sprintf(`%s; filename="receipt-%s.%s"`, disposition, entry.OccurredOn, ext))
	hdr.Set("Cache-Control", "private, no-store")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("X-Frame-Options", "SAMEORIGIN")
	hdr.Set("Content-Security-Policy", receiptFrameCSP)
	e.Response.WriteHeader(http.StatusOK)
	if _, err := io.Copy(e.Response, rc); err != nil {
		h.logger.Warn("receipt stream interrupted", "err", err)
	}
	return nil
}

type receiptDialogView struct {
	ID              string
	AmountFormatted string
	CategoryName    string
	DateShort       string
	DateLong        string
	IsPDF           bool
}

// handleReceiptViewGet returns the receipt viewer modal dialog fragment (RV-2).
func (h *Handler) handleReceiptViewGet(e *core.RequestEvent) error {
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
	rc, contentType, _, err := svc.OpenReceipt(ctx, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.notFound(e)
		}
		return h.internalError(e, err)
	}
	_ = rc.Close()

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	rv := toRowView(tr, entry, true)

	e.Response.Header().Set("Cache-Control", "private, no-store")
	return h.renderer.renderPartial(e, http.StatusOK, "receipt_dialog", receiptDialogView{
		ID:              entry.ID,
		AmountFormatted: rv.AmountFormatted,
		CategoryName:    rv.CategoryName,
		DateShort:       rv.DateShort,
		DateLong:        rv.DateLong,
		IsPDF:           contentType == "application/pdf",
	})
}
