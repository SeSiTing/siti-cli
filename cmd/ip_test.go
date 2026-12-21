package cmd

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestIPValidation(t *testing.T) {
	var addresses []net.Addr
	for _, address := range []string{"127.0.0.1/32", "fe80::1/128", "10.123.0.1/32", "10.123.0.1/32", "2001:db8::1/128"} {
		_, p, err := net.ParseCIDR(address)
		if err != nil {
			t.Fatal(err)
		}
		addresses = append(addresses, p)
	}
	if got := localIPs(addresses); !slices.Equal(got, []string{"10.123.0.1", "2001:db8::1"}) {
		t.Fatal(got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			http.Error(w, "203.0.113.4", http.StatusTooManyRequests)
		case "/bad":
			w.Write([]byte("blocked"))
		case "/private":
			w.Write([]byte("192.168.1.1"))
		case "/long":
			w.Write([]byte("203.0.113.4" + strings.Repeat(" ", 70)))
		default:
			w.Write([]byte("2001:db8::42\n"))
		}
	}))
	defer srv.Close()
	bad := []string{srv.URL + "/error", srv.URL + "/bad", srv.URL + "/private", srv.URL + "/long"}
	if got := lookupPublicIP(context.Background(), srv.Client(), bad); got != "" {
		t.Fatal(got)
	}
	if got := lookupPublicIP(context.Background(), srv.Client(), append(bad, srv.URL)); got != "2001:db8::42" {
		t.Fatal(got)
	}
}
