package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/parser"
)

// Focus targets for the expense form. Exactly one element per rendered state
// carries autofocus; the empty string means the form has none.
const (
	focusAmount  = "amount"
	focusSave    = "save"
	focusNone    = ""
	focusDate    = "date"
	focusPayment = "payment"
	focusProject = "project"
	focusCat     = "category"
)

// attentionView marks fields the parser was unsure about (FR-AI4, FR-UI2).
// It is separate from validation errors so a parser doubt is never shown as "invalid".
type attentionView struct {
	Amount        bool
	CategoryID    bool
	OccurredOn    bool
	PaymentMethod bool
	ProjectID     bool
}

// aiMetaView carries the raw quick-add text and parser confidence into hidden
// inputs of a form produced by /parse (FR-AI8). The values are untrusted on the way back.
type aiMetaView struct {
	SourceText string
	Confidence string
}

// quickAddView drives the quick-add form partial.
type quickAddView struct {
	Enabled        bool
	Text           string
	ErrorKey       string
	Autofocus      bool
	OOB            bool
	CategoriesJSON string
	// NoDraft keeps the box out of form drafts: set on an Add page opened with
	// Duplicate, where nothing is saved or restored (NS-071).
	NoDraft bool
}

// quickAddFor builds the quick-add view; it is disabled when parsing is off.
func (h *Handler) quickAddFor(cats []ledger.Category, text, errKey string, autofocus bool) quickAddView {
	if h.parser == nil {
		return quickAddView{}
	}
	names := make([]string, len(cats))
	for i, c := range cats {
		names[i] = c.Name
	}
	raw, err := json.Marshal(names)
	if err != nil {
		raw = []byte("[]")
	}
	return quickAddView{
		Enabled:        true,
		Text:           text,
		ErrorKey:       errKey,
		Autofocus:      autofocus,
		CategoriesJSON: string(raw),
	}
}

// defaultFormFocus is where autofocus lives on a plain Add page: the quick-add
// box when it exists, otherwise the amount field.
func (h *Handler) defaultFormFocus() string {
	if h.parser == nil {
		return focusAmount
	}
	return focusNone
}

// aiMetaFromInput keeps the hidden ai_* inputs when a form is re-rendered after
// a failed validation, so a corrected Save still records them.
func aiMetaFromInput(in ledger.Input) *aiMetaView {
	if in.AISourceText == "" {
		return nil
	}
	conf := ""
	if in.AIConfidencePct >= 0 && in.AIConfidencePct <= 100 {
		conf = strconv.Itoa(in.AIConfidencePct)
	}
	return &aiMetaView{SourceText: in.AISourceText, Confidence: conf}
}

// formFromProposal maps a parser proposal onto the expense form. It never
// invents a value the parser did not return.
func formFromProposal(prop parser.Proposal, text string, cats []ledger.Category) expenseFormData {
	vals := ledger.Input{
		ProjectID:     prop.ProjectID,
		CategoryID:    prop.CategoryID,
		OccurredOn:    prop.OccurredOn,
		PaymentMethod: prop.PaymentMethod,
		Note:          prop.Note,
	}
	if prop.AmountMinor > 0 {
		vals.Amount = money.FormValue(prop.AmountMinor)
	}

	var check attentionView
	for _, f := range prop.Attention {
		switch f {
		case parser.FieldAmount:
			check.Amount = true
		case parser.FieldCategory:
			check.CategoryID = true
		case parser.FieldDate:
			check.OccurredOn = true
		case parser.FieldPayment:
			check.PaymentMethod = true
		case parser.FieldProject:
			check.ProjectID = true
		}
	}

	focus := focusSave
	switch {
	case check.Amount:
		focus = focusAmount
	case check.CategoryID:
		focus = focusCat
	case check.OccurredOn:
		focus = focusDate
	case check.PaymentMethod:
		focus = focusPayment
	case check.ProjectID:
		focus = focusProject
	}

	return expenseFormData{
		Values:     vals,
		TagsRaw:    strings.Join(prop.Tags, ", "),
		Categories: cats,
		Check:      check,
		Focus:      focus,
		AI: &aiMetaView{
			SourceText: text,
			Confidence: strconv.Itoa(prop.ConfidencePct),
		},
	}
}

// handleParsePost turns quick-add text into a pre-filled expense form (FR-AI1..AI4).
// It only proposes: nothing is written to the database here.
func (h *Handler) handleParsePost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	if h.parser == nil {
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
		return h.renderer.renderPartial(e, http.StatusOK, "expense_form", h.emptyForm(svc, cats, projects, tags, focusAmount))
	}

	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	text := e.Request.FormValue("text")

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
	pcats := make([]parser.Category, len(cats))
	for i, c := range cats {
		pcats[i] = parser.Category{ID: c.ID, Name: c.Name}
	}

	pprojects := make([]parser.Project, len(projects))
	for i, p := range projects {
		pprojects[i] = parser.Project{ID: p.ID, Name: p.Name}
	}

	prop, perr := h.parser.Parse(ctx, parser.Input{
		Text:       text,
		Categories: pcats,
		Tags:       tags,
		Projects:   pprojects,
		Now:        h.now(),
		Loc:        h.loc,
	})

	if errors.Is(perr, parser.ErrTextTooLong) {
		return h.renderParseTooLong(e, svc, sess.AccountID, cats, projects, tags, text)
	}

	var form expenseFormData
	if perr != nil {
		// Never fail the user on parser problems; log without the typed text.
		h.logger.Error("quick-add parse failed", "err", perr)
		form = h.emptyForm(svc, cats, projects, tags, focusAmount)
	} else {
		form = formFromProposal(prop, text, cats)
		form.DateIsDefault = prop.OccurredOn == svc.Today()
		form.Projects = projects
		form.TagSuggestions = tags
		form.AttachHint = true
	}

	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "expense_form", form)
	}
	qa := h.quickAddFor(cats, text, "", false)
	return h.renderAddPage(e, http.StatusOK, svc, sess.AccountID, form, qa)
}

// renderParseTooLong shows the keyed error next to the quick-add input and leaves
// the expense form region untouched (htmx) or default (plain).
func (h *Handler) renderParseTooLong(e *core.RequestEvent, svc *ledger.Service, accountID string, cats []ledger.Category, projects []ledger.Project, tags []string, text string) error {
	qa := h.quickAddFor(cats, text, "quickadd.error.too_long", true)
	if isHTMX(e.Request) {
		// Swap only the out-of-band quick-add form; the target region stays as it is.
		qa.OOB = true
		e.Response.Header().Set("HX-Reswap", "none")
		return h.renderer.renderPartial(e, http.StatusUnprocessableEntity, "quick_add_form", qa)
	}
	return h.renderAddPage(e, http.StatusUnprocessableEntity, svc, accountID, h.emptyForm(svc, cats, projects, tags, focusNone), qa)
}

func (h *Handler) emptyForm(svc *ledger.Service, cats []ledger.Category, projects []ledger.Project, tags []string, focus string) expenseFormData {
	return expenseFormData{
		Values:         ledger.Input{OccurredOn: svc.Today()},
		DateIsDefault:  true,
		TagSuggestions: tags,
		Categories:     cats,
		Projects:       projects,
		Focus:          focus,
		AttachHint:     h.parser != nil,
	}
}

// renderAddPage renders the full Add page with the given form and quick-add state.
func (h *Handler) renderAddPage(e *core.RequestEvent, status int, svc *ledger.Service, accountID string, form expenseFormData, qa quickAddView) error {
	recent, err := svc.Recent(e.Request.Context(), accountID, ledger.DefaultRecentLimit)
	if err != nil {
		return h.internalError(e, err)
	}
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	return h.renderer.render(e, status, "add", pageData{
		TitleKey:    "add.title",
		ShowNav:     true,
		ActiveNav:   "add",
		HideFab:     true,
		ExpenseForm: form,
		QuickAdd:    qa,
		Recent:      toRowViews(tr, recent, true),
	})
}

// aiConfidenceFromForm parses ai_confidence; anything unparseable becomes -1,
// which ledger.Create treats as "no confidence".
func aiConfidenceFromForm(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return -1
	}
	return n
}
