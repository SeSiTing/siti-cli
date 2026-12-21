package diagnose

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRoutes(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
		}
		w.WriteHeader(403)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	r := probe(t.Context(), server.Client().Transport, u, "direct")
	if r.Status != "warning" || r.HTTP != 403 {
		t.Fatal(r)
	}
	if _, ok := r.Timings["tls"]; !ok {
		t.Fatal("tls phase missing")
	}
	r = Probe(t.Context(), u, "direct", nil)
	if r.Status != "failed" || r.Stage != "tls" {
		t.Fatal(r)
	}
}
