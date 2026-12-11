package ui

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/pocketbase/pocketbase/core"
	"golang.org/x/crypto/bcrypt"
)

const (
	// SessionCookieName is the auth token cookie for the V1 web UI.
	SessionCookieName = "nidhi_seermai_session"

	// DefaultPostLoginPath is where users land after sign-in when no valid next path is given.
	DefaultPostLoginPath = "/"

	defaultSessionMaxAge = 86400 * 7
)

type sessionContextKey struct{}

// Session holds the authenticated PocketBase users record and its owning account ID.
type Session struct {
	User      *core.Record
	AccountID string
}

// WithSession attaches s to ctx.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, s)
}

// SessionFromContext extracts the authenticated Session from ctx, if present.
func SessionFromContext(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionContextKey{}).(Session)
	return s, ok
}

// SafeNextPath validates a post-login redirect target, allowing only same-origin
// relative paths and falling back to DefaultPostLoginPath ("/").
func SafeNextPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DefaultPostLoginPath
	}
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
		return DefaultPostLoginPath
	}
	if strings.ContainsAny(s, "\r\n\x00\\") {
		return DefaultPostLoginPath
	}

	u, err := url.Parse(s)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return DefaultPostLoginPath
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return DefaultPostLoginPath
	}
	if u.Path == "/login" || u.Path == "/logout" {
		return DefaultPostLoginPath
	}

	return s
}

func isHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(proto, "https")
}

func resolveSession(app core.App, r *http.Request) (Session, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return Session{}, false
	}

	rec, err := app.FindAuthRecordByToken(c.Value, core.TokenTypeAuth)
	if err != nil || rec == nil {
		return Session{}, false
	}

	// Only allow records from the app "users" collection (never _superusers).
	if rec.Collection().Name != "users" {
		return Session{}, false
	}

	return Session{
		User:      rec,
		AccountID: rec.GetString("account"),
	}, true
}

var (
	dummyHashOnce sync.Once
	dummyHash     []byte
)

func verifyDummyPassword(password string) {
	dummyHashOnce.Do(func() {
		h, err := bcrypt.GenerateFromPassword([]byte("nidhi-seermai-dummy-timing-equalizer"), bcrypt.DefaultCost)
		if err == nil {
			dummyHash = h
		}
	})
	if len(dummyHash) > 0 {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
	}
}
