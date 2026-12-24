package app

import "api-z/version"

// Version returns the application version, injected at build time (see
// package version); everything that reports a version reads it here.
func Version() string { return version.String() }

func VersionLabel() string { return "api-z " + Version() }
