package app

import (
	"testing"

	"api-z/version"
)

// The app reports the version injected at build time, so nothing keeps a
// copy of its own that a release can forget to update.
func TestVersionComesFromBuildFlag(t *testing.T) {
	if got, want := Version(), version.String(); got != want {
		t.Fatalf("Version() = %q, want the injected %q", got, want)
	}
	if got, want := VersionLabel(), "api-z "+version.String(); got != want {
		t.Fatalf("VersionLabel() = %q, want %q", got, want)
	}
}
