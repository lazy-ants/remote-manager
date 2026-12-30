package ssh

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/lazy-ants/remote-manager/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Executor defines the interface for running commands on remote servers.
type Executor interface {
	Run(ctx context.Context, instance config.ServerInstance, command string) (string, error)
	RunWithSudo(ctx context.Context, instance config.ServerInstance, command string) (string, error)
	RunScriptWithSudo(ctx context.Context, instance config.ServerInstance, script string) (string, error)
	Close() error
}

// SSHClient implements Executor using native Go SSH.
type SSHClient struct {
	mu          sync.Mutex
	clients     map[string]*ssh.Client
	signers     []ssh.Signer
	hostKeyFunc ssh.HostKeyCallback
}

// NewSSHClient creates a new SSH client with key loading from SSH agent and PPK_NAMES.
// Server host keys are verified against known_hosts unless hostKeys.Insecure is set.
func NewSSHClient(hostKeys HostKeyOptions) (*SSHClient, error) {
	hostKeyFunc, err := hostKeys.callback()
	if err != nil {
		return nil, err
	}
	c := &SSHClient{
		clients:     make(map[string]*ssh.Client),
		hostKeyFunc: hostKeyFunc,
	}

	// Try SSH agent first (handles passphrase-protected keys that are already unlocked)
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		conn, err := net.Dial("unix", sock)
		if err == nil {
			agentClient := agent.NewClient(conn)
			agentSigners, err := agentClient.Signers()
			if err == nil {
				c.signers = append(c.signers, agentSigners...)
			}
		}
	}

	// Load unprotected keys from PPK_NAMES env var (skip passphrase-protected keys
	// since the agent should already have them)
	if ppkNames := os.Getenv("PPK_NAMES"); ppkNames != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("getting home dir: %w", err)
		}
		for _, name := range strings.Split(ppkNames, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			keyPath := filepath.Join(home, ".ssh", name)
			signer, err := loadKey(keyPath)
			if err != nil {
				// Skip passphrase-protected keys — the agent should provide them
				continue
			}
			c.signers = append(c.signers, signer)
		}
	}

	if len(c.signers) == 0 {
		return nil, fmt.Errorf("no SSH keys available: set PPK_NAMES or start ssh-agent with loaded keys")
	}

	return c, nil
}

func loadKey(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(data)
}

// getClient returns a live connection to the instance, reusing a cached one when
// it still answers. The lock only guards the cache: network calls happen outside
// it, so a server that does not respond cannot hold up the others.
func (c *SSHClient) getClient(ctx context.Context, instance config.ServerInstance) (*ssh.Client, error) {
	key := instance.ConnectionString

	c.mu.Lock()
	cached := c.clients[key]
	c.mu.Unlock()

	if cached != nil {
		if isAlive(ctx, cached) {
			return cached, nil
		}
		c.drop(key, cached)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	user, host, port, err := config.ParseConnectionString(instance.ConnectionString)
	if err != nil {
		return nil, &AuthError{Host: instance.Name, Err: err}
	}

	sshConfig := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(c.signers...),
		},
		HostKeyCallback: c.hostKeyFunc,
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	client, err := dial(ctx, addr, sshConfig)
	if err != nil {
		return nil, &ConnError{Host: instance.Name, Addr: addr, Err: explainHostKeyError(err)}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if other := c.clients[key]; other != nil {
		// Another instance with the same connection string connected meanwhile.
		client.Close()
		return other, nil
	}
	c.clients[key] = client
	return client, nil
}

// drop closes a connection and forgets it, unless it was already replaced.
func (c *SSHClient) drop(key string, client *ssh.Client) {
	c.mu.Lock()
	if c.clients[key] == client {
		delete(c.clients, key)
	}
	c.mu.Unlock()
	client.Close()
}

// isAlive reports whether the server answers a keepalive before ctx ends.
func isAlive(ctx context.Context, client *ssh.Client) bool {
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
	return err == nil
}

// dial is ssh.Dial bounded by ctx, the handshake included: a host that accepts the
// TCP connection and then stays silent would otherwise block forever.
func dial(ctx context.Context, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}

	stop := context.AfterFunc(ctx, func() { conn.Close() })
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if !stop() && err == nil {
		sshConn.Close()
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return ssh.NewClient(sshConn, chans, reqs), nil
}

func (c *SSHClient) runSession(ctx context.Context, instance config.ServerInstance, command string, stdin string) (string, error) {
	client, err := c.getClient(ctx, instance)
	if err != nil {
		return "", err
	}

	session, err := client.NewSession()
	if err != nil {
		// Connection may have gone stale between getClient and NewSession
		c.drop(instance.ConnectionString, client)
		return "", &ConnError{Host: instance.Name, Err: err}
	}
	defer session.Close()

	if stdin != "" {
		session.Stdin = strings.NewReader(stdin)
	}

	// Use context for timeout
	done := make(chan struct{})
	var output []byte
	var runErr error

	go func() {
		output, runErr = session.CombinedOutput(command)
		close(done)
	}()

	select {
	case <-ctx.Done():
		session.Signal(ssh.SIGKILL)
		return "", ctx.Err()
	case <-done:
		if runErr != nil {
			return strings.TrimSpace(string(output)), &CmdError{
				Host:    instance.Name,
				Command: command,
				Output:  string(output),
				Err:     runErr,
			}
		}
		return strings.TrimSpace(string(output)), nil
	}
}

func (c *SSHClient) Run(ctx context.Context, instance config.ServerInstance, command string) (string, error) {
	return c.runSession(ctx, instance, command, "")
}

// sudo reads the password from stdin and prints no prompt. A prompt has no line break after it, so
// the first line of the command's output would be glued to it.
const sudo = "sudo -S -p ''"

// quote makes s a single word of a POSIX shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (c *SSHClient) RunWithSudo(ctx context.Context, instance config.ServerInstance, command string) (string, error) {
	if instance.SudoPassword == "" {
		return "", fmt.Errorf("%s needs sudo password", instance.Name)
	}

	var sudoCmd string
	if strings.ContainsAny(command, "&|;") {
		sudoCmd = fmt.Sprintf("%s sh -c %s", sudo, quote(command))
	} else {
		sudoCmd = fmt.Sprintf("%s %s", sudo, command)
	}

	stdin := instance.SudoPassword + "\n"
	return c.runSession(ctx, instance, sudoCmd, stdin)
}

// RunScriptWithSudo runs a bash script as root. The script is an argument and not the input of bash:
// sudo leaves the password on stdin when it does not need it, as with NOPASSWD, and bash would run
// the password as a command and print it in the error.
func (c *SSHClient) RunScriptWithSudo(ctx context.Context, instance config.ServerInstance, script string) (string, error) {
	if instance.SudoPassword == "" {
		return "", fmt.Errorf("%s needs sudo password", instance.Name)
	}
	return c.runSession(ctx, instance, sudo+" bash -c "+quote(script), instance.SudoPassword+"\n")
}

func (c *SSHClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var lastErr error
	for key, client := range c.clients {
		if err := client.Close(); err != nil {
			lastErr = err
		}
		delete(c.clients, key)
	}
	return lastErr
}
