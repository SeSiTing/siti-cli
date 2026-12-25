package tunnel

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestSelectRoute(t *testing.T) {
	for _, tc := range []struct {
		vpn, ts int
		want    string
	}{
		{50, 39, Tailscale}, {50, 40, Feilian}, {30, 200, Feilian}, {-1, 100, Tailscale}, {40, -1, Feilian}, {-1, -1, ""},
	} {
		r, err := selectWith(t.Context(), "auto", false, func(_ context.Context, host string) time.Duration {
			ms := tc.vpn
			if host == Tailscale {
				ms = tc.ts
			}
			return time.Duration(ms) * time.Millisecond
		})
		if r.Target != tc.want || (err != nil) != (tc.want == "") || len(r.Latency) != 2 {
			t.Errorf("%+v: %+v %v", tc, r, err)
		}
	}
	for via, want := range map[string]string{"tailscale": Tailscale, "feilian": Feilian, "bad": ""} {
		r, err := selectWith(t.Context(), via, false, nil)
		if r.Target != want || (err != nil) != (want == "") {
			t.Fatalf("%s: %+v %v", via, r, err)
		}
	}
}

func TestSSHBanner(t *testing.T) {
	for _, line := range []string{"SSH-2.0-OpenSSH\r\n", "HTTP/1.1 200 OK\r\n"} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer l.Close()
			c, e := l.Accept()
			if e == nil {
				defer c.Close()
				_, _ = c.Write([]byte(line))
			}
		}()
		if ok := banner(t.Context(), l.Addr().String()) >= 0; ok != (line[0] == 'S') {
			t.Fatalf("banner %q accepted=%v", line, ok)
		}
	}
}
