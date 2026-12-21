package ports

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"
)

func TestSelections(t *testing.T) {
	for _, s := range []string{"", "0", "-2", "65536", "1000-2", "1-9999999999", "3,"} {
		if _, err := Parse([]string{s}); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	p, err := Parse([]string{"1-3,2", "65535"})
	if err != nil || !slices.Equal(p, []int{1, 2, 3, 65535}) {
		t.Fatal(p, err)
	}
	l, err := parseListeners([]byte("p234\ncapp\nn*:3\nn[::1]:3\np345\ncdb\nn127.0.0.1:2\n"), []int{3})
	if err != nil || len(l) != 1 || l[0].PID != 234 {
		t.Fatal(l, err)
	}
}

func TestListenHelper(t *testing.T) {
	if os.Getenv("SITI_PORT_HELPER") != "1" {
		return
	}
	l, err := net.FileListener(os.NewFile(3, "listener"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("a"))
	time.Sleep(10 * time.Second)
}

func TestOnlyListenerStopped(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	f, err := l.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestListenHelper$")
	c.Env = append(os.Environ(), "SITI_PORT_HELPER=1")
	c.ExtraFiles = []*os.File{f}
	if err = c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	f.Close()
	l.Close()
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = conn.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	listeners, err := List(ctx, []int{port}, true)
	if err != nil || len(listeners) != 1 || listeners[0].PID != c.Process.Pid {
		t.Fatalf("expected only server %d: %+v %v", c.Process.Pid, listeners, err)
	}
	stale := listeners[0]
	stale.start = "changed"
	if stale.signal(ctx, syscall.SIGTERM) == nil {
		t.Fatal("stale owner accepted")
	}
	if err := listeners[0].Stop(ctx, false); err != nil {
		t.Fatal(err)
	}
	after, err := List(ctx, []int{port}, false)
	if err != nil || len(after) > 0 {
		t.Fatal(after, err)
	}
}
