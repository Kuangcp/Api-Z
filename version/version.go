// Package version carries the one version string every part of api-z
// reports, injected at build time so it always matches the release tag:
//
//	go build -ldflags "-X api-z/version.buildVersion=0.2.0"
//
// Release CI passes the pushed tag; local builds get it from
// tools/version.sh through the Makefile. Source builds without it report
// "dev", never a stale release number.
package version

// buildVersion is replaced with -X api-z/version.buildVersion=<version>.
var buildVersion = "dev"

// String returns the build version: the release tag without its leading
// v, a local build's git describe, or "dev" for a plain go build/go run.
func String() string { return buildVersion }
