package contract

import (
	"fmt"
	"go/format"
	"go/token"
	"strings"
)

// initialisms are the words that Go style writes in one case, such as ID in PostID.
const initialisms = " ACL API ASCII CPU CSS DNS EOF GUID HTML HTTP HTTPS ID IP JSON QPS RAM RPC SLA SMTP SQL SSH TCP TLS TTL UDP UI UID URI URL UTF8 UUID VM XML XMPP XSRF XSS "

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }

// FieldName maps a wire name to an exported Go selector. Like Go style, it writes common
// initialisms in upper case: userId becomes UserID and apiUrl becomes APIURL.
func FieldName(name string) string {
	var b strings.Builder
	start := 0
	word := func(end int) {
		w := name[start:end]
		if strings.Contains(initialisms, " "+strings.ToUpper(w)+" ") {
			w = strings.ToUpper(w)
		}
		b.WriteString(w)
		start = end
	}
	for i := 1; i < len(name); i++ {
		// A word starts at an upper case letter after a lower case letter or a digit, or at the
		// last upper case letter of a run that a lower case letter follows, as in HTTPServer.
		prev, c := name[i-1], name[i]
		next := i+1 < len(name) && isLower(name[i+1])
		if isUpper(c) && (isLower(prev) || '0' <= prev && prev <= '9' || isUpper(prev) && next) {
			word(i)
		}
	}
	word(len(name))
	s := b.String()
	return strings.ToUpper(s[:1]) + s[1:]
}

// ParamsSource is shared by the in-memory type checker and the disk emitter.
func ParamsSource(pkg string, params []string) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n// PathParams contains the dynamic segments of this route.\ntype PathParams struct {\n", pkg)
	seen := map[string]bool{}
	for _, name := range params {
		field := FieldName(name)
		if !token.IsExported(field) || field == "PathParams" || seen[field] {
			return nil, fmt.Errorf("cannot derive a unique exported field for [%s]", name)
		}
		seen[field] = true
		fmt.Fprintf(&b, "%s string `path:%q`\n", field, name)
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}
