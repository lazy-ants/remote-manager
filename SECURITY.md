# Security policy

Remote Manager runs commands on remote servers over SSH, so please treat security reports seriously.

## Supported versions

Only the latest release and the current `master` branch receive fixes.

## Reporting a vulnerability

Please do not open a public issue for a security problem.

- Use GitHub's private reporting: [Report a vulnerability](https://github.com/lazy-ants/remote-manager/security/advisories/new).
- Or write to [hello@lazy-ants.de](mailto:hello@lazy-ants.de) with the subject "remote-manager security".

Include the version, what you did, what you expected and what happened. We aim to acknowledge a report
within a few working days and will keep you updated until it is fixed.

## Known limitations

- **SSH host keys are not verified.** Connections currently accept any host key, so a network attacker
  who can intercept traffic could impersonate a server. Use the tool only on networks you trust until
  verification against `known_hosts` is added.
- Authentication uses your SSH agent and private keys. The tool does not store credentials itself, but
  the commands it runs and their output are printed to your terminal.
