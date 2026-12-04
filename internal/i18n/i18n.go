package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
)

const (
	DefaultLang    = "en"
	LangCookieName = "lang"
)

// SupportedLangs lists the language codes recognized by the app.
var SupportedLangs = []string{"en", "ta"}

//go:embed messages/*.json
var messagesFS embed.FS

// Bundle holds all loaded message catalogs keyed by language code.
type Bundle struct {
	messages map[string]map[string]string
	logger   *slog.Logger
}

// New loads the embedded en.json and ta.json message catalogs.
func New(logger *slog.Logger) (*Bundle, error) {
	if logger == nil {
		logger = slog.Default()
	}

	b := &Bundle{
		messages: make(map[string]map[string]string, len(SupportedLangs)),
		logger:   logger,
	}

	for _, lang := range SupportedLangs {
		raw, err := messagesFS.ReadFile("messages/" + lang + ".json")
		if err != nil {
			return nil, fmt.Errorf("read messages/%s.json: %w", lang, err)
		}

		var catalog map[string]string
		if err := json.Unmarshal(raw, &catalog); err != nil {
			return nil, fmt.Errorf("parse messages/%s.json: %w", lang, err)
		}
		if catalog == nil {
			catalog = map[string]string{}
		}
		b.messages[lang] = catalog
	}

	return b, nil
}

// LangFromRequest resolves the active language from the "lang" cookie, defaulting to "en".
func LangFromRequest(r *http.Request) string {
	if r == nil {
		return DefaultLang
	}
	c, err := r.Cookie(LangCookieName)
	if err != nil {
		return DefaultLang
	}
	return NormalizeLang(c.Value)
}

// NormalizeLang returns lang if supported ("en" or "ta"), otherwise DefaultLang ("en").
func NormalizeLang(lang string) string {
	lang = strings.TrimSpace(strings.ToLower(lang))
	if slices.Contains(SupportedLangs, lang) {
		return lang
	}
	return DefaultLang
}

// Keys returns the sorted list of keys defined for lang.
func (b *Bundle) Keys(lang string) []string {
	catalog := b.messages[lang]
	keys := make([]string, 0, len(catalog))
	for k := range catalog {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// HasKey reports whether lang defines key directly (without fallback).
func (b *Bundle) HasKey(lang, key string) bool {
	_, ok := b.messages[lang][key]
	return ok
}

// Translator binds a Bundle to a specific active language for a single request.
type Translator struct {
	bundle *Bundle
	lang   string
}

// Translator returns a Translator for lang (normalized to DefaultLang if unsupported).
func (b *Bundle) Translator(lang string) *Translator {
	return &Translator{
		bundle: b,
		lang:   NormalizeLang(lang),
	}
}

// Lang returns the active language code ("en" or "ta").
func (t *Translator) Lang() string {
	return t.lang
}

// T looks up key in the active language, falling back to English, then to key
// itself (logging a warning). Optional args are name/value pairs replacing
// "{name}" placeholders in the message string.
func (t *Translator) T(key string, args ...any) string {
	msg, ok := t.bundle.messages[t.lang][key]
	if !ok && t.lang != DefaultLang {
		msg, ok = t.bundle.messages[DefaultLang][key]
	}
	if !ok {
		t.bundle.logger.Warn("missing i18n key", "lang", t.lang, "key", key)
		return key
	}

	if len(args) == 0 {
		return msg
	}

	if len(args)%2 != 0 {
		t.bundle.logger.Warn("odd number of i18n template arguments", "key", key, "argc", len(args))
	}

	pairs := make([]string, 0, (len(args)/2)*2)
	for i := 0; i+1 < len(args); i += 2 {
		name := fmt.Sprint(args[i])
		val := fmt.Sprint(args[i+1])
		pairs = append(pairs, "{"+name+"}", val)
	}
	if len(pairs) == 0 {
		return msg
	}
	return strings.NewReplacer(pairs...).Replace(msg)
}
