// Package version holds build metadata injected at link time.
package version

// Set via -ldflags at build time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String renders the full version line.
func String() string {
	return Version + " (" + Commit + ", built " + Date + ")"
}
