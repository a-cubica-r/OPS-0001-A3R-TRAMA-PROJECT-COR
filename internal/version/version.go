// Package version holds the build version of trama.
package version

// Version is the release version. It defaults to "dev" and is overridden at
// build time with -ldflags "-X .../internal/version.Version=<value>".
var Version = "dev"
