package web

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const releaseWorkflowPath = "../../.github/workflows/release.yml"

var (
	rwTopKeyRe     = regexp.MustCompile(`^([A-Za-z0-9_-]+):(.*)$`)
	rwJobKeyRe     = regexp.MustCompile(`^  ([A-Za-z0-9_-]+):$`)
	rwUsesRe       = regexp.MustCompile(`(?:^|\s)uses:\s*(\S+)`)
	rwPinnedSHARe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}$`)
	rwSecretsRefRe = regexp.MustCompile(`\bsecrets\.([A-Za-z0-9_]+)`)
)

func readReleaseWorkflow(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(releaseWorkflowPath)
	if err != nil {
		t.Fatalf("read %s: %v", releaseWorkflowPath, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func stripYAMLComment(line string) string {
	if idx := strings.Index(line, "#"); idx >= 0 {
		return strings.TrimRight(line[:idx], " \t")
	}
	return line
}

func splitTopLevelSections(src string) map[string][]string {
	sections := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(src, "\n") {
		if m := rwTopKeyRe.FindStringSubmatch(line); m != nil {
			cur = m[1]
			sections[cur] = append(sections[cur], line)
			continue
		}
		if cur != "" {
			sections[cur] = append(sections[cur], line)
		}
	}
	return sections
}

func splitJobs(jobSection []string) map[string][]string {
	jobs := map[string][]string{}
	cur := ""
	for _, line := range jobSection[1:] {
		if m := rwJobKeyRe.FindStringSubmatch(line); m != nil {
			cur = m[1]
			jobs[cur] = nil
			continue
		}
		if cur != "" {
			jobs[cur] = append(jobs[cur], line)
		}
	}
	return jobs
}

func TestReleaseWorkflowTriggers(t *testing.T) {
	sections := splitTopLevelSections(readReleaseWorkflow(t))
	onLines, ok := sections["on"]
	if !ok {
		t.Fatalf("%s missing top-level on: section", releaseWorkflowPath)
	}

	var triggers []string
	curTrigger := ""
	inTags := false
	hasTagPattern := false
	for _, raw := range onLines[1:] {
		line := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.Contains(trimmed, ":") {
			key := strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[0])
			triggers = append(triggers, key)
			curTrigger = key
			inTags = false
			continue
		}
		switch curTrigger {
		case "push":
			if trimmed == "tags:" {
				inTags = true
				continue
			}
			if strings.HasPrefix(trimmed, "branches:") {
				t.Errorf("push trigger must not specify branches:")
			}
			if inTags && strings.HasPrefix(trimmed, "-") {
				pat := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")), `"'`)
				if strings.HasPrefix(pat, "v") {
					hasTagPattern = true
				} else {
					t.Errorf("push tag pattern %q must start with 'v'", pat)
				}
			}
		case "workflow_dispatch":
			if strings.HasPrefix(trimmed, "inputs:") {
				t.Errorf("workflow_dispatch must not declare inputs:")
			} else {
				t.Errorf("unexpected key under workflow_dispatch: %q", trimmed)
			}
		}
	}

	want := map[string]bool{"push": false, "workflow_dispatch": false}
	for _, tr := range triggers {
		if _, allowed := want[tr]; !allowed {
			t.Errorf("disallowed trigger %q in %s (only push of tags and workflow_dispatch are allowed)", tr, releaseWorkflowPath)
			continue
		}
		if want[tr] {
			t.Errorf("duplicate trigger %q in %s", tr, releaseWorkflowPath)
		}
		want[tr] = true
	}
	for tr, seen := range want {
		if !seen {
			t.Errorf("missing required trigger %q in %s", tr, releaseWorkflowPath)
		}
	}
	if !hasTagPattern {
		t.Errorf("push trigger must specify a v* tag pattern")
	}

	raw := readReleaseWorkflow(t)
	for _, forbidden := range []string{"pull_request:", "pull_request_target:", "schedule:"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("forbidden trigger token %q found in %s", forbidden, releaseWorkflowPath)
		}
	}
}

func TestReleaseWorkflowPermissions(t *testing.T) {
	sections := splitTopLevelSections(readReleaseWorkflow(t))
	permLines, ok := sections["permissions"]
	if !ok {
		t.Fatalf("%s missing top-level permissions: section", releaseWorkflowPath)
	}

	var topPerms []string
	for _, raw := range permLines[1:] {
		line := strings.TrimSpace(stripYAMLComment(raw))
		if line == "" {
			continue
		}
		topPerms = append(topPerms, line)
	}
	if len(topPerms) != 1 || topPerms[0] != "contents: read" {
		t.Errorf("top-level permissions = %v, want exactly [\"contents: read\"]", topPerms)
	}

	jobs := splitJobs(sections["jobs"])
	if len(jobs) == 0 {
		t.Fatalf("%s has no jobs", releaseWorkflowPath)
	}
	publishLines, ok := jobs["publish"]
	if !ok {
		t.Fatalf("%s missing publish job", releaseWorkflowPath)
	}

	for name, lines := range jobs {
		body := strings.Join(lines, "\n")
		for _, perm := range []string{"contents: write", "id-token: write", "attestations: write"} {
			if name == "publish" {
				if !strings.Contains(body, perm) {
					t.Errorf("publish job missing required permission %q", perm)
				}
			} else if strings.Contains(body, perm) {
				t.Errorf("job %q must not contain permission %q (allowed in publish only)", name, perm)
			}
		}
		if name != "publish" && strings.Contains(body, ": write") {
			t.Errorf("job %q must not grant any write permission", name)
		}
	}

	hasPublishIf := false
	for _, raw := range publishLines {
		if strings.HasPrefix(raw, "    if:") {
			cond := strings.TrimSpace(stripYAMLComment(strings.TrimPrefix(raw, "    if:")))
			if cond == "github.event_name == 'push'" {
				hasPublishIf = true
			} else {
				t.Errorf("publish job if condition = %q, want %q", cond, "github.event_name == 'push'")
			}
		}
	}
	if !hasPublishIf {
		t.Errorf("publish job missing condition: if: github.event_name == 'push'")
	}
}

func TestReleaseWorkflowPinsTimeoutsAndSecrets(t *testing.T) {
	src := readReleaseWorkflow(t)
	sections := splitTopLevelSections(src)
	jobs := splitJobs(sections["jobs"])

	usesCount := 0
	for i, raw := range strings.Split(src, "\n") {
		line := stripYAMLComment(raw)
		if m := rwUsesRe.FindStringSubmatch(line); m != nil {
			usesCount++
			ref := m[1]
			if !rwPinnedSHARe.MatchString(ref) {
				t.Errorf("%s:%d: uses ref %q must be pinned to a full 40-char lowercase hex SHA", releaseWorkflowPath, i+1, ref)
			}
		}
	}
	if usesCount == 0 {
		t.Errorf("%s contains no uses: entries", releaseWorkflowPath)
	}

	for name, lines := range jobs {
		hasTimeout := false
		for _, raw := range lines {
			if strings.HasPrefix(raw, "    timeout-minutes:") {
				hasTimeout = true
				break
			}
		}
		if !hasTimeout {
			t.Errorf("job %q missing timeout-minutes:", name)
		}
	}

	for _, m := range rwSecretsRefRe.FindAllStringSubmatch(src, -1) {
		if m[1] != "GITHUB_TOKEN" {
			t.Errorf("disallowed secrets reference %q in %s", m[0], releaseWorkflowPath)
		}
	}
}

func TestReleaseWorkflowArtifactsAndDraftRelease(t *testing.T) {
	src := readReleaseWorkflow(t)

	for _, want := range []string{
		"_macos_arm64.tar.gz",
		"_macos_amd64.tar.gz",
		"_windows_amd64.zip",
		"SHA256SUMS",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("%s missing expected reference %q", releaseWorkflowPath, want)
		}
	}

	lines := strings.Split(src, "\n")
	foundCreate := false
	for i, raw := range lines {
		if strings.Contains(stripYAMLComment(raw), "gh release create") {
			foundCreate = true
			window := strings.Join(lines[i:min(i+8, len(lines))], " ")
			if !strings.Contains(window, "--draft") {
				t.Errorf("%s:%d: gh release create must pass --draft", releaseWorkflowPath, i+1)
			}
		}
	}
	if !foundCreate {
		t.Errorf("%s missing gh release create command", releaseWorkflowPath)
	}
}
