package ssh

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lazy-ants/remote-manager/internal/config"
	"golang.org/x/crypto/ssh"
)

// fakeSudo does what sudo does with a password on a pipe: the prompt goes to stderr
// without a line break after it, and nothing is read when no password is needed.
const fakeSudo = `#!/bin/sh
prompt='[sudo] password for deploy: '
while :; do
	case "$1" in
	-S) shift ;;
	-p) prompt="$2"; shift 2 ;;
	*) break ;;
	esac
done
if [ -z "$FAKE_SUDO_NOPASSWD" ]; then
	printf '%s' "$prompt" >&2
	IFS= read -r password
	[ "$password" = "$FAKE_SUDO_PASSWORD" ] || { echo 'Sorry, try again.' >&2; exit 1; }
fi
exec "$@"
`

// sudoServer runs the commands it gets on this machine and returns a client for it. It uses the
// fake sudo, or the real one when REAL_SUDO_PASSWORD is the password of the current user.
func sudoServer(t *testing.T) (*SSHClient, config.ServerInstance) {
	t.Helper()
	password := os.Getenv("REAL_SUDO_PASSWORD")
	if password == "" {
		password = "s3cret"
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte(fakeSudo), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("FAKE_SUDO_PASSWORD", password)
	}
	addr, key := startServerWith(t, execForReal)
	c := clientFor(t, HostKeyOptions{KnownHostsPath: trustFile(t, addr, key)})
	t.Cleanup(func() { c.Close() })
	inst := instance(addr)
	inst.SudoPassword = password
	return c, inst
}

func execForReal(newCh ssh.NewChannel) {
	ch, reqs, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range reqs {
		req.Reply(req.Type == "exec", nil)
		if req.Type != "exec" {
			continue
		}
		var payload struct{ Command string }
		if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
			return
		}
		cmd := exec.Command("sh", "-c", payload.Command)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return
		}
		cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
		if err := cmd.Start(); err != nil {
			return
		}
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := ch.Read(buf)
				stdin.Write(buf[:n])
				if err != nil {
					stdin.Close()
					return
				}
			}
		}()
		cmd.Wait()
		status := binary.BigEndian.AppendUint32(nil, uint32(cmd.ProcessState.ExitCode()))
		ch.SendRequest("exit-status", false, status)
		return
	}
}

func TestSudoKeepsTheFirstLineOfTheOutput(t *testing.T) {
	c, inst := sudoServer(t)
	for command, want := range map[string]string{
		"echo one":                            "one",
		"echo one && echo two":                "one\ntwo",
		"echo '[sudo] password for x: y' two": "[sudo] password for x: y two",
	} {
		got, err := c.RunWithSudo(context.Background(), inst, command)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", command, got, err, want)
		}
	}
}

func TestSudoWithAWrongPasswordIsAnError(t *testing.T) {
	c, inst := sudoServer(t)
	inst.SudoPassword = "wrong"
	if got, err := c.RunWithSudo(context.Background(), inst, "echo one"); err == nil {
		t.Errorf("no error, output %q", got)
	}
}

func TestSudoCommandsMayHaveQuotes(t *testing.T) {
	c, inst := sudoServer(t)
	got, err := c.RunWithSudo(context.Background(), inst, `echo 'a;  b' && echo "it's"`)
	if want := "a;  b\nit's"; err != nil || got != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// Without a password prompt, as with NOPASSWD, sudo leaves the password on stdin.
func TestScriptNeverSeesThePassword(t *testing.T) {
	c, inst := sudoServer(t)
	for _, noPassword := range []string{"", "1"} {
		t.Setenv("FAKE_SUDO_NOPASSWD", noPassword)
		got, err := c.RunScriptWithSudo(context.Background(), inst, "echo 'one'\n(( 1 )) && echo two\n")
		if want := "one\ntwo"; err != nil || got != want {
			t.Errorf("NOPASSWD=%q: got %q, %v, want %q", noPassword, got, err, want)
		}
	}
}
