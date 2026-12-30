package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lazy-ants/remote-manager/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// startServer runs a throwaway SSH server that accepts any public key, answers every
// command with "ok" and returns its address and host public key.
func startServer(t *testing.T) (string, ssh.PublicKey) {
	t.Helper()
	return startServerWith(t, answerExec)
}

// startServerWith is startServer with another answer to the channels a client opens.
func startServerWith(t *testing.T, answer func(ssh.NewChannel)) (string, ssh.PublicKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return &ssh.Permissions{}, nil },
	}
	cfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					go answer(ch)
				}
			}()
		}
	}()
	return ln.Addr().String(), hostSigner.PublicKey()
}

func answerExec(newCh ssh.NewChannel) {
	ch, reqs, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range reqs {
		req.Reply(req.Type == "exec", nil)
		if req.Type == "exec" {
			ch.Write([]byte("ok\n"))
			ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
			return
		}
	}
}

func clientFor(t *testing.T, opts HostKeyOptions) *SSHClient {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cb, err := opts.callback()
	if err != nil {
		t.Fatal(err)
	}
	return &SSHClient{clients: map[string]*ssh.Client{}, signers: []ssh.Signer{signer}, hostKeyFunc: cb}
}

func trustFile(t *testing.T, addr string, key ssh.PublicKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(addr)}, key) + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func instance(addr string) config.ServerInstance {
	return config.ServerInstance{Name: "test", ConnectionString: fmt.Sprintf("deploy@%s", addr)}
}

func TestConnectsToATrustedServer(t *testing.T) {
	addr, key := startServer(t)
	c := clientFor(t, HostKeyOptions{KnownHostsPath: trustFile(t, addr, key)})
	defer c.Close()
	if _, err := c.getClient(context.Background(), instance(addr)); err != nil {
		t.Fatalf("trusted server refused: %v", err)
	}
}

func TestRefusesAnUnknownServer(t *testing.T) {
	addr, _ := startServer(t)
	other, otherKey := startServer(t) // a different server's key is on file, not this one's
	c := clientFor(t, HostKeyOptions{KnownHostsPath: trustFile(t, other, otherKey)})
	defer c.Close()
	_, err := c.getClient(context.Background(), instance(addr))
	if err == nil || !strings.Contains(err.Error(), "not in known_hosts") {
		t.Fatalf("want an unknown-host refusal, got %v", err)
	}
}

func TestRefusesAServerWhoseKeyChanged(t *testing.T) {
	addr, _ := startServer(t)
	_, staleKey := startServer(t) // known_hosts holds an old key for this address
	c := clientFor(t, HostKeyOptions{KnownHostsPath: trustFile(t, addr, staleKey)})
	defer c.Close()
	_, err := c.getClient(context.Background(), instance(addr))
	if err == nil || !strings.Contains(err.Error(), "CHANGED") {
		t.Fatalf("want a changed-key refusal, got %v", err)
	}
}

func TestInsecureOptOutStillConnects(t *testing.T) {
	addr, _ := startServer(t)
	c := clientFor(t, HostKeyOptions{Insecure: true})
	defer c.Close()
	if _, err := c.getClient(context.Background(), instance(addr)); err != nil {
		t.Fatalf("insecure mode should connect: %v", err)
	}
}
