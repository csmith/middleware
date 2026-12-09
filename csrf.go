package middleware

import (
	"net/http"
	"net/url"
)

// CrossOriginProtection is a middleware that denies unsafe requests that
// originated from a different origin, to defend against CSRF attacks.
//
// GET, HEAD and OPTIONS requests are always allowed. Any other request has
// its Sec-Fetch-Site header verified. If present, it must either be
// "same-origin" or "none" for the request to proceed. If it is absent (e.g.
// from older browsers, or sites served over plain HTTP), the host in the
// Origin header, if any, must match the request's Host.
//
// Denied requests are responded to with a 403 response with no body.
// Chain this middleware with ErrorHandler to customise this.
func CrossOriginProtection() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			if !sameOrigin(r) {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "":
		// Not sent over plain HTTP or by older browsers, so fall back to Origin.
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		return err == nil && u.Host == r.Host
	default:
		return false
	}
}
