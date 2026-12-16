package scaffold

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

type plan struct {
	Result
	dir, symbol string
	context     bool
	fields      []contract.Field
	// explicitPath writes each path field in the input in place of PathParams, because one of them
	// reuses the integer type of an existing operation. See reusePathTypes.
	explicitPath bool
}

var (
	static  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(-[A-Za-z0-9]+)*$`)
	methods = map[string]string{"GET": "list", "POST": "create", "PUT": "replace", "PATCH": "update", "DELETE": "remove"}
)

// nameProblem explains why name cannot name a route parameter or an input field, or returns "".
// The Go field of the name must be exported, so it cannot start with _.
func nameProblem(name string) string {
	if problem := contract.NameProblem(name); problem != "" || !strings.HasPrefix(name, "_") {
		return problem
	}
	return fmt.Sprintf("%q starts with _", name)
}

// FixError is an error in the arguments of add, with the change that fixes it.
type FixError struct{ Problem, Fix string }

// Error ends with a period, as the other messages of the CLI do.
func (e *FixError) Error() string { return e.Problem + ". " + strings.TrimSuffix(e.Fix, ".") + "." }

// Explain splits an error of add into the problem and its fix. fix is "" when the error has none.
func Explain(err error) (problem, fix string) {
	var e *FixError
	if errors.As(err, &e) {
		return e.Problem, e.Fix
	}
	return err.Error(), ""
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func parse(args []string) (plan, error) {
	var p plan
	var query, body []string
	flags := flag.NewFlagSet("add", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Func("name", "", func(v string) error {
		if v == "" || p.symbol != "" {
			return fmt.Errorf("specify one nonempty name")
		}
		p.symbol = v
		return nil
	})
	flags.BoolVar(&p.context, "context", false, "")
	flags.BoolVar(&p.DryRun, "dry-run", false, "")
	flags.Bool("json", false, "")
	flags.Func("query", "", func(v string) error { query = append(query, v); return nil })
	flags.Func("body", "", func(v string) error { body = append(body, v); return nil })
	var positional []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return p, err
		}
		args = flags.Args()
		if len(args) > 0 {
			positional = append(positional, args[0])
			args = args[1:]
		}
	}
	if len(positional) != 2 {
		return p, fmt.Errorf("expected METHOD PATH")
	}
	p.Method = strings.ToUpper(positional[0])
	defaultName, ok := methods[p.Method]
	if !ok {
		return p, fmt.Errorf("unsupported method %q", p.Method)
	}
	if len(body) > 0 && p.Method == "GET" {
		return p, fmt.Errorf("GET cannot have a body")
	}
	raw := positional[1]
	if !strings.HasPrefix(raw, "/") {
		return p, fmt.Errorf("expected an API-relative path starting with /")
	}
	p.dir = "api"
	p.Path = "/api"
	var namespace []string
	catchAll := ""
	if raw != "/" {
		group := func(part string) bool {
			return strings.HasPrefix(part, "(") && strings.HasSuffix(part, ")") && static.MatchString(part[1:len(part)-1])
		}
		parts := strings.Split(raw[1:], "/")
		for i, part := range parts {
			p.dir += "/" + part
			if group(part) {
				continue
			}
			if catchAll != "" {
				problem := fmt.Sprintf("catch-all segment %q must be the last URL segment", catchAll)
				rest := slices.DeleteFunc(slices.Clone(parts[i:]), group)
				return p, &FixError{problem, contract.CatchAllLastFix(strings.TrimPrefix(p.Path, "/api"), rest)}
			}
			p.Path += "/" + part
			if param, ok := contract.ParseSegment(part); ok {
				if err := p.addParam(param); err != nil {
					return p, err
				}
				if param.CatchAll {
					catchAll = part
				}
				if p.Method == "GET" {
					defaultName = "by" + upper(param.Name)
					// Avoid a repeat such as posts.byPermalink.byPermalink for
					// /posts/by-permalink/[...permalink].
					if len(namespace) > 0 && namespace[len(namespace)-1] == defaultName {
						defaultName = "get"
					}
				}
				continue
			}
			if !static.MatchString(part) {
				return p, fmt.Errorf("invalid path segment %q", part)
			}
			words := strings.Split(part, "-")
			name := strings.ToLower(part[:1]) + words[0][1:]
			for _, w := range words[1:] {
				name += upper(w)
			}
			if name == "constructor" || name == "prototype" || name == "then" {
				return p, &FixError{fmt.Sprintf("unsafe namespace %q: %s is a reserved JavaScript name", name, name), "Choose another path segment."}
			}
			namespace = append(namespace, name)
			if p.Method == "GET" {
				defaultName = "list"
			}
		}
	}
	if p.Path == "/api" && p.Method == "GET" {
		defaultName = "index"
	}
	if p.symbol == "" {
		p.symbol = defaultName
	}
	if problem := contract.OperationNameProblem(p.symbol); problem != "" {
		return p, &FixError{fmt.Sprintf("invalid operation name %q: %s", p.symbol, problem), "Choose another --name, such as getProduct."}
	}
	p.Name = strings.Join(append(namespace, p.symbol), ".")
	for _, group := range []struct {
		source string
		values []string
	}{{"query", query}, {"json", body}} {
		for _, v := range group.values {
			key, kind, ok := strings.Cut(v, ":")
			if !ok {
				return p, fmt.Errorf("expected key:type, got %q", v)
			}
			optional := strings.HasSuffix(key, "?")
			if optional {
				key = strings.TrimSuffix(key, "?")
				if group.source == "json" {
					return p, &FixError{fmt.Sprintf("optional body field %q: add supports ? only for --query fields", key+"?"), fmt.Sprintf("Use --body %s:%s, then make the field a pointer with omitempty in the Go file.", key, kind)}
				}
			}
			if err := p.addField(key, group.source, kind, optional); err != nil {
				return p, err
			}
		}
	}
	return p, nil
}

// addParam adds the path field of a dynamic segment. A catch-all is a list of strings. The
// optional form [[...name]] makes it optional.
func (p *plan) addParam(param contract.Param) error {
	if problem := nameProblem(param.Name); problem != "" {
		return &FixError{fmt.Sprintf("invalid parameter %s: %s", param.Segment(), problem), fmt.Sprintf("Use an ASCII identifier that is not a reserved JavaScript name, such as %s.", param.Suggestion())}
	}
	if f := p.field(param.Name); f != nil {
		return &FixError{fmt.Sprintf("duplicate parameter %s: it gives the Go field %s, like the earlier parameter %s", param.Segment(), contract.FieldName(param.Name), f.Name), "Give each dynamic segment its own name, such as [postId] and [commentId]."}
	}
	if err := p.addField(param.Name, "path", "string", param.Optional); err != nil {
		return err
	}
	if param.CatchAll {
		p.fields[len(p.fields)-1].Type = contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	}
	return nil
}

// field returns the field with the Go field name of key, or nil.
func (p *plan) field(key string) *contract.Field {
	for i, f := range p.fields {
		if contract.FieldName(f.Name) == contract.FieldName(key) {
			return &p.fields[i]
		}
	}
	return nil
}

func (p *plan) addField(key, source, kind string, optional bool) error {
	if problem := nameProblem(key); problem != "" {
		return &FixError{fmt.Sprintf("invalid field name %q: %s", key, problem), "Use an ASCII identifier that is not a reserved JavaScript name, such as limit."}
	}
	if f := p.field(key); f != nil {
		return fmt.Errorf("duplicate field %q: it has the Go field name %s, like %q", key, contract.FieldName(key), f.Name)
	}
	switch kind {
	case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
	case "time.Time":
		if source != "json" {
			return fmt.Errorf("time.Time requires a JSON body")
		}
		kind = "time"
	default:
		return fmt.Errorf("unsupported scalar %q", kind)
	}
	p.fields = append(p.fields, contract.Field{Name: key, Source: source, Optional: optional, Type: contract.Type{Kind: kind}})
	return nil
}

// Check reports an error when the arguments of add are wrong, before any file is read.
func Check(args []string) error {
	_, err := parse(args)
	return err
}
