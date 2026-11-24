package ui

import "strings"

// authTypeOptions are the labels shown in auth selectors. The stored wire
// values stay api-x compatible: noAuth persists as "noauth" and Cookie as
// "cookie".
var authTypeOptions = []string{"inherit", "noAuth", "bearer", "basic", "apikey", "jwt", "cookie"}

func authTypeOption(typ string) string {
	if strings.EqualFold(strings.TrimSpace(typ), "noauth") {
		return "noAuth"
	}
	for _, option := range authTypeOptions {
		if strings.EqualFold(option, typ) {
			return option
		}
	}
	return typ
}

func authTypeFromOption(option string) string {
	if strings.EqualFold(option, "noAuth") {
		return "noauth"
	}
	return option
}
