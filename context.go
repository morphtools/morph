package morph

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

// Context carries the middleware request context and stages response changes
// until the operation and JSON encoding both succeed.
type Context struct {
	context.Context
	Request *http.Request
	headers http.Header
	status  int
	invalid bool
}

// Header reads the first request header value.
func (c *Context) Header(name string) string { return c.Request.Header.Get(name) }

// Cookie looks up a request cookie.
func (c *Context) Cookie(name string) (*http.Cookie, error) { return c.Request.Cookie(name) }

// Status selects 200 (the default) or 201.
func (c *Context) Status(code int) {
	if code != http.StatusOK && code != http.StatusCreated {
		c.invalid = true
		return
	}
	c.status = code
}

var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// SetHeader stages a response header. Morph owns JSON, framing and cookies.
func (c *Context) SetHeader(name, value string) {
	switch strings.ToLower(name) {
	case "content-type", "content-length", "content-encoding", "transfer-encoding", "trailer", "connection", "keep-alive", "upgrade", "te", "set-cookie":
		c.invalid = true
		return
	}
	if !headerName.MatchString(name) || strings.ContainsFunc(value, func(r rune) bool { return r < 32 && r != '\t' || r == 127 }) {
		c.invalid = true
		return
	}
	c.headers.Set(name, value)
}

// SetCookie appends a cookie to the pending response.
func (c *Context) SetCookie(cookie *http.Cookie) {
	if cookie == nil || cookie.Valid() != nil {
		c.invalid = true
		return
	}
	c.headers.Add("Set-Cookie", cookie.String())
}
