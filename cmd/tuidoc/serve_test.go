package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoopbackAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8787": true, "localhost:8787": true, "[::1]:8787": true, "localhost": true, "127.0.0.2": true,
		":8787": false, "0.0.0.0:8787": false, "192.168.1.2:8787": false, "evil.example": false, "localhost.evil.example:80": false,
	} {
		if got := loopbackAddr(addr); got != want {
			t.Errorf("loopbackAddr(%q) = %v, want %v", addr, got, want)
		}
	}
}

// The guard refuses a request for another host name, as a DNS-rebinding page
// sends, and an unsafe request from another site's page; the console's own
// page and non-browser clients pass.
func TestGuard(t *testing.T) {
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		name, method, host string
		header             map[string]string
		want               int
	}{
		{"a client without browser headers", "POST", "127.0.0.1:8787", nil, http.StatusNoContent},
		{"the console's own page", "POST", "localhost:8787", map[string]string{"Origin": "http://localhost:8787", "Sec-Fetch-Site": "same-origin"}, http.StatusNoContent},
		{"a read from the page", "GET", "127.0.0.1:8787", nil, http.StatusNoContent},
		{"another host name", "GET", "evil.example:8787", nil, http.StatusForbidden},
		{"another site's page", "POST", "127.0.0.1:8787", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another site's page without fetch metadata", "POST", "127.0.0.1:8787", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/sessions", nil)
		for k, v := range tc.header {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}
