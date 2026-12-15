package morph

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Context carries the middleware request context and stages response changes
// until the operation and JSON encoding both succeed.
//
// The zero value is ready to use, so a test can call an operation with
// &Context{Context: ctx, Request: r}. The handler built by ContextHandler
// sends the staged status, headers and cookies. To check them in a test,
// serve the request through that handler with net/http/httptest.
type Context struct {
	context.Context
	Request *http.Request
	headers http.Header
	status  int    // 0 means 200
	problem string // first misuse, logged by the handler
}

// Header reads the first request header value.
func (c *Context) Header(name string) string { return c.Request.Header.Get(name) }

// Cookie looks up a request cookie.
func (c *Context) Cookie(name string) (*http.Cookie, error) { return c.Request.Cookie(name) }

// Status selects 200 (the default) or 201. Any other code is a developer
// error: the handler logs it and sends 500.
func (c *Context) Status(code int) {
	if code != http.StatusOK && code != http.StatusCreated {
		c.misuse(fmt.Sprintf("ctx.Status(%d): only 200 and 201 are supported", code))
		return
	}
	c.status = code
}

func (c *Context) statusCode() int {
	if c.status == 0 {
		return http.StatusOK
	}
	return c.status
}

var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// SetHeader stages a response header. It replaces a header with the same name
// that middleware set. Morph owns JSON, framing and cookies, so these names
// are developer errors: Content-Type, Content-Length, Content-Encoding,
// Transfer-Encoding, Trailer, Connection, Keep-Alive, Upgrade, TE and
// Set-Cookie. The handler logs such an error and sends 500.
func (c *Context) SetHeader(name, value string) {
	switch strings.ToLower(name) {
	case "set-cookie":
		c.misuse(fmt.Sprintf("ctx.SetHeader(%q): use ctx.SetCookie", name))
		return
	case "content-type", "content-length", "content-encoding", "transfer-encoding", "trailer", "connection", "keep-alive", "upgrade", "te":
		c.misuse(fmt.Sprintf("ctx.SetHeader(%q): Morph sets this header", name))
		return
	}
	if !headerName.MatchString(name) {
		c.misuse(fmt.Sprintf("ctx.SetHeader(%q): invalid header name", name))
		return
	}
	if strings.ContainsFunc(value, func(r rune) bool { return r < 32 && r != '\t' || r == 127 }) {
		c.misuse(fmt.Sprintf("ctx.SetHeader(%q): the value contains a control character", name))
		return
	}
	if c.headers == nil {
		c.headers = make(http.Header)
	}
	c.headers.Set(name, value)
}

// SetCookie appends a cookie to the pending response. A nil or invalid
// cookie is a developer error: the handler logs it and sends 500.
func (c *Context) SetCookie(cookie *http.Cookie) {
	if cookie == nil {
		c.misuse("ctx.SetCookie(nil)")
		return
	}
	if err := cookie.Valid(); err != nil {
		c.misuse(fmt.Sprintf("ctx.SetCookie(%q): %v", cookie.Name, err))
		return
	}
	if c.headers == nil {
		c.headers = make(http.Header)
	}
	c.headers.Add("Set-Cookie", cookie.String())
}

func (c *Context) misuse(problem string) {
	if c.problem == "" {
		c.problem = problem
	}
}
