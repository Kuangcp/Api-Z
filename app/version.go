package app

// buildVersion is the application version shown by -version, the settings
// dialog and the update window. Release builds inject the git tag with
// -ldflags "-X api-z/app.buildVersion=<version>"; development builds keep
// the default.
var buildVersion = "0.1.0"

// Version returns the application version.
func Version() string { return buildVersion }

func VersionLabel() string { return "api-z " + Version() }
