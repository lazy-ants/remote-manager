package ssh

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/lazy-ants/remote-manager/internal/config"
)

// startSilentServer accepts TCP connections and never says a word.
func startSilentServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan net.Conn, 10)
	t.Cleanup(func() {
		ln.Close()
		for conn := range accepted {
			conn.Close()
		}
	})
	go func() {
		defer close(accepted)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- conn
		}
	}()
	return ln.Addr().String()
}

type outcome struct {
	out string
	err error
}

func runAsync(ctx context.Context, c *SSHClient, inst config.ServerInstance) <-chan outcome {
	done := make(chan outcome, 1)
	go func() {
		out, err := c.Run(ctx, inst, "whoami")
		done <- outcome{out, err}
	}()
	return done
}

func await(t *testing.T, what string, done <-chan outcome) outcome {
	t.Helper()
	select {
	case o := <-done:
		return o
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: no result after 5s", what)
		return outcome{}
	}
}

func TestSilentServerIsGivenUpAtTheDeadline(t *testing.T) {
	c := clientFor(t, HostKeyOptions{Insecure: true})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	o := await(t, "silent server", runAsync(ctx, c, instance(startSilentServer(t))))
	if !errors.Is(o.err, context.DeadlineExceeded) {
		t.Fatalf("want a deadline error, got %v", o.err)
	}
}

func TestSilentServerDoesNotHoldUpTheOthers(t *testing.T) {
	c := clientFor(t, HostKeyOptions{Insecure: true})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	silent := runAsync(ctx, c, instance(startSilentServer(t)))
	time.Sleep(50 * time.Millisecond) // let the first connection attempt start

	addr, _ := startServer(t)
	if o := await(t, "healthy server", runAsync(ctx, c, instance(addr))); o.err != nil || o.out != "ok" {
		t.Fatalf("got %q, %v", o.out, o.err)
	}

	cancel()
	await(t, "silent server", silent)
}

func TestConnectionIsReusedAndReplacedWhenDead(t *testing.T) {
	addr, _ := startServer(t)
	c := clientFor(t, HostKeyOptions{Insecure: true})
	defer c.Close()
	ctx := context.Background()

	first, err := c.getClient(ctx, instance(addr))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := c.getClient(ctx, instance(addr)); err != nil || again != first {
		t.Fatalf("live connection was not reused: %v", err)
	}

	first.Close()
	if fresh, err := c.getClient(ctx, instance(addr)); err != nil || fresh == first {
		t.Fatalf("dead connection was not replaced: %v", err)
	}
}
