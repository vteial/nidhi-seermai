package i18n_test

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The Tamil approval register (docs/product/TAMIL-APPROVAL.md) is the only
// source of Tamil text. These tests keep en.json and ta.json in step with it.
// A new UI string needs a register row first; until the row is approved the
// Tamil UI shows English for it (the key stays out of ta.json).

const registerPath = "../../docs/product/TAMIL-APPROVAL.md"

type registerRow struct {
	Key, English, Tamil, Note, Status string
}

type glossaryRow struct {
	ID, Status string
}

var (
	placeholderRe = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)
	glossaryIDRe  = regexp.MustCompile(`^G\d+$`)
)

// splitRow splits a markdown table row on unescaped pipes and trims the
// padding of each cell. "\|" becomes a literal pipe.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if c == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	// A row "| a | b |" yields empty first and last cells.
	if len(cells) >= 2 && cells[0] == "" && cells[len(cells)-1] == "" {
		cells = cells[1 : len(cells)-1]
	}
	return cells
}

func loadRegister(t *testing.T) (map[string]registerRow, []glossaryRow) {
	t.Helper()
	raw, err := os.ReadFile(registerPath)
	if err != nil {
		t.Fatalf("read register: %v", err)
	}
	rows := map[string]registerRow{}
	var glossary []glossaryRow
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitRow(line)
		if len(cells) == 5 && strings.HasPrefix(cells[0], "`") && strings.HasSuffix(cells[0], "`") {
			key := strings.Trim(cells[0], "`")
			if _, dup := rows[key]; dup {
				t.Errorf("register has duplicate row for key %q", key)
			}
			rows[key] = registerRow{key, cells[1], cells[2], cells[3], cells[4]}
			continue
		}
		if len(cells) >= 2 && glossaryIDRe.MatchString(cells[0]) {
			glossary = append(glossary, glossaryRow{cells[0], cells[len(cells)-1]})
		}
	}
	if len(rows) == 0 {
		t.Fatal("no key rows found in register")
	}
	return rows, glossary
}

func loadCatalog(t *testing.T, lang string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("messages/" + lang + ".json")
	if err != nil {
		t.Fatalf("read %s.json: %v", lang, err)
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse %s.json: %v", lang, err)
	}
	return m
}

func isApproved(status string) bool {
	return strings.HasPrefix(strings.ToLower(status), "approved")
}

func placeholders(s string) []string {
	found := placeholderRe.FindAllString(s, -1)
	set := map[string]bool{}
	for _, f := range found {
		set[f] = true
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func TestRegisterEnglishMatchesEnJSON(t *testing.T) {
	rows, _ := loadRegister(t)
	en := loadCatalog(t, "en")
	for key, text := range en {
		row, ok := rows[key]
		if !ok {
			t.Errorf("key %q is in en.json but has no row in the Tamil register: add a row first", key)
			continue
		}
		if row.English != text {
			t.Errorf("key %q: register English %q differs from en.json %q", key, row.English, text)
		}
	}
}

func TestTaMatchesApprovedRegister(t *testing.T) {
	rows, _ := loadRegister(t)
	en := loadCatalog(t, "en")
	ta := loadCatalog(t, "ta")

	for key := range ta {
		if _, ok := en[key]; !ok {
			t.Errorf("key %q is in ta.json but not in en.json", key)
		}
	}
	for key, row := range rows {
		got, inTa := ta[key]
		switch {
		case isApproved(row.Status):
			if !inTa {
				t.Errorf("key %q is approved in the register but missing from ta.json", key)
			} else if got != row.Tamil {
				t.Errorf("key %q: ta.json %q differs from register Tamil %q", key, got, row.Tamil)
			}
		case inTa:
			t.Errorf("key %q has status %q in the register but is in ta.json: only approved rows may be", key, row.Status)
		}
	}
	for key := range ta {
		if _, ok := rows[key]; !ok {
			t.Errorf("key %q is in ta.json but has no register row", key)
		}
	}
}

func TestTaPlaceholdersMatchEnglish(t *testing.T) {
	en := loadCatalog(t, "en")
	ta := loadCatalog(t, "ta")
	for key, tamil := range ta {
		english, ok := en[key]
		if !ok {
			continue
		}
		want, got := placeholders(english), placeholders(tamil)
		if strings.Join(want, ",") != strings.Join(got, ",") {
			t.Errorf("key %q: Tamil placeholders %v differ from English %v", key, got, want)
		}
	}
}

func TestTaNotEmptyAndNotLatinCopy(t *testing.T) {
	rows, _ := loadRegister(t)
	en := loadCatalog(t, "en")
	ta := loadCatalog(t, "ta")
	for key, tamil := range ta {
		if strings.TrimSpace(tamil) == "" {
			t.Errorf("key %q: Tamil string is empty", key)
			continue
		}
		english := en[key]
		if english == "" || !strings.Contains(tamil, english) {
			continue
		}
		if row, ok := rows[key]; !ok || row.English != row.Tamil {
			t.Errorf("key %q: Tamil %q contains the English text %q but the register does not mark it as identical", key, tamil, english)
		}
	}
}

func TestGlossaryAllApproved(t *testing.T) {
	_, glossary := loadRegister(t)
	if len(glossary) == 0 {
		t.Fatal("no glossary rows found in register")
	}
	for _, g := range glossary {
		if !isApproved(strings.ReplaceAll(g.Status, "*", "")) {
			t.Errorf("glossary term %s has status %q: every term must be approved", g.ID, g.Status)
		}
	}
}
