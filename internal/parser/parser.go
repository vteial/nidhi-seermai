// Package parser implements the AIParser interface for the Nidhi Seermai quick-add
// text box. The rules parser is deterministic, offline, and never writes to
// any database. It only proposes; the caller (and ultimately the user) commits.
//
// Allowed imports: standard library plus internal/money only.
// No PocketBase, no HTTP, no database, no templates, no network.
// No goroutines, no package-level mutable state.
// Confidence is an integer percent; no floating-point types are used.
// The caller passes Input.Now and Input.Loc; the wall clock is never read here.
package parser

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vteial/nidhi-seermai/internal/money"
)

// ── Public types ─────────────────────────────────────────────────────────────

// Category represents an active (non-archived) category supplied by the caller.
type Category struct {
	ID   string
	Name string
}

// Project is an open project supplied by the caller for ~project matching.
type Project struct {
	ID   string
	Name string
}

// Field names which fields need attention in the UI.
type Field string

const (
	FieldAmount   Field = "amount"
	FieldCategory Field = "category"
	FieldDate     Field = "date"
	FieldPayment  Field = "payment"
	FieldProject  Field = "project"
)

// fieldOrder defines the canonical order for Attention entries.
var fieldOrder = map[Field]int{
	FieldAmount:   0,
	FieldCategory: 1,
	FieldDate:     2,
	FieldPayment:  3,
	FieldProject:  4,
}

// Proposal is what the rules parser returns. It never writes to the DB.
type Proposal struct {
	AmountMinor   int64    // 0 = none found
	CategoryID    string   // "" = unresolved
	CategoryName  string   // "" = unresolved
	OccurredOn    string   // YYYY-MM-DD, always set (defaults to today in loc)
	PaymentMethod string   // "", "cash", "card", "upi", "other"
	Note          string   // cleaned text, at most 500 runes
	Tags          []string // up to 5 proposed tag names
	Direction     string   // always "out" in V1
	ConfidencePct int      // 0..100
	ProjectID     string   // "" = unresolved or no ~token
	ProjectName   string   // "" = unresolved or no ~token
	Attention     []Field  // fields needing highlight (FR-AI4), ordered: amount, category, date, payment, project
}

// Input carries all caller-supplied context for one Parse call.
type Input struct {
	Text       string
	Categories []Category
	Tags       []string  // existing account tag names, for case-folded matching
	Projects   []Project // the account's OPEN projects only; the caller filters
	Now        time.Time
	Loc        *time.Location
}

// AIParser is the interface every parser backend must satisfy.
type AIParser interface {
	Parse(ctx context.Context, in Input) (Proposal, error)
}

// ── Exported sentinel errors ──────────────────────────────────────────────────

// ErrTextTooLong is returned when the input text exceeds 500 runes.
var ErrTextTooLong = errors.New("parser: input text exceeds 500 runes")

// ErrModeNotImplemented is returned by New for "local" and "cloud" modes.
var ErrModeNotImplemented = errors.New("parser: mode not implemented")

// ErrModeUnknown is returned by New for any unrecognised mode string.
var ErrModeUnknown = errors.New("parser: unknown mode")

// ── Constructor ───────────────────────────────────────────────────────────────

// New returns an AIParser for the given mode string.
//   - "rules"  → the deterministic offline rules parser
//   - "none"   → always returns an empty Proposal (no error)
//   - "local"  → ErrModeNotImplemented
//   - "cloud"  → ErrModeNotImplemented
//   - other    → ErrModeUnknown
func New(mode string) (AIParser, error) {
	switch mode {
	case "rules":
		return &rulesParser{}, nil
	case "none":
		return &noneParser{}, nil
	case "local", "cloud":
		return nil, fmt.Errorf("%w: %s", ErrModeNotImplemented, mode)
	default:
		return nil, fmt.Errorf("%w: %s", ErrModeUnknown, mode)
	}
}

// ── noneParser ────────────────────────────────────────────────────────────────

type noneParser struct{}

func (p *noneParser) Parse(_ context.Context, in Input) (Proposal, error) {
	loc := in.Loc
	if loc == nil {
		loc = time.UTC
	}
	today := in.Now.In(loc).Format("2006-01-02")
	return Proposal{
		OccurredOn: today,
		Direction:  "out",
	}, nil
}

// ── rulesParser ───────────────────────────────────────────────────────────────

type rulesParser struct{}

func (p *rulesParser) Parse(ctx context.Context, in Input) (Proposal, error) {
	if err := ctx.Err(); err != nil {
		return Proposal{}, err
	}

	// Sanitize input: replace invalid UTF-8 sequences with the Unicode replacement character.
	// This keeps all downstream string operations safe without special-casing.
	text := sanitizeUTF8(in.Text)

	// Validate input length.
	if utf8.RuneCountInString(text) > 500 {
		return Proposal{}, ErrTextTooLong
	}

	loc := in.Loc
	if loc == nil {
		loc = time.UTC
	}
	now := in.Now.In(loc)
	todayStr := now.Format("2006-01-02")

	// Empty / whitespace-only → empty proposal with today and [amount, category].
	if strings.TrimSpace(text) == "" {
		return Proposal{
			OccurredOn: todayStr,
			Direction:  "out",
			Attention:  []Field{FieldAmount, FieldCategory},
		}, nil
	}

	return parse(text, in.Categories, in.Tags, in.Projects, now, loc)
}

const (
	maxTagNameLength = 30
	maxTagsPerEntry  = 5
)

// ── Core parse function ───────────────────────────────────────────────────────

// parse is the stateless implementation of the rules pipeline.
func parse(text string, cats []Category, existingTagNames []string, projects []Project, now time.Time, loc *time.Location) (Proposal, error) {
	todayStr := now.Format("2006-01-02")

	// We work on a list of tokens (whitespace-split words), tracking which
	// ones have been consumed. This avoids messy in-place string surgery.
	words := splitWords(text)
	consumed := make([]bool, len(words))
	// noteOnly marks unconsumed +tokens (e.g. +500, invalid, or 6th+ tags) so
	// heuristics do not interpret them as amounts, dates, categories, or payments.
	noteOnly := make([]bool, len(words))

	var (
		catID, catName string
		dateStr        = todayStr
		dateExplicit   bool
		payment        string
		amountMinor    int64
		tags           []string
		projID         string
		projName       string
	)

	var attention []Field

	existingTags := buildTagLookup(existingTagNames)
	seenTags := make(map[string]bool)

	// ── Step (a): explicit tokens (#, ^, @, +) ───────────────────────────────
	tokenCatResolved := false
	tokenCatAttempted := false
	tokenDateResolved := false
	tokenDateAttempted := false
	tokenPayResolved := false
	tokenPayAttempted := false
	tokenProjAttempted := false

	for i, w := range words {
		if len(w) < 2 {
			continue
		}
		switch w[0] {
		case '#':
			if tokenCatAttempted {
				consumed[i] = true // subsequent duplicates are dropped
				continue
			}
			tokenCatAttempted = true
			consumed[i] = true
			val := tokenValue(w[1:])
			if val == "" {
				attention = addField(attention, FieldCategory)
				continue
			}
			id, name, ok := matchCategory(val, cats)
			if ok {
				catID, catName = id, name
				tokenCatResolved = true
			} else {
				attention = addField(attention, FieldCategory)
			}

		case '^':
			if tokenDateAttempted {
				consumed[i] = true
				continue
			}
			tokenDateAttempted = true
			consumed[i] = true
			val := tokenValue(w[1:])
			if val == "" {
				attention = addField(attention, FieldDate)
				continue
			}
			d, ok := resolveDate(val, now, loc)
			if ok {
				dateStr = d
				dateExplicit = true
				tokenDateResolved = true
			} else {
				attention = addField(attention, FieldDate)
			}

		case '@':
			if tokenPayAttempted {
				consumed[i] = true
				continue
			}
			tokenPayAttempted = true
			consumed[i] = true
			val := tokenValue(w[1:])
			pm := resolvePayment(val)
			if pm != "" {
				payment = pm
				tokenPayResolved = true
			} else {
				attention = addField(attention, FieldPayment)
			}

		case '~':
			name, ok := parseProjectToken(w)
			if !ok {
				// Not a project token (~250, ~-x, ~kit.chen): falls through unchanged.
				continue
			}
			if tokenProjAttempted {
				noteOnly[i] = true // a second ~token stays in the note (QP-3)
				continue
			}
			tokenProjAttempted = true
			consumed[i] = true
			if id, pname, found := matchProject(name, projects); found {
				projID, projName = id, pname
			} else {
				attention = addField(attention, FieldProject)
			}

		case '+':
			raw, startsLetter, valid := parseTagToken(w)
			if !startsLetter {
				// Non-letter +tokens (e.g. +250, +500) fall through to existing steps unchanged.
				continue
			}
			if !valid {
				noteOnly[i] = true
				continue
			}
			folded := foldName(raw)
			if seenTags[folded] {
				consumed[i] = true // duplicates collapse
				continue
			}
			if len(tags) >= maxTagsPerEntry {
				noteOnly[i] = true // 6th and later +token stays in the note
				continue
			}
			seenTags[folded] = true
			consumed[i] = true
			if stored, exists := existingTags[folded]; exists {
				tags = append(tags, stored)
			} else {
				tags = append(tags, raw)
			}
		}
	}

	// ── Step (b): payment keywords (only if no @token resolved) ──────────────
	if !tokenPayResolved {
		var found []int
		var methods []string
		for i, w := range words {
			if consumed[i] || noteOnly[i] {
				continue
			}
			pm := resolvePaymentFreeText(normaliseWord(w))
			if pm != "" {
				found = append(found, i)
				methods = append(methods, pm)
			}
		}
		if len(found) == 1 {
			payment = methods[0]
			consumed[found[0]] = true
		} else if len(found) > 1 {
			// Two different methods → leave payment blank, do NOT highlight.
			allSame := true
			for _, m := range methods {
				if m != methods[0] {
					allSame = false
					break
				}
			}
			if allSame {
				payment = methods[0]
				for _, idx := range found {
					consumed[idx] = true
				}
			}
			// Two different methods: leave blank, no highlight per spec (FR-1).
		}
	}

	// ── Step (c): date (only if no ^token resolved) ───────────────────────────
	if !tokenDateResolved {
		blocked := make([]bool, len(words))
		for i := range words {
			blocked[i] = consumed[i] || noteOnly[i]
		}
		d, span, ok := findDate(words, blocked, now, loc)
		if ok {
			dateStr = d
			dateExplicit = true
			for _, idx := range span {
				consumed[idx] = true
			}
		}
	}

	// ── Step (d): amount ──────────────────────────────────────────────────────
	// Collect remaining (non-consumed) words for amount parsing, but track
	// their original indices so we can mark them consumed.
	remaining := make([]wordEntry, 0, len(words))
	for i, w := range words {
		if !consumed[i] && !noteOnly[i] {
			remaining = append(remaining, wordEntry{i, w})
		}
	}

	amountMinor, amountConsumedIdxs, amountAmbiguous := findAmount(remaining)
	for _, idx := range amountConsumedIdxs {
		consumed[idx] = true
	}
	if amountMinor == 0 {
		attention = addField(attention, FieldAmount)
	} else if amountAmbiguous {
		attention = addField(attention, FieldAmount)
	}

	// ── Step (e): category by keyword (only if no #token resolved or failed) ──
	if !tokenCatResolved && !tokenCatAttempted {
		// Rebuild remaining (non-consumed) words for category matching.
		remaining2 := make([]wordEntry, 0, len(words))
		for i, w := range words {
			if !consumed[i] && !noteOnly[i] {
				remaining2 = append(remaining2, wordEntry{i, w})
			}
		}
		id, name, ok := findCategory(remaining2, cats)
		if ok {
			catID, catName = id, name
		} else {
			attention = addField(attention, FieldCategory)
		}
	}

	// ── Step (f): note ────────────────────────────────────────────────────────
	noteParts := make([]string, 0, len(words))
	for i, w := range words {
		if !consumed[i] {
			noteParts = append(noteParts, w)
		}
	}
	note := buildNote(noteParts)

	// ── Step (g): confidence ──────────────────────────────────────────────────
	conf := 0
	if amountMinor > 0 {
		conf += 50
	}
	if catID != "" {
		conf += 30
	}
	if dateExplicit {
		conf += 20
	} else {
		conf += 10
	}
	if conf > 100 {
		conf = 100
	}
	if conf < 0 {
		conf = 0
	}

	sortAttention(attention)

	return Proposal{
		AmountMinor:   amountMinor,
		CategoryID:    catID,
		CategoryName:  catName,
		OccurredOn:    dateStr,
		PaymentMethod: payment,
		Note:          note,
		Tags:          tags,
		Direction:     "out",
		ConfidencePct: conf,
		ProjectID:     projID,
		ProjectName:   projName,
		Attention:     attention,
	}, nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// buildTagLookup maps foldName(tag) to the account's stored tag spelling.
func buildTagLookup(names []string) map[string]string {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string]string, len(names))
	for _, raw := range names {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		k := foldName(clean)
		if _, exists := out[k]; !exists {
			out[k] = clean
		}
	}
	return out
}

// parseTagToken inspects a '+'-prefixed word. startsLetter reports whether
// the rune after '+' is a Unicode letter; valid reports whether it also
// satisfies TG-1 rules (1..30 runes, no ';', ',', or control characters).
func parseTagToken(w string) (raw string, startsLetter bool, valid bool) {
	if len(w) < 2 || w[0] != '+' {
		return "", false, false
	}
	raw = w[1:]
	first, _ := utf8.DecodeRuneInString(raw)
	if !unicode.IsLetter(first) {
		return "", false, false
	}
	if utf8.RuneCountInString(raw) > maxTagNameLength {
		return "", true, false
	}
	for _, r := range raw {
		if r == ';' || r == ',' || unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", true, false
		}
	}
	return raw, true, true
}

// maxProjectTokenLength is the longest ~project token, counted in runes after the '~'.
const maxProjectTokenLength = 60

// parseProjectToken inspects a '~'-prefixed word (QP-1). It returns the text
// after '~' and true when the first rune is a letter and every following rune
// is a letter, digit, combining mark (so Tamil vowel signs work), '-' or '_',
// up to 60 runes. Anything else is not a project token.
func parseProjectToken(w string) (string, bool) {
	if len(w) < 2 || w[0] != '~' {
		return "", false
	}
	raw := w[1:]
	if utf8.RuneCountInString(raw) > maxProjectTokenLength {
		return "", false
	}
	for i, r := range raw {
		switch {
		case i == 0:
			if !unicode.IsLetter(r) {
				return "", false
			}
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '-', r == '_':
		default:
			return "", false
		}
	}
	return raw, true
}

// projectKey normalises a token or a project name the same way: fold capitals,
// turn every rune that is not a letter, digit or combining mark into a space,
// collapse runs of spaces and trim.
func projectKey(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return r
		}
		return ' '
	}, foldName(s))
	return strings.Join(strings.Fields(s), " ")
}

// matchProject resolves a ~token against the open projects (QP-2): an exact
// full-name match first, otherwise exactly one project whose name starts with
// the token at a word boundary. Zero or several matches at a tier mean unresolved.
func matchProject(token string, projects []Project) (string, string, bool) {
	key := projectKey(token)
	if key == "" {
		return "", "", false
	}
	var exact, prefix []Project
	for _, p := range projects {
		name := projectKey(p.Name)
		switch {
		case name == key:
			exact = append(exact, p)
		case strings.HasPrefix(name, key+" "):
			prefix = append(prefix, p)
		}
	}
	if len(exact) > 0 {
		if len(exact) == 1 {
			return exact[0].ID, exact[0].Name, true
		}
		return "", "", false
	}
	if len(prefix) == 1 {
		return prefix[0].ID, prefix[0].Name, true
	}
	return "", "", false
}

// foldName returns a key equal for names differing only in capitals, matching
// ledger.foldName via Unicode simple case folding.
func foldName(name string) string {
	var b strings.Builder
	for _, r := range name {
		low := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < low {
				low = f
			}
		}
		b.WriteRune(low)
	}
	return b.String()
}

// splitWords splits text on whitespace and strips trailing sentence-end
// punctuation that would not be part of a token value. We preserve internal
// punctuation (commas inside numbers, slashes in dates) so the later steps can
// handle them. The raw words are used so that word boundary matching is correct.
func splitWords(text string) []string {
	fields := strings.Fields(text)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// tokenValue strips trailing punctuation from a token value and returns
// the cleaned lowercase value. E.g. "food," → "food".
func tokenValue(s string) string {
	s = strings.TrimRightFunc(s, func(r rune) bool {
		return r == ',' || r == '.' || r == ';' || r == ':' || r == '!'
	})
	return strings.ToLower(strings.TrimSpace(s))
}

// normaliseWord lowercases and trims surrounding punctuation from a word
// (not commas inside digits — we handle those in amount parsing).
func normaliseWord(s string) string {
	s = strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.ToLower(s)
}

// resolvePayment maps a payment keyword (already lowercased) to a canonical
// value. Used for the @token path, where "other" is a valid explicit token.
// Returns "" if not recognised.
func resolvePayment(s string) string {
	switch s {
	case "cash":
		return "cash"
	case "card":
		return "card"
	case "upi":
		return "upi"
	case "gpay", "phonepe":
		return "upi"
	case "other":
		return "other"
	default:
		return ""
	}
}

// resolvePaymentFreeText maps a free-text payment keyword to a canonical value.
// Unlike resolvePayment, "other" is NOT recognised here: the word "other" in
// free text is reserved for category matching (the "Other" category). Only
// cash, card, upi, gpay and phonepe are accepted as free-text keywords.
// Returns "" if not recognised.
func resolvePaymentFreeText(s string) string {
	switch s {
	case "cash":
		return "cash"
	case "card":
		return "card"
	case "upi":
		return "upi"
	case "gpay", "phonepe":
		return "upi"
	default:
		return ""
	}
}

// normaliseCatName lowercases a category name and replaces every run of
// non-letter, non-digit characters with a single space, then trims.
func normaliseCatName(s string) string {
	var b strings.Builder
	inPunct := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if inPunct && b.Len() > 0 {
				b.WriteByte(' ')
			}
			inPunct = false
			b.WriteRune(r)
		} else {
			inPunct = true
		}
	}
	return strings.TrimSpace(b.String())
}

// catWords returns the space-separated words of a normalised category name.
func catWords(normalised string) []string {
	return strings.Fields(normalised)
}

// matchCategory tries to match a token value against the supplied categories
// in three tiers (exact, prefix of full name, prefix of any word).
// Returns (id, name, true) on a unique match, ("", "", false) otherwise.
func matchCategory(val string, cats []Category) (string, string, bool) {
	val = normaliseCatName(val)
	if val == "" {
		return "", "", false
	}

	type hit struct{ id, name string }

	// Tier 1: exact normalised name.
	var t1 []hit
	for _, c := range cats {
		if normaliseCatName(c.Name) == val {
			t1 = append(t1, hit{c.ID, c.Name})
		}
	}
	if len(t1) == 1 {
		return t1[0].id, t1[0].name, true
	}
	if len(t1) > 1 {
		return "", "", false // ambiguous exact match (shouldn't happen with unique names)
	}

	// Tier 2: normalised name starts with the token.
	var t2 []hit
	for _, c := range cats {
		norm := normaliseCatName(c.Name)
		if strings.HasPrefix(norm, val) {
			t2 = append(t2, hit{c.ID, c.Name})
		}
	}
	if len(t2) == 1 {
		return t2[0].id, t2[0].name, true
	}
	if len(t2) > 1 {
		return "", "", false
	}

	// Tier 3: any word of the normalised name starts with the token.
	var t3 []hit
	seen := map[string]bool{}
	for _, c := range cats {
		norm := normaliseCatName(c.Name)
		for _, w := range catWords(norm) {
			if strings.HasPrefix(w, val) {
				if !seen[c.ID] {
					seen[c.ID] = true
					t3 = append(t3, hit{c.ID, c.Name})
				}
				break
			}
		}
	}
	if len(t3) == 1 {
		return t3[0].id, t3[0].name, true
	}
	return "", "", false
}

// addField appends a field to the attention slice only if not already present.
func addField(attention []Field, f Field) []Field {
	for _, existing := range attention {
		if existing == f {
			return attention
		}
	}
	return append(attention, f)
}

// sortAttention puts attention fields in canonical order: amount, category, date, payment, project.
func sortAttention(a []Field) {
	sort.Slice(a, func(i, j int) bool {
		return fieldOrder[a[i]] < fieldOrder[a[j]]
	})
}

// ── Date parsing ──────────────────────────────────────────────────────────────

var weekdays = map[string]time.Weekday{
	"monday":    time.Monday,
	"mon":       time.Monday,
	"tuesday":   time.Tuesday,
	"tue":       time.Tuesday,
	"tues":      time.Tuesday,
	"wednesday": time.Wednesday,
	"wed":       time.Wednesday,
	"thursday":  time.Thursday,
	"thu":       time.Thursday,
	"thur":      time.Thursday,
	"thurs":     time.Thursday,
	"friday":    time.Friday,
	"fri":       time.Friday,
	"saturday":  time.Saturday,
	"sat":       time.Saturday,
	"sunday":    time.Sunday,
	"sun":       time.Sunday,
}

var monthNames = map[string]time.Month{
	"january":   time.January,
	"jan":       time.January,
	"february":  time.February,
	"feb":       time.February,
	"march":     time.March,
	"mar":       time.March,
	"april":     time.April,
	"apr":       time.April,
	"may":       time.May,
	"june":      time.June,
	"jun":       time.June,
	"july":      time.July,
	"jul":       time.July,
	"august":    time.August,
	"aug":       time.August,
	"september": time.September,
	"sep":       time.September,
	"sept":      time.September,
	"october":   time.October,
	"oct":       time.October,
	"november":  time.November,
	"nov":       time.November,
	"december":  time.December,
	"dec":       time.December,
}

// resolveDate handles the ^date token value. Same logic as the free-text
// resolver but only on a single token string (no span).
func resolveDate(val string, now time.Time, loc *time.Location) (string, bool) {
	val = strings.TrimSpace(strings.ToLower(val))
	today := now.In(loc)
	todayStr := today.Format("2006-01-02")

	// ISO YYYY-MM-DD
	if d, ok := parseISO(val); ok {
		return d.Format("2006-01-02"), true
	}

	// today / yesterday / tomorrow
	switch val {
	case "today":
		return todayStr, true
	case "yesterday":
		return today.AddDate(0, 0, -1).Format("2006-01-02"), true
	case "tomorrow":
		return today.AddDate(0, 0, 1).Format("2006-01-02"), true
	}

	// day before yesterday
	if val == "daybeforeyesterday" || val == "day before yesterday" {
		return today.AddDate(0, 0, -2).Format("2006-01-02"), true
	}

	// weekday names (this/on weekday = most recent on or before today)
	wdStr := strings.TrimPrefix(strings.TrimPrefix(val, "this "), "on ")
	if wd, ok := weekdays[wdStr]; ok {
		return resolveWeekday(wd, today, false), true
	}

	// "last <weekday>"
	if strings.HasPrefix(val, "last ") {
		rest := val[5:]
		if wd, ok := weekdays[rest]; ok {
			return resolveWeekday(wd, today, true), true
		}
	}

	// D/M or D/M/YYYY (also with - or . separators)
	if d, ok := parseDMY(val, today, loc); ok {
		return d.Format("2006-01-02"), true
	}

	// Month-name forms: "12 dec", "dec 12", "12 dec 2026", etc.
	if d, ok := parseMonthName(val, today, loc); ok {
		return d.Format("2006-01-02"), true
	}

	return "", false
}

// findDate scans the word list for the first date phrase and returns the date
// string, the slice of consumed word indices, and whether anything was found.
func findDate(words []string, consumed []bool, now time.Time, loc *time.Location) (string, []int, bool) {
	today := now.In(loc)
	n := len(words)

	for i := 0; i < n; i++ {
		if consumed[i] {
			continue
		}
		w := strings.ToLower(words[i])

		// ISO YYYY-MM-DD (single word)
		if d, ok := parseISO(stripPunct(w)); ok {
			return d.Format("2006-01-02"), []int{i}, true
		}

		// today / yesterday / tomorrow (single word)
		switch stripPunct(w) {
		case "today":
			return today.Format("2006-01-02"), []int{i}, true
		case "yesterday":
			return today.AddDate(0, 0, -1).Format("2006-01-02"), []int{i}, true
		case "tomorrow":
			return today.AddDate(0, 0, 1).Format("2006-01-02"), []int{i}, true
		}

		// "day before yesterday" (3 words)
		if stripPunct(w) == "day" && i+2 < n && !consumed[i+1] && !consumed[i+2] {
			if strings.ToLower(stripPunct(words[i+1])) == "before" &&
				strings.ToLower(stripPunct(words[i+2])) == "yesterday" {
				return today.AddDate(0, 0, -2).Format("2006-01-02"), []int{i, i + 1, i + 2}, true
			}
		}

		// "N days ago" or "N day ago" (3 words)
		if isPositiveInt(stripPunct(w)) && i+2 < n && !consumed[i+1] && !consumed[i+2] {
			mid := strings.ToLower(stripPunct(words[i+1]))
			end := strings.ToLower(stripPunct(words[i+2]))
			if (mid == "days" || mid == "day") && end == "ago" {
				n2 := parseSmallInt(stripPunct(w))
				if n2 >= 1 && n2 <= 365 {
					return today.AddDate(0, 0, -n2).Format("2006-01-02"), []int{i, i + 1, i + 2}, true
				}
			}
		}

		// "last <weekday>" (2 words)
		if w == "last" && i+1 < n && !consumed[i+1] {
			wdStr := strings.ToLower(stripPunct(words[i+1]))
			if wd, ok := weekdays[wdStr]; ok {
				return resolveWeekday(wd, today, true), []int{i, i + 1}, true
			}
		}

		// "this <weekday>" or "on <weekday>" (2 words)
		if (w == "this" || w == "on") && i+1 < n && !consumed[i+1] {
			wdStr := strings.ToLower(stripPunct(words[i+1]))
			if wd, ok := weekdays[wdStr]; ok {
				return resolveWeekday(wd, today, false), []int{i, i + 1}, true
			}
		}

		// bare <weekday> (single word)
		if wd, ok := weekdays[stripPunct(w)]; ok {
			return resolveWeekday(wd, today, false), []int{i}, true
		}

		// D/M or D-M or D.M etc (single word, numeric separators)
		if d, ok := parseDMY(stripPunct(w), today, loc); ok {
			return d.Format("2006-01-02"), []int{i}, true
		}

		// Month-name date forms — look for multi-word phrases starting here.
		// Forms: "12 dec", "dec 12", "12 dec 2026", "december 12 2026"
		// Also handle ordinals: "12th dec", "1st jan"
		if d, span, ok := findMonthNameDate(words, consumed, i, today, loc); ok {
			return d.Format("2006-01-02"), span, true
		}
	}
	return "", nil, false
}

// resolveWeekday returns the date of the most recent occurrence of wd.
// If strict=true ("last <weekday>"), go strictly BEFORE today (if today is that weekday, 7 days ago).
// If strict=false ("this/on/<weekday>"), on or before today (today if it is that weekday).
func resolveWeekday(wd time.Weekday, today time.Time, strict bool) string {
	diff := int(today.Weekday()) - int(wd)
	if strict {
		if diff <= 0 {
			diff += 7
		}
	} else {
		if diff < 0 {
			diff += 7
		}
	}
	return today.AddDate(0, 0, -diff).Format("2006-01-02")
}

// parseISO tries to parse YYYY-MM-DD.
func parseISO(s string) (time.Time, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if s[i] < '0' || s[i] > '9' {
			return time.Time{}, false
		}
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	// Reject invalid calendar dates that time.Parse normalises silently.
	if t.Format("2006-01-02") != s {
		return time.Time{}, false
	}
	return t, true
}

// parseDMY parses Indian day-first numeric forms: D/M, D/M/YYYY, D/M/YY
// and the same with - or . separators. Returns time.Time and ok.
func parseDMY(s string, today time.Time, loc *time.Location) (time.Time, bool) {
	// Replace - and . separators with /
	s = strings.ReplaceAll(s, "-", "/")
	s = strings.ReplaceAll(s, ".", "/")

	parts := strings.Split(s, "/")
	if len(parts) < 2 || len(parts) > 3 {
		return time.Time{}, false
	}
	d := parseSmallInt(parts[0])
	m := parseSmallInt(parts[1])
	if d <= 0 || m <= 0 || m > 12 {
		return time.Time{}, false
	}

	var year int
	if len(parts) == 3 {
		year = parseSmallInt(parts[2])
		if year <= 0 {
			return time.Time{}, false
		}
		if year < 100 {
			year += 2000
		}
	} else {
		year = today.Year()
		candidate := time.Date(year, time.Month(m), d, 0, 0, 0, 0, loc)
		if !validDate(year, time.Month(m), d) {
			return time.Time{}, false
		}
		if candidate.After(today) {
			year--
		}
	}

	if !validDate(year, time.Month(m), d) {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(m), d, 0, 0, 0, 0, loc), true
}

// parseMonthName parses forms like "12 dec", "dec 12", "12 dec 2026".
// Used in resolveDate (single string, space-split internally).
func parseMonthName(s string, today time.Time, loc *time.Location) (time.Time, bool) {
	parts := strings.Fields(s)
	if len(parts) < 2 {
		return time.Time{}, false
	}
	d, mon, year, ok := extractDayMonth(parts, today, loc)
	if !ok {
		return time.Time{}, false
	}
	_ = year
	return time.Date(year, mon, d, 0, 0, 0, 0, loc), true
}

// findMonthNameDate looks for multi-word month-name date phrases starting at
// index i in the words list. Returns date, consumed indices, ok.
func findMonthNameDate(words []string, consumed []bool, i int, today time.Time, loc *time.Location) (time.Time, []int, bool) {
	n := len(words)
	w := strings.ToLower(stripPunct(words[i]))

	// Try up to 4 words starting at i.
	maxLen := 4
	if i+maxLen > n {
		maxLen = n - i
	}

	for length := maxLen; length >= 2; length-- {
		// Check all words in range are not consumed.
		anyConsumed := false
		for j := i; j < i+length; j++ {
			if j != i && consumed[j] {
				anyConsumed = true
				break
			}
		}
		if anyConsumed {
			continue
		}

		// Build a combined phrase.
		phrase := make([]string, length)
		for j := 0; j < length; j++ {
			phrase[j] = strings.ToLower(stripPunct(words[i+j]))
		}

		d, mon, year, ok := extractDayMonth(phrase, today, loc)
		if !ok {
			continue
		}
		_ = w // suppress unused warning
		indices := make([]int, length)
		for j := 0; j < length; j++ {
			indices[j] = i + j
		}
		return time.Date(year, mon, d, 0, 0, 0, 0, loc), indices, true
	}
	return time.Time{}, nil, false
}

// extractDayMonth extracts day, month, and year from a slice of 2-4 word parts
// that form a month-name date expression.
func extractDayMonth(parts []string, today time.Time, loc *time.Location) (day int, mon time.Month, year int, ok bool) {
	switch len(parts) {
	case 2:
		// "12 dec" or "dec 12"
		d, m, y, found := tryDayMonth2(parts[0], parts[1], today, loc)
		if !found {
			d, m, y, found = tryDayMonth2(parts[1], parts[0], today, loc)
		}
		if !found {
			return 0, 0, 0, false
		}
		return d, m, y, true

	case 3:
		// "12 dec 2026" or "dec 12 2026" or "12th dec 2026"
		// Last part is year?
		if yr := parseSmallInt(parts[2]); yr >= 1900 && yr <= 2999 {
			d, m, _, found := tryDayMonth2(parts[0], parts[1], today, loc)
			if !found {
				d, m, _, found = tryDayMonth2(parts[1], parts[0], today, loc)
			}
			if found {
				if !validDate(yr, m, d) {
					return 0, 0, 0, false
				}
				return d, m, yr, true
			}
		}
		return 0, 0, 0, false

	case 4:
		// "december 12 2026" already handled as 3+1; also "12 dec 2026 extra" shouldn't match
		// But "december 12, 2026" might — parts would be ["december","12,","2026"] after stripPunct
		// Since we stripPunct before this, comma is stripped. Actually 4-word case is rare.
		if yr := parseSmallInt(parts[3]); yr >= 1900 && yr <= 2999 {
			d, m, _, found := tryDayMonth2(parts[0], parts[1], today, loc)
			if !found {
				d, m, _, found = tryDayMonth2(parts[1], parts[0], today, loc)
			}
			if found {
				if !validDate(yr, m, d) {
					return 0, 0, 0, false
				}
				return d, m, yr, true
			}
		}
		return 0, 0, 0, false
	}
	return 0, 0, 0, false
}

// tryDayMonth2 tries to parse (dayStr, monthStr) or (monthStr, dayStr).
// Returns day, month, year (computed), ok.
func tryDayMonth2(dayStr, monthStr string, today time.Time, loc *time.Location) (day int, mon time.Month, year int, ok bool) {
	// Strip ordinal suffixes: 1st, 2nd, 3rd, 4th..31st
	dayStr = stripOrdinal(dayStr)
	d := parseSmallInt(dayStr)
	if d <= 0 || d > 31 {
		return 0, 0, 0, false
	}
	m, found := monthNames[monthStr]
	if !found {
		return 0, 0, 0, false
	}
	yr := today.Year()
	candidate := time.Date(yr, m, d, 0, 0, 0, 0, loc)
	if !validDate(yr, m, d) {
		return 0, 0, 0, false
	}
	if candidate.After(today) {
		yr--
	}
	if !validDate(yr, m, d) {
		return 0, 0, 0, false
	}
	return d, m, yr, true
}

// stripOrdinal removes ordinal suffixes (st, nd, rd, th) from a day string.
func stripOrdinal(s string) string {
	lower := strings.ToLower(s)
	for _, sfx := range []string{"st", "nd", "rd", "th"} {
		if strings.HasSuffix(lower, sfx) {
			candidate := s[:len(s)-2]
			if n := parseSmallInt(candidate); n > 0 {
				return candidate
			}
		}
	}
	return s
}

// validDate checks whether the given year, month, day form a real calendar date.
func validDate(year int, month time.Month, day int) bool {
	if day < 1 || month < 1 || month > 12 {
		return false
	}
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return t.Year() == year && t.Month() == month && t.Day() == day
}

// ── Amount parsing ────────────────────────────────────────────────────────────

type wordEntry struct {
	idx  int
	word string
}

// findAmount scans remaining words for the first parseable amount.
// Returns (amountMinor, consumedIndices, ambiguous).
func findAmount(remaining []wordEntry) (int64, []int, bool) {
	type candidate struct {
		minor     int64
		wordIdx   int // index into remaining
		prefixIdx int // -1 if no prefix word
	}

	var candidates []candidate

	for i := 0; i < len(remaining); i++ {
		raw := remaining[i].word

		// Check for a prefix currency word preceding this token.
		prefixIdx := -1
		if i > 0 {
			prev := strings.ToLower(stripPunct(remaining[i-1].word))
			if prev == "rs" || prev == "rs." || prev == "inr" {
				// Prefix is at i-1 — only use it if it hasn't been assigned to a candidate already.
				alreadyUsed := false
				for _, c := range candidates {
					if c.prefixIdx == i-1 || c.wordIdx == i-1 {
						alreadyUsed = true
						break
					}
				}
				if !alreadyUsed {
					prefixIdx = i - 1
				}
			}
		}

		// Also handle "rs.250" as a single fused token.
		amtStr := raw
		fusePrefix := false
		lw := strings.ToLower(raw)
		for _, pfx := range []string{"rs.", "rs", "inr"} {
			if strings.HasPrefix(lw, pfx) && len(raw) > len(pfx) {
				rest := raw[len(pfx):]
				if len(rest) > 0 {
					r, _ := utf8.DecodeRuneInString(rest)
					if (r >= '0' && r <= '9') || r == '₹' {
						amtStr = rest
						fusePrefix = true
						break
					}
				}
			}
		}

		// Strip trailing "/-"
		if strings.HasSuffix(amtStr, "/-") {
			amtStr = amtStr[:len(amtStr)-2]
		}

		// Strip surrounding punctuation (not commas inside digits).
		amtStr = stripAmountPunct(amtStr)

		minor, err := money.Parse(amtStr)
		if err != nil {
			// Not a valid amount — skip.
			_ = fusePrefix
			_ = prefixIdx
			continue
		}

		c := candidate{minor: minor, wordIdx: i, prefixIdx: -1}
		if fusePrefix {
			// Fused prefix is consumed as part of the same word.
		} else if prefixIdx >= 0 {
			c.prefixIdx = prefixIdx
		}
		candidates = append(candidates, c)
	}

	if len(candidates) == 0 {
		return 0, nil, false
	}

	first := candidates[0]
	consumed := []int{remaining[first.wordIdx].idx}
	if first.prefixIdx >= 0 {
		consumed = append(consumed, remaining[first.prefixIdx].idx)
	}

	// Check for a second, different amount.
	ambiguous := false
	for _, c := range candidates[1:] {
		if c.minor != first.minor {
			ambiguous = true
			break
		}
	}

	return first.minor, consumed, ambiguous
}

// stripAmountPunct removes surrounding non-digit/non-amount punctuation.
// Preserves commas (thousands separator) and the ₹ prefix, and "k"/"K" suffix.
// Removes leading/trailing parentheses, quotes, periods at end, etc.
func stripAmountPunct(s string) string {
	// Remove leading non-digit, non-₹ runes.
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return !unicode.IsDigit(r) && r != '₹'
	})
	// Remove trailing non-digit, non-k runes.
	s = strings.TrimRightFunc(s, func(r rune) bool {
		return !unicode.IsDigit(r) && r != 'k' && r != 'K'
	})
	return s
}

// stripPunct strips leading and trailing punctuation from a word for comparison.
func stripPunct(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '₹' && r != '/' && r != '-' && r != '.'
	})
}

// isPositiveInt returns true if s is a string of digits representing a positive integer.
func isPositiveInt(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	n := parseSmallInt(s)
	return n > 0
}

// parseSmallInt parses a decimal integer string; returns 0 on failure.
func parseSmallInt(s string) int {
	if s == "" {
		return 0
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// ── Category keyword matching ─────────────────────────────────────────────────

// stopWords are ignored during free-text category keyword matching.
var stopWords = map[string]bool{
	"and": true, "the": true, "of": true, "for": true,
	"to": true, "on": true, "in": true, "at": true,
}

// findCategory scans remaining (non-consumed) words and tries to match them
// against category names. Returns (id, name, true) only on a unique match.
func findCategory(remaining []wordEntry, cats []Category) (string, string, bool) {
	// For each category, record which of its normalised words are ≥3 chars and not stop words.
	type catEntry struct {
		id, name string
		words    []string
	}
	entries := make([]catEntry, len(cats))
	for i, c := range cats {
		norm := normaliseCatName(c.Name)
		var ws []string
		for _, w := range strings.Fields(norm) {
			if len([]rune(w)) >= 3 && !stopWords[w] {
				ws = append(ws, w)
			}
		}
		entries[i] = catEntry{c.ID, c.Name, ws}
	}

	// For each remaining word (≥3 chars, not a stop word), check if it exactly
	// matches a word in exactly one category's normalised word list.
	matchCount := map[string]int{} // categoryID → count of matching words
	for _, we := range remaining {
		w := normaliseCatName(we.word)
		if len([]rune(w)) < 3 || stopWords[w] {
			continue
		}
		for _, e := range entries {
			for _, ew := range e.words {
				if w == ew {
					matchCount[e.id]++
					break
				}
			}
		}
	}

	if len(matchCount) == 0 {
		return "", "", false
	}

	// Collect all matched categories.
	type scored struct {
		id, name string
		score    int
	}
	var matches []scored
	for _, e := range entries {
		if cnt, ok := matchCount[e.id]; ok {
			matches = append(matches, scored{e.id, e.name, cnt})
		}
	}

	if len(matches) == 1 {
		return matches[0].id, matches[0].name, true
	}

	// Multiple categories matched → ambiguous, return false.
	return "", "", false
}

// ── Note building ─────────────────────────────────────────────────────────────

// verbsToRemove are whole-word verbs stripped from the note.
var verbsToRemove = map[string]bool{
	"spent": true, "paid": true, "pay": true,
	"bought": true, "buy": true, "got": true,
}

// connectives stripped repeatedly from the ends of the note.
var connectives = []string{"on", "for", "at", "via", "using", "with", "by", "in", "to", "of", "from"}

// buildNote assembles the note from remaining words, strips verbs, collapses
// whitespace, trims connectives from both ends, and truncates to 500 runes.
func buildNote(parts []string) string {
	// Join parts.
	s := strings.Join(parts, " ")

	// Remove verbs (whole words, case-insensitive).
	out := make([]string, 0, len(parts))
	for _, w := range strings.Fields(s) {
		if !verbsToRemove[strings.ToLower(normaliseWord(w))] {
			out = append(out, w)
		}
	}
	s = strings.Join(out, " ")

	// Collapse whitespace and trim.
	s = strings.TrimSpace(s)

	// Strip surrounding punctuation (commas, full stops, etc.)
	s = strings.TrimFunc(s, func(r rune) bool {
		return r == ',' || r == '.' || r == ';' || r == ':' || r == '!' || r == '?'
	})
	s = strings.TrimSpace(s)

	// Strip leading/trailing connective words repeatedly.
	for {
		changed := false
		lower := strings.ToLower(s)
		for _, c := range connectives {
			// Leading
			if lower == c {
				s = ""
				lower = ""
				changed = true
				break
			}
			prefix := c + " "
			if strings.HasPrefix(lower, prefix) {
				s = s[len(prefix):]
				lower = lower[len(prefix):]
				s = strings.TrimSpace(s)
				lower = strings.TrimSpace(lower)
				changed = true
			}
			// Trailing
			suffix := " " + c
			if strings.HasSuffix(lower, suffix) {
				s = s[:len(s)-len(suffix)]
				lower = lower[:len(lower)-len(suffix)]
				s = strings.TrimSpace(s)
				lower = strings.TrimSpace(lower)
				changed = true
			}
		}
		if !changed || s == "" {
			break
		}
	}

	// Truncate to 500 runes on a rune boundary.
	s = truncateRunes(s, 500)
	return s
}

// truncateRunes truncates s to at most maxRunes runes.
func truncateRunes(s string, maxRunes int) string {
	count := 0
	for i, _ := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

// sanitizeUTF8 replaces any invalid UTF-8 byte sequences with the Unicode
// replacement character (U+FFFD). This ensures all downstream string operations
// are safe and that the note output is always valid UTF-8.
func sanitizeUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r) // writes RuneError for invalid sequences
		i += size
	}
	return b.String()
}
