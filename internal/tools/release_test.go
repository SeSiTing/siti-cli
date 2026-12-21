package tools

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelease(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		body         string
		valid, newer bool
	}{
		{`{"tag_name":"v2.0.10","body":"a\u001b[31m"}`, true, true},
		{`{"tag_name":"v2.0.1"}`, true, false},
		{`{"tag_name":"v2.0.10","prerelease":true}`, false, false},
		{`{"tag_name":"v2.0.9-rc"}`, false, false},
		{`{"tag_name":"v2.0.010"}`, false, false},
		{`{}`, false, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.body) }))
		result, err := latest(t.Context(), srv.URL, "2.0.9")
		srv.Close()
		if tc.valid != (err == nil) || result.Available != tc.newer || tc.newer && result.Notes != "a[31m" {
			t.Fatalf("%v: %v %v", tc, result, err)
		}
	}
}
