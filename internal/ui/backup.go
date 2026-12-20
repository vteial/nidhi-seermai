package ui

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

type backupView struct {
	Counts ledger.BackupCounts
}

// handleSettingsGet renders Settings with the user's name state and backup counts.
func (h *Handler) handleSettingsGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok || sess.User == nil {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	return h.renderSettings(e, http.StatusOK, sess.AccountID, settingsNameView{
		Value: strings.TrimSpace(sess.User.GetString("name")),
		Saved: e.Request.URL.Query().Get("saved") == "name",
	}, settingsPasswordView{})
}

func (h *Handler) renderSettings(e *core.RequestEvent, status int, accountID string, nameView settingsNameView, pwView settingsPasswordView) error {
	counts, err := h.ledgerService(e.App).CountBackup(e.Request.Context(), accountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderer.render(e, status, "settings", pageData{
		TitleKey:         "settings.title",
		ShowNav:          true,
		ActiveNav:        "settings",
		Backup:           backupView{Counts: counts},
		SettingsName:     nameView,
		SettingsPassword: pwView,
	})
}

// handleBackupGet streams the backup zip of the caller's account.
func (h *Handler) handleBackupGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	// A download started by another site is refused; same-origin, same-site,
	// "none" (typed address, bookmark) and absent are served.
	if e.Request.Header.Get("Sec-Fetch-Site") == "cross-site" {
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return e.String(http.StatusForbidden, tr.T("error.csrf_rejected"))
	}
	svc := h.ledgerService(e.App)

	// A download can take a while: lift the server's write deadline.
	_ = http.NewResponseController(e.Response).SetWriteDeadline(time.Time{})

	hd := e.Response.Header()
	hd.Set("Content-Type", "application/zip")
	hd.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nidhi-seermai-backup-%s.zip"`, svc.Today()))
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	e.Response.WriteHeader(http.StatusOK)

	_, err := svc.BackupZip(e.Request.Context(), sess.AccountID, ledger.BackupMeta{
		AppTZ: h.loc.String(),
		Now:   h.now(),
	}, e.Response)
	if err != nil {
		// The status line is already sent; the truncated zip is invalid by design.
		h.logger.Error("backup zip failed", "err", err)
	}
	return nil
}
