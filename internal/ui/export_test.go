package ui

// ContentSecurityPolicyForTest exposes the CSP the middleware sets.
const ContentSecurityPolicyForTest = contentSecurityPolicy

// SetBuildCommitForTest replaces the build-commit source and returns a function that restores it.
func SetBuildCommitForTest(fn func() string) (restore func()) {
	old := buildCommit
	buildCommit = fn
	return func() { buildCommit = old }
}

// FormatDateLongForTest exposes formatDateLong.
var FormatDateLongForTest = formatDateLong
