package contract

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"unicode"
)

// ValidOperationName keeps scaffolding and filename-based generation in sync.
func ValidOperationName(name string) bool {
	return OperationNameProblem(name) == ""
}

// OperationNameProblem explains why name cannot name an operation, or returns "". The name is the
// Go function and the last part of the TypeScript name, so it is an ASCII Go identifier that
// starts with a letter and that neither Go, JavaScript nor the generated route.go reserves.
func OperationNameProblem(name string) string {
	if problem := identifierProblem(name); problem != "" {
		return problem
	}
	if name[0] == '_' {
		return fmt.Sprintf("%q starts with _", name)
	}
	switch {
	case token.IsKeyword(name):
		return fmt.Sprintf("%s is a Go keyword", name)
	case types.Universe.Lookup(name) != nil:
		return fmt.Sprintf("%s is a predeclared Go identifier", name)
	case name == "constructor" || name == "prototype" || name == "then":
		return fmt.Sprintf("%s is a reserved JavaScript name", name)
	}
	switch name {
	case "init", "Middleware", "http", "morph", "route", "time",
		"GET", "POST", "PUT", "PATCH", "DELETE", "morphGET", "morphPOST", "morphPUT", "morphPATCH", "morphDELETE":
		return fmt.Sprintf("%s is reserved for the generated route.go", name)
	}
	return ""
}

// reservedNames are the members of Object.prototype, which TypeScript sees on every object type:
// an optional property with one of these names cannot be left out, and __proto__ sets the
// prototype of an object literal. A then property makes an object look like a promise.
var reservedNames = []string{
	"__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__", "__proto__",
	"constructor", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "prototype", "then",
	"toLocaleString", "toString", "valueOf",
}

// ReservedName reports a JavaScript name that a route parameter or a path, query or JSON field
// cannot have, because the generated TypeScript types and the client read it as a property.
func ReservedName(name string) bool {
	return slices.Contains(reservedNames, name)
}

// NameProblem explains why name cannot name a route parameter, or returns "". A parameter name is
// an ASCII identifier, because its Go field comes from it, and not a reserved JavaScript name.
func NameProblem(name string) string {
	if problem := identifierProblem(name); problem != "" {
		return problem
	}
	if ReservedName(name) {
		return fmt.Sprintf("%s is a reserved JavaScript name", name)
	}
	return ""
}

// identifierProblem explains why name is not an ASCII identifier, or returns "".
func identifierProblem(name string) string {
	if name == "" {
		return "the name is empty"
	}
	for i, r := range name {
		switch {
		case r > unicode.MaxASCII:
			return fmt.Sprintf("%q has the non-ASCII character %q", name, r)
		case r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z':
		case '0' <= r && r <= '9':
			if i == 0 {
				return fmt.Sprintf("%q starts with a digit", name)
			}
		default:
			return fmt.Sprintf("%q has the character %q", name, r)
		}
	}
	return ""
}
