package diagnose

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync"
	"time"
)

type Route struct {
	Target     string           `json:"target"`
	Via        string           `json:"via"`
	Status     string           `json:"status"`
	Stage      string           `json:"stage"`
	HTTP       int              `json:"http,omitempty"`
	Duration   int64            `json:"duration_ms"`
	Timings    map[string]int64 `json:"timings_ms"`
	Suggestion string           `json:"suggestion,omitempty"`
}

func Probe(ctx context.Context, target *url.URL, via string, proxy *url.URL) Route {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxy)
	defer tr.CloseIdleConnections()
	return probe(ctx, tr, target, via)
}

func probe(ctx context.Context, tr http.RoundTripper, target *url.URL, via string) Route {
	r := Route{Target: target.Host, Via: via, Status: "failed", Stage: "request", Timings: map[string]int64{}}
	start := time.Now()
	var mu sync.Mutex
	starts := map[string]time.Time{}
	stage := "request"
	begin := func(name string) { mu.Lock(); defer mu.Unlock(); stage = name; starts[name] = time.Now() }
	end := func(name string, err error) {
		mu.Lock()
		defer mu.Unlock()
		if t, ok := starts[name]; ok {
			r.Timings[name] = time.Since(t).Milliseconds()
		}
		stage = name
		if err == nil {
			stage = "http"
		}
	}
	trace := &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { begin("dns") },
		DNSDone:              func(i httptrace.DNSDoneInfo) { end("dns", i.Err) },
		ConnectStart:         func(string, string) { begin("tcp") },
		ConnectDone:          func(_, _ string, err error) { end("tcp", err) },
		TLSHandshakeStart:    func() { begin("tls") },
		TLSHandshakeDone:     func(_ tls.ConnectionState, err error) { end("tls", err) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { begin("http") },
		GotFirstResponseByte: func() { end("http", nil) },
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodHead, target.String(), nil)
	if err != nil {
		return r
	}
	resp, err := tr.RoundTrip(req)
	if resp != nil {
		resp.Body.Close()
	}
	mu.Lock()
	defer mu.Unlock()
	// Late dial callbacks may still arrive after a timeout.
	result := r
	result.Timings = map[string]int64{}
	for k, v := range r.Timings {
		result.Timings[k] = v
	}
	result.Stage = stage
	result.Duration = time.Since(start).Milliseconds()
	if err == nil {
		result.HTTP = resp.StatusCode
		result.Stage = "http"
		if resp.StatusCode < 400 {
			result.Status = "ok"
		} else if resp.StatusCode < 500 && resp.StatusCode != 407 && resp.StatusCode != 429 {
			result.Status = "warning"
		}
	}
	return result
}
