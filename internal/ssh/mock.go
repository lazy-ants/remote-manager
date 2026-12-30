package ssh

import (
	"context"

	"github.com/lazy-ants/remote-manager/internal/config"
)

// MockExecutor implements Executor for testing.
type MockExecutor struct {
	RunFunc               func(ctx context.Context, instance config.ServerInstance, command string) (string, error)
	RunWithSudoFunc       func(ctx context.Context, instance config.ServerInstance, command string) (string, error)
	RunScriptWithSudoFunc func(ctx context.Context, instance config.ServerInstance, script string) (string, error)
	Closed                bool
}

func (m *MockExecutor) Run(ctx context.Context, instance config.ServerInstance, command string) (string, error) {
	if m.RunFunc != nil {
		return m.RunFunc(ctx, instance, command)
	}
	return "", nil
}

func (m *MockExecutor) RunWithSudo(ctx context.Context, instance config.ServerInstance, command string) (string, error) {
	if m.RunWithSudoFunc != nil {
		return m.RunWithSudoFunc(ctx, instance, command)
	}
	return "", nil
}

func (m *MockExecutor) RunScriptWithSudo(ctx context.Context, instance config.ServerInstance, script string) (string, error) {
	if m.RunScriptWithSudoFunc != nil {
		return m.RunScriptWithSudoFunc(ctx, instance, script)
	}
	return "", nil
}

func (m *MockExecutor) Close() error {
	m.Closed = true
	return nil
}
