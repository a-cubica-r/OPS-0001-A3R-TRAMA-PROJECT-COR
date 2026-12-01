// Package version holds the build version of trama.
package version

// Version is the release version. It defaults to "dev" and is overridden at
// build time with -ldflags "-X .../internal/version.Version=<value>".
var Version = "dev"

// Commit is the short git commit, set at build time.
var Commit = "none"

// Date is the build date (UTC), set at build time.
var Date = "unknown"
