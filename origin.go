package morph

import (
	"context"
	"net/http"
)

// crossOrigin rejects unsafe requests that a browser sends from another
// origin. It reads Sec-Fetch-Site, or compares Origin with Host when a browser
// does not send Sec-Fetch-Site. GET, HEAD and OPTIONS always pass, and so do
// requests without either header, such as calls from servers, curl or
// webhooks. Next forwards the Host header of the client to Go routes, but a
// proxy.ts rewrite changes it to localhost. Only browsers from before 2023,
// which do not send Sec-Fetch-Site, depend on Host.
var crossOrigin = http.NewCrossOriginProtection()

var crossOriginRequest = Fail(403, "CROSS_ORIGIN_REQUEST", "Cross-origin request rejected")

type trustKey struct{}

// TrustOrigins lets browser pages on the given origins call next with POST,
// PUT, PATCH and DELETE. Without it, Morph answers such a request from another
// origin, also from another subdomain, with 403 CROSS_ORIGIN_REQUEST. An
// origin has the form "https://app.example.com" or "http://localhost:3001",
// with no path. "*" trusts every origin and turns the check off. Use it only
// when the routes do not depend on cookies, for example when every caller
// sends a token in a header.
//
// Use it in the Middleware function of a route folder:
//
//	func Middleware(next http.Handler) http.Handler {
//		return morph.TrustOrigins(next, "https://app.example.com")
//	}
//
// TrustOrigins does not send CORS headers. A page on another origin needs
// them to read the response or to send a JSON body. TrustOrigins panics when
// an origin is not valid, so the error shows when the server starts.
func TrustOrigins(next http.Handler, origins ...string) http.Handler {
	trusted := make(map[string]bool, len(origins))
	for _, origin := range origins {
		if origin != "*" {
			if err := new(http.CrossOriginProtection).AddTrustedOrigin(origin); err != nil {
				panic("morph: TrustOrigins: " + err.Error())
			}
		}
		trusted[origin] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Keep the origins that an outer TrustOrigins trusts.
		outer, _ := r.Context().Value(trustKey{}).(func(string) bool)
		trust := func(origin string) bool {
			return trusted["*"] || trusted[origin] || outer != nil && outer(origin)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), trustKey{}, trust)))
	})
}

// checkOrigin returns 403 CROSS_ORIGIN_REQUEST for an unsafe cross-origin
// browser request whose origin no TrustOrigins trusts.
func checkOrigin(r *http.Request) error {
	if crossOrigin.Check(r) == nil {
		return nil
	}
	if trust, ok := r.Context().Value(trustKey{}).(func(string) bool); ok && trust(r.Header.Get("Origin")) {
		return nil
	}
	return crossOriginRequest
}
