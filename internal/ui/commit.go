package ui

import (
	"runtime/debug"
	"sync"
)

// commitShortLen is the number of revision characters shown in the column footer.
const commitShortLen = 7

var (
	commitOnce  sync.Once
	commitValue string
)

// buildCommit returns the full VCS revision the binary was built from, or "" when Go recorded none
// (go test, or a build outside a git checkout). It reads runtime/debug build info once. It
// reports vcs.revision only; vcs.modified is deliberately ignored.
var buildCommit = func() string {
	commitOnce.Do(func() {
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				commitValue = s.Value
				return
			}
		}
	})
	return commitValue
}

// shortCommit is the first commitShortLen characters of a revision ("" when unknown).
func shortCommit(full string) string {
	if len(full) > commitShortLen {
		return full[:commitShortLen]
	}
	return full
}
