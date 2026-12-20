package ui

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"unicode"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/web"
)

// AppVersion is shown in the column footer and, through the footer.version i18n key, on the sign-in page.
const AppVersion = "v1.12.0"

type pageData struct {
	Lang      string
	TitleKey  string
	TitleName string
	ShowNav   bool
	ActiveNav string
	Version   string
	// Commit is the full VCS revision of the build; CommitShort is its first 7 characters.
	// Both are empty when Go recorded no revision.
	Commit      string
	CommitShort string
	UserEmail   string
	// UserName is the account's display name; the shell falls back to UserEmail when empty.
	UserName string
	// UserInitials is the one or two letters shown in the shell's avatar.
	UserInitials string
	// DraftScope is the opaque signed-in account id; the browser keys saved form
	// drafts with it (NS-071) so two accounts in one browser never share a draft.
	// It is never an e-mail address and is empty on the sign-in page.
	DraftScope string
	// HideFab hides the floating Add button (Add and Edit pages).
	HideFab bool

	// Login page fields
	Email    string
	Next     string
	ErrorKey string
	// ErrorMinutes is the {minutes} parameter of the lockout message (0 when unused).
	ErrorMinutes int
	HasError     bool
	NoticeKey    string

	// M2b-2 expense CRUD view models
	ExpenseForm expenseFormData
	QuickAdd    quickAddView
	Recent      []expenseRowView
	Ledger      ledgerPageView
	EditForm    expenseEditView

	// M3 summary and trash view models
	Summary summaryPageView
	Trash   trashPageView

	// M6a import / export view model
	Data dataPageView

	// M6b backup counts shown on Settings
	Backup backupView
	// NS-092 "Your name" card shown on Settings
	SettingsName settingsNameView
	// NS-114 "Change password" card shown on Settings
	SettingsPassword settingsPasswordView

	// M7c category management view model
	Categories categoriesView

	// G2 tag management view model
	Tags tagsView

	// NS-053 projects management view model
	Projects projectsView
	// NS-055 project detail view model
	ProjectDetail projectDetailView

	// B2 recurring bills view model
	Bills billsView
	// H0 bill detail view model
	BillDetail billDetailView
	// B4 dashboard view model
	Dashboard dashboardView
}

type renderer struct {
	pages    map[string]*template.Template
	partials *template.Template
	bundle   *i18n.Bundle
}

func newRenderer(bundle *i18n.Bundle, assetURL func(string) (string, error)) (*renderer, error) {
	pageFiles := map[string]string{
		"login":          "templates/pages/login.html",
		"add":            "templates/pages/add.html",
		"ledger":         "templates/pages/ledger.html",
		"edit":           "templates/pages/edit.html",
		"summary":        "templates/pages/summary.html",
		"trash":          "templates/pages/trash.html",
		"settings":       "templates/pages/settings.html",
		"data":           "templates/pages/data.html",
		"categories":     "templates/pages/categories.html",
		"tags":           "templates/pages/tags.html",
		"projects":       "templates/pages/projects.html",
		"project_detail": "templates/pages/project_detail.html",
		"bills":          "templates/pages/bills.html",
		"bill_detail":    "templates/pages/bill_detail.html",
		"dashboard":      "templates/pages/dashboard.html",
	}

	placeholderFuncs := template.FuncMap{
		"T":     func(key string, _ ...any) string { return key },
		"asset": assetURL,
	}

	pages := make(map[string]*template.Template, len(pageFiles))
	for name, pagePath := range pageFiles {
		tmpl, err := template.New("layout").Funcs(placeholderFuncs).ParseFS(
			web.Templates,
			"templates/layout.html",
			"templates/partials/*.html",
			pagePath,
		)
		if err != nil {
			return nil, fmt.Errorf("parse page template %q: %w", name, err)
		}
		pages[name] = tmpl
	}

	partials, err := template.New("partials").Funcs(placeholderFuncs).ParseFS(
		web.Templates,
		"templates/partials/*.html",
	)
	if err != nil {
		return nil, fmt.Errorf("parse partial templates: %w", err)
	}

	return &renderer{
		pages:    pages,
		partials: partials,
		bundle:   bundle,
	}, nil
}

func (r *renderer) render(e *core.RequestEvent, status int, page string, data pageData) error {
	base, ok := r.pages[page]
	if !ok {
		return fmt.Errorf("unknown page template %q", page)
	}

	lang := i18n.LangFromRequest(e.Request)
	tr := r.bundle.Translator(lang)

	data.Lang = tr.Lang()
	data.Version = AppVersion
	data.Commit = buildCommit()
	data.CommitShort = shortCommit(data.Commit)

	if sess, ok := SessionFromContext(e.Request.Context()); ok && sess.User != nil {
		data.UserEmail = sess.User.Email()
		data.UserName = strings.TrimSpace(sess.User.GetString("name"))
		data.UserInitials = initials(data.UserName, data.UserEmail)
		data.DraftScope = sess.AccountID
	}

	cloned, err := base.Clone()
	if err != nil {
		return fmt.Errorf("clone template %q: %w", page, err)
	}
	cloned.Funcs(template.FuncMap{
		"T": tr.T,
	})

	var buf bytes.Buffer
	if err := cloned.ExecuteTemplate(&buf, "layout", data); err != nil {
		return fmt.Errorf("execute template %q: %w", page, err)
	}

	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	e.Response.WriteHeader(status)
	_, err = e.Response.Write(buf.Bytes())
	return err
}

func (r *renderer) renderPartial(e *core.RequestEvent, status int, name string, data any) error {
	lang := i18n.LangFromRequest(e.Request)
	tr := r.bundle.Translator(lang)

	cloned, err := r.partials.Clone()
	if err != nil {
		return fmt.Errorf("clone partials for %q: %w", name, err)
	}
	cloned.Funcs(template.FuncMap{
		"T": tr.T,
	})

	var buf bytes.Buffer
	if err := cloned.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("execute partial %q: %w", name, err)
	}

	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	e.Response.WriteHeader(status)
	_, err = e.Response.Write(buf.Bytes())
	return err
}

// initials returns up to two upper-case letters for the shell avatar: the first letters of the
// first two words of the display name, or of the e-mail's local part when the name is empty.
func initials(name, email string) string {
	src := name
	if src == "" {
		src, _, _ = strings.Cut(email, "@")
	}
	words := strings.FieldsFunc(src, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	var out []rune
	for _, w := range words {
		if len(out) == 2 {
			break
		}
		out = append(out, unicode.ToUpper([]rune(w)[0]))
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}
