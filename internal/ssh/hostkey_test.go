package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func newKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// knownHostsFile writes a known_hosts file trusting key for host:22.
func knownHostsFile(t *testing.T, host string, key ssh.PublicKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{host + ":22"}, key) + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

var addr = &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 22}

func TestKnownHostAndKeyIsAccepted(t *testing.T) {
	key := newKey(t)
	cb, err := HostKeyOptions{KnownHostsPath: knownHostsFile(t, "web1.example.com", key)}.callback()
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("web1.example.com:22", addr, key); err != nil {
		t.Fatalf("trusted key rejected: %v", err)
	}
}

func TestUnknownHostIsRejectedWithAHint(t *testing.T) {
	cb, err := HostKeyOptions{KnownHostsPath: knownHostsFile(t, "web1.example.com", newKey(t))}.callback()
	if err != nil {
		t.Fatal(err)
	}
	err = explainHostKeyError(cb("other.example.com:22", addr, newKey(t)))
	if err == nil || !strings.Contains(err.Error(), "not in known_hosts") {
		t.Fatalf("want an unknown-host hint, got %v", err)
	}
}

func TestChangedKeyIsRejectedAndFlagged(t *testing.T) {
	cb, err := HostKeyOptions{KnownHostsPath: knownHostsFile(t, "web1.example.com", newKey(t))}.callback()
	if err != nil {
		t.Fatal(err)
	}
	err = explainHostKeyError(cb("web1.example.com:22", addr, newKey(t)))
	if err == nil || !strings.Contains(err.Error(), "CHANGED") {
		t.Fatalf("want a changed-key warning, got %v", err)
	}
	if !strings.Contains(err.Error(), "man-in-the-middle") {
		t.Fatal("warning should mention a possible man-in-the-middle attack")
	}
}

func TestInsecureModeAcceptsAnyKeyWithoutAFile(t *testing.T) {
	cb, err := HostKeyOptions{Insecure: true, KnownHostsPath: filepath.Join(t.TempDir(), "missing")}.callback()
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("anything.example.com:22", addr, newKey(t)); err != nil {
		t.Fatalf("insecure mode must accept every key: %v", err)
	}
}

func TestMissingKnownHostsFileExplainsHowToProceed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope")
	_, err := HostKeyOptions{KnownHostsPath: path}.callback()
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "--insecure-skip-host-key-check") {
		t.Fatalf("want a message naming the file and the opt-out flag, got %v", err)
	}
}

func TestPathResolutionPrefersFlagThenEnvThenHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_KNOWN_HOSTS", "")
	got, err := HostKeyOptions{}.path()
	if err != nil || got != filepath.Join(home, ".ssh", "known_hosts") {
		t.Fatalf("default path = %q, %v", got, err)
	}
	t.Setenv("SSH_KNOWN_HOSTS", "/env/known_hosts")
	if got, _ := (HostKeyOptions{}).path(); got != "/env/known_hosts" {
		t.Fatalf("env path = %q", got)
	}
	if got, _ := (HostKeyOptions{KnownHostsPath: "/flag/known_hosts"}).path(); got != "/flag/known_hosts" {
		t.Fatalf("flag path = %q", got)
	}
}

func TestOtherErrorsPassThroughUnchanged(t *testing.T) {
	in := os.ErrDeadlineExceeded
	if got := explainHostKeyError(in); got != in {
		t.Fatalf("unrelated error was rewritten: %v", got)
	}
}
