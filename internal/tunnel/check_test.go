package tunnel

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTunnelCheck(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.URL.Path != "/" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		http.Redirect(w, r, "/forbidden", 302)
	}))
	defer s.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	port := s.Listener.Addr().(*net.TCPAddr).Port
	code, err := CheckHTTP(t.Context(), Forward{LocalPort: port, URL: s.URL})
	if err != nil || code != 302 {
		t.Fatal(code, err)
	}
	for _, u := range []string{s.URL + "?password=secret", "https://example.com", "http://127.0.0.1:1"} {
		if _, err := CheckHTTP(t.Context(), Forward{LocalPort: port, URL: u}); err == nil {
			t.Fatal("accepted invalid destination")
		}
	}
}
