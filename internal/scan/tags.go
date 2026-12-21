package scan

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/morphtools/morph/internal/contract"
)

// reservedNameError is a wire name that is a reserved JavaScript name, such as query:"constructor".
type reservedNameError struct{ source, name string }

func (e reservedNameError) Error() string {
	return fmt.Sprintf("field name %q is a reserved JavaScript name", e.name)
}

// fix tells how to rename the field. A path name also names the dynamic folder of the route.
func (e reservedNameError) fix() string {
	example := fmt.Sprintf("%s:%q", e.source, e.name+"Value")
	switch e.source {
	case "path":
		return fmt.Sprintf("Rename the dynamic folder and the path parameter, for example [%sValue] and %s.", e.name, example)
	case "query":
		return "Rename the query parameter, for example " + example + "."
	}
	return "Rename the JSON field, for example " + example + "."
}

// urlOptionError is a tag option on a path or query field, such as query:"after,string".
type urlOptionError struct{ source, option string }

func (e urlOptionError) Error() string {
	return fmt.Sprintf("invalid or duplicate %s option %q", e.source, e.option)
}

func (e urlOptionError) fix() string {
	fix := fmt.Sprintf("Remove the option: a %s tag takes only the name. ", e.source)
	if e.option == "string" {
		return fix + `For integers above 2^53-1, add morph:"bigint" (TypeScript bigint) or use a Go string field.`
	}
	if e.source == "query" {
		return fix + "For an optional query field, use a pointer."
	}
	return fix + "A path field is always required."
}

// errNoSource is a field without a path, query or json tag. An embedded struct needs none.
var errNoSource = errors.New("missing source tag")

// errEmptyName is a tag with only options, such as json:",inline" on an embedded struct.
var errEmptyName = errors.New("empty field name")

// Read each key explicitly because reflect.StructTag.Lookup hides duplicate tags.
func tags(raw string, input bool) (string, fieldOptions, error) {
	var opt fieldOptions
	var name string
	for raw != "" {
		raw = strings.TrimLeft(raw, " ")
		if raw == "" {
			break
		}
		key, rest, ok := strings.Cut(raw, ":")
		if !ok || key == "" || strings.ContainsAny(key, " \t\n\"") || !strings.HasPrefix(rest, "\"") {
			return "", opt, fmt.Errorf("malformed struct tag")
		}
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return "", opt, err
		}
		raw = rest[len(quoted):]
		if raw != "" && raw[0] != ' ' {
			return "", opt, fmt.Errorf("missing space between tags")
		}
		value, err := strconv.Unquote(quoted)
		if err != nil {
			return "", opt, err
		}
		switch key {
		case "morph":
			if opt.codec != "" || value == "" {
				return "", opt, fmt.Errorf("repeated or empty morph tag")
			}
			opt.codec = value
		case "path", "query", "json":
			if opt.source != "" || (!input && key != "json") {
				return "", opt, fmt.Errorf("conflicting or misplaced source tag %q", key)
			}
			opt.source = key
			parts := strings.Split(value, ",")
			name = parts[0]
			if key == "json" && value == "-" {
				name = ""
				continue
			}
			if name == "" {
				return "", opt, errEmptyName
			}
			if contract.ReservedName(name) {
				return "", opt, reservedNameError{key, name}
			}
			if key == "json" {
				for _, r := range name {
					if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r) {
						return "", opt, fmt.Errorf("invalid JSON name %q", name)
					}
				}
			}
			for _, option := range parts[1:] {
				switch {
				case key == "json" && (option == "omitempty" || option == "omitzero") && !opt.optional:
					opt.optional = true
				case key == "json" && option == "string" && !opt.quoted:
					opt.quoted = true
				case key != "json":
					return "", opt, urlOptionError{key, option}
				default:
					return "", opt, fmt.Errorf("invalid or duplicate %s option %q", key, option)
				}
			}
		}
	}
	if opt.source == "" {
		return "", opt, errNoSource
	}
	if name == "" && opt.codec != "" {
		return "", opt, fmt.Errorf("conversion on ignored field")
	}
	return name, opt, nil
}
