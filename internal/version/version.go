// Package version holds build-time version metadata stamped via -ldflags.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Populated at build time via -ldflags "-X github.com/ghchinoy/go-rmscene/internal/version.<Var>=...".
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// IsRelease reports whether this binary was built with a release version tag.
func IsRelease() bool {
	return Version != "" && Version != "dev"
}

// ShortCommit returns the abbreviated git commit SHA, falling back to Go build info.
func ShortCommit() string {
	c := strings.TrimSpace(Commit)
	if c == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "vcs.revision" && s.Value != "" {
					c = s.Value
					break
				}
			}
		}
	}
	if len(c) > 12 {
		c = c[:12]
	}
	return c
}

// String returns the concise version string (e.g. "v0.1.0" or "dev+1152d0c").
func String() string {
	if IsRelease() {
		return Version
	}
	if c := ShortCommit(); c != "" {
		return "dev+" + c
	}
	return "dev"
}

// Full returns a human-readable version line including platform and optional build date.
func Full() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("rmscene %s", String()))
	if IsRelease() {
		if c := ShortCommit(); c != "" {
			parts = append(parts, "commit="+c)
		}
	}
	if d := strings.TrimSpace(Date); d != "" {
		parts = append(parts, "built="+d)
	}
	parts = append(parts, fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH))
	return strings.Join(parts, " ")
}
