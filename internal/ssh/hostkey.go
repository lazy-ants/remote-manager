package ssh

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostKeyOptions controls how the host keys of remote servers are verified.
type HostKeyOptions struct {
	// Insecure turns verification off. A network attacker can then impersonate any server.
	Insecure bool
	// KnownHostsPath is the known_hosts file to check against. When empty,
	// $SSH_KNOWN_HOSTS is used, then ~/.ssh/known_hosts.
	KnownHostsPath string
}

// path resolves the known_hosts file location.
func (o HostKeyOptions) path() (string, error) {
	if o.KnownHostsPath != "" {
		return o.KnownHostsPath, nil
	}
	if p := os.Getenv("SSH_KNOWN_HOSTS"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home dir: %w", err)
	}
	return filepath.Join(home, ".ssh", "known_hosts"), nil
}

// callback builds the ssh host key callback for these options.
func (o HostKeyOptions) callback() (ssh.HostKeyCallback, error) {
	if o.Insecure {
		return ssh.InsecureIgnoreHostKey(), nil
	}
	path, err := o.path()
	if err != nil {
		return nil, err
	}
	cb, err := knownhosts.New(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("known_hosts file %s not found: connect to each server once with ssh to trust its key, "+
				"or pass --insecure-skip-host-key-check to disable verification", path)
		}
		return nil, fmt.Errorf("reading known_hosts file %s: %w", path, err)
	}
	return cb, nil
}

// explainHostKeyError adds an actionable hint to host key verification failures
// and returns any other error unchanged.
func explainHostKeyError(err error) error {
	var keyErr *knownhosts.KeyError
	if !errors.As(err, &keyErr) {
		return err
	}
	if len(keyErr.Want) == 0 {
		return fmt.Errorf("%w (the host key is not in known_hosts: connect once with ssh to trust it, "+
			"or pass --insecure-skip-host-key-check)", err)
	}
	return fmt.Errorf("%w (the host key has CHANGED since it was recorded in known_hosts: "+
		"this may be a man-in-the-middle attack, or the server was reinstalled)", err)
}
