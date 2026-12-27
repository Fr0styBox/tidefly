package middleware

import (
	"net"
	"net/http"
)

var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Real-Ip", "True-Client-Ip"}

// DirectPrivate answers only calls that come straight from a loopback or private
// address; anything a proxy forwarded is not found.
func DirectPrivate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() && !ip.IsPrivate() {
			http.NotFound(w, r)
			return
		}
		for _, h := range forwardHeaders {
			if r.Header.Get(h) != "" {
				http.NotFound(w, r)
				return
			}
		}
		next(w, r)
	}
}
