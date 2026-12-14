package contract

import (
	"go/token"
	"go/types"
	"regexp"
)

var operationIdentifier = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)

// ValidOperationName keeps scaffolding and filename-based generation in sync.
func ValidOperationName(name string) bool {
	if !operationIdentifier.MatchString(name) || !token.IsIdentifier(name) || types.Universe.Lookup(name) != nil {
		return false
	}
	switch name {
	case "constructor", "prototype", "then", "init", "Middleware", "http", "morph", "route", "time":
		return false
	case "GET", "POST", "PUT", "PATCH", "DELETE", "morphGET", "morphPOST", "morphPUT", "morphPATCH", "morphDELETE":
		return false
	}
	return true
}
