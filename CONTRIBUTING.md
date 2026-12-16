# Contributing

Thanks for helping to improve Remote Manager.

## Getting started

1. Install the Go version listed in `go.mod`.
2. Fork the repository and create a branch from `master`.
3. Build and run the checks:

```bash
make build   # builds the remote-manager binary
make test    # go test ./...
make lint    # golangci-lint run
```

## Guidelines

- Keep changes focused: one fix or feature per pull request.
- Add or update tests for changed behaviour. The SSH layer has a mock executor in `internal/ssh`, so
  commands can be tested without a real server.
- Run `gofmt` and make sure `make test` passes before you open the pull request.
- Use short, imperative commit messages, for example `fix(runner): stop on the first failed host`.

## Reporting problems

Open an [issue](https://github.com/lazy-ants/remote-manager/issues) for bugs and ideas. For security
problems, follow [SECURITY.md](SECURITY.md) instead.
