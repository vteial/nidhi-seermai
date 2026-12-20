package web

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	startHerePath  = "../../packaging/START-HERE.txt"
	installMDPath  = "../../docs/process/install.md"
	envExamplePath = "../../nidhi-seermai.env.example"
	launchdMDPath  = "../../docs/process/launchd.md"
	deployMDPath   = "../../docs/process/deploy.md"
	licensePath    = "../../LICENSE"
	noticePath     = "../../NOTICE"
)

var (
	placeholderRe  = regexp.MustCompile(`@[^@\s]+@`)
	upperKeyRe     = regexp.MustCompile(`\b[A-Z][A-Z0-9]*_[A-Z0-9_]+\b`)
	localhostURLRe = regexp.MustCompile(`http://127\.0\.0\.1:(\d+)`)
	docsPathRe     = regexp.MustCompile(`docs/[A-Za-z0-9_./-]+\.md`)
)

func readGuideFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func TestGuideStartHereFormat(t *testing.T) {
	raw := readGuideFile(t, startHerePath)

	line, col := 1, 1
	for _, b := range raw {
		if b > 0x7F {
			t.Errorf("%s:%d:%d: non-ASCII byte 0x%02X", startHerePath, line, col, b)
		}
		if b == '\r' {
			t.Errorf("%s:%d:%d: CR byte found; must use LF line endings only", startHerePath, line, col)
		}
		if b == '\t' {
			t.Errorf("%s:%d:%d: tab character found; use spaces only", startHerePath, line, col)
		}
		if b == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}

	text := string(raw)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) > 130 {
		t.Errorf("%s has %d lines, want at most 130", startHerePath, len(lines))
	}
	for i, l := range lines {
		if len(l) > 78 {
			t.Errorf("%s:%d: line length %d exceeds 78 columns: %q", startHerePath, i+1, len(l), l)
		}
	}
}

func TestGuideStartHereContent(t *testing.T) {
	text := string(readGuideFile(t, startHerePath))

	tokens := placeholderRe.FindAllString(text, -1)
	if len(tokens) == 0 {
		t.Errorf("%s must contain at least one @VERSION@ placeholder", startHerePath)
	}
	for _, tok := range tokens {
		if tok != "@VERSION@" {
			t.Errorf("%s contains unexpected placeholder %q; only @VERSION@ is allowed", startHerePath, tok)
		}
	}

	required := []string{
		"nidhi-seermai.env",
		"nidhi-seermai.env.example",
		"SHA256SUMS",
		"xattr -dr com.apple.quarantine",
		"Open Anyway",
		"More info",
		"Run anyway",
		"Get-FileHash",
		"shasum -a 256",
		"pb_data-backup",
		"DOWNGRADE",
		"127.0.0.1",
		"Change password",
		"Settings",
		"AGPL",
		"shell:startup",
		"docs/process/launchd.md",
		"docs/process/deploy.md",
		"https://github.com/vteial/nidhi-seermai/releases",
	}
	for _, want := range required {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing required string %q", startHerePath, want)
		}
	}

	allowedKeys := map[string]bool{
		"PORT":               true,
		"BIND":               true,
		"PB_DATA_DIR":        true,
		"AUTH_MODE":          true,
		"APP_TZ":             true,
		"AI_MODE":            true,
		"ADMIN_EMAIL":        true,
		"ADMIN_PASSWORD":     true,
		"USER_EMAIL":         true,
		"USER_PASSWORD":      true,
		"TEST_USER_EMAIL":    true,
		"TEST_USER_PASSWORD": true,
		"DATA_COPY":          true,
		"SHA256SUMS":         true,
		"START-HERE":         true,
	}
	cleaned := strings.ReplaceAll(text, "@VERSION@", "vX.Y.Z")
	for _, key := range upperKeyRe.FindAllString(cleaned, -1) {
		if !allowedKeys[key] {
			t.Errorf("%s mentions unknown upper-case key %q", startHerePath, key)
		}
	}
}

func TestGuidePortMatchesEnvExample(t *testing.T) {
	envText := string(readGuideFile(t, envExamplePath))
	envPort := ""
	for _, line := range strings.Split(envText, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PORT=") {
			envPort = strings.TrimSpace(strings.TrimPrefix(line, "PORT="))
			break
		}
	}
	if envPort == "" {
		t.Fatalf("%s missing PORT= line", envExamplePath)
	}

	text := string(readGuideFile(t, startHerePath))
	matches := localhostURLRe.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		t.Fatalf("%s contains no http://127.0.0.1:<port> URL", startHerePath)
	}
	for _, m := range matches {
		if m[1] != envPort {
			t.Errorf("%s URL %q uses port %s, want %s from %s", startHerePath, m[0], m[1], envPort, envExamplePath)
		}
	}
}

func TestGuideReferencedFilesExist(t *testing.T) {
	for _, p := range []string{envExamplePath, launchdMDPath, deployMDPath, licensePath, noticePath} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("referenced file %s missing: %v", p, err)
		}
	}

	text := string(readGuideFile(t, startHerePath))
	for _, doc := range docsPathRe.FindAllString(text, -1) {
		target := "../../" + doc
		if _, err := os.Stat(target); err != nil {
			t.Errorf("%s references %s, but %s does not exist: %v", startHerePath, doc, target, err)
		}
	}
}

func TestGuideInstallMDMatchesStartHere(t *testing.T) {
	startHere := readGuideFile(t, startHerePath)
	installMD := string(readGuideFile(t, installMDPath))

	if strings.Contains(installMD, "@VERSION@") {
		t.Errorf("%s must not contain @VERSION@ (replace with vX.Y.Z)", installMDPath)
	}

	const openFence = "```text\n"
	const closeFence = "\n```"

	if n := strings.Count(installMD, openFence); n != 1 {
		t.Fatalf("%s must contain exactly one %q fence opener, found %d", installMDPath, "```text", n)
	}
	startIdx := strings.Index(installMD, openFence)
	bodyStart := startIdx + len(openFence)
	endRel := strings.Index(installMD[bodyStart:], closeFence)
	if endRel < 0 {
		t.Fatalf("%s missing closing fence for text block", installMDPath)
	}

	got := []byte(installMD[bodyStart : bodyStart+endRel+1])
	want := bytes.ReplaceAll(startHere, []byte("@VERSION@"), []byte("vX.Y.Z"))
	if !bytes.Equal(got, want) {
		t.Errorf("%s text block does not match %s with @VERSION@ replaced by vX.Y.Z", installMDPath, startHerePath)
	}
}
