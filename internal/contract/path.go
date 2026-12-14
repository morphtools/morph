package contract

import (
	"fmt"
	"regexp"
	"strings"
)

var invalidImport = regexp.MustCompile(`[^a-zA-Z0-9._~-]`)

// VirtualPath gives the scanner and editor the same module-relative package identity.
func VirtualPath(rel string) string {
	segments := strings.Split(rel, "/")
	for i, v := range segments {
		if invalidImport.MatchString(v) || strings.HasPrefix(v, "_morph_") {
			segments[i] = fmt.Sprintf("_morph_%x", v)
		}
	}
	return strings.Join(segments, "/")
}
