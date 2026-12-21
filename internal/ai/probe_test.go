package ai

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbe(t *testing.T) {
	for _, tc := range []struct{ client, path, body string }{
		{"claude", "/v1/messages", `{"content":[{"text":"ok"}]}`},
		{"codex", "/responses", `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`},
		{"grok", "/chat/completions", `{"choices":[{"message":{"content":"OK"}}]}`},
	} {
		t.Run(tc.client, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "HEAD" {
					if r.Header.Get("Authorization") != "" {
						t.Error("key leaked")
					}
					w.WriteHeader(401)
					return
				}
				if r.Method != "POST" || r.URL.Path != tc.path || r.Header.Get("Authorization") != "Bearer test" {
					t.Error(r.Method, r.URL.Path)
				}
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			if r := Probe(t.Context(), "example", tc.client, "network", server.URL, "m", "test"); r.HTTP != 401 || r.Status != "failed" {
				t.Fatal(r)
			}
			if r := Probe(t.Context(), "example", tc.client, "live", server.URL, "m", "test"); r.Status != "ok" {
				t.Fatal(r)
			}
		})
	}
	for _, raw := range []string{"http://example.org", "https://x:y@example.org", "https://example.org?a=token", "file:///tmp/x"} {
		if _, err := Endpoint(raw); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestIncompleteInference(t *testing.T) {
	for _, v := range []struct{ client, body string }{
		{"codex", `{"status":"incomplete","output":[{"type":"message","content":[{"text":"partial"}]}]}`},
		{"codex", `{"output":[{"type":"reasoning"}]}`},
		{"grok", `{"choices":[{"message":{}}]}`},
		{"claude", `{"content":[{"text":" "}]}`},
		{"claude", `{"error":{"message":"secret"},"content":[{"text":"OK"}]}`},
	} {
		if validInference(v.client, []byte(v.body)) {
			t.Fatal("accepted incomplete inference", v.client)
		}
	}
}

func TestLiveDoesNotForward(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			t.Error("redirect followed")
		}
		http.Redirect(w, r, "/other", 307)
	}))
	defer server.Close()
	if r := Probe(t.Context(), "example", "codex", "live", server.URL, "m", "secret"); r.HTTP != 307 || r.Status != "failed" {
		t.Fatal(r)
	}
}
