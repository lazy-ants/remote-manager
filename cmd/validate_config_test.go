package cmd

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lazy-ants/remote-manager/internal/config"
	"github.com/lazy-ants/remote-manager/internal/ssh"
)

func TestValidateInstance(t *testing.T) {
	type answer struct {
		out string
		err error
	}
	denied := errors.New("denied")

	tests := []struct {
		name         string
		login, sudo  answer
		sudoPassword string
		want         []string
	}{
		{"login and sudo", answer{out: "deploy"}, answer{out: "root"}, "pw", []string{"srv", "yes", "yes"}},
		{"sudo refused", answer{out: "deploy"}, answer{err: denied}, "pw", []string{"srv", "yes", "no"}},
		{"no sudo password", answer{out: "deploy"}, answer{out: "root"}, "", []string{"srv", "yes", "n/a"}},
		{"login refused", answer{err: denied}, answer{out: "root"}, "pw", []string{"srv", "no", "n/a"}},
		{"empty answer", answer{}, answer{out: "root"}, "pw", []string{"srv", "no", "n/a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &ssh.MockExecutor{
				RunFunc: func(context.Context, config.ServerInstance, string) (string, error) {
					return tt.login.out, tt.login.err
				},
				RunWithSudoFunc: func(context.Context, config.ServerInstance, string) (string, error) {
					return tt.sudo.out, tt.sudo.err
				},
			}
			got := validateInstance(mock, config.ServerInstance{Name: "srv", SudoPassword: tt.sudoPassword}, time.Second)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateInstanceGivesUpAfterTheTimeout(t *testing.T) {
	mock := &ssh.MockExecutor{
		RunFunc: func(ctx context.Context, _ config.ServerInstance, _ string) (string, error) {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(5 * time.Second):
				return "deploy", nil
			}
		},
	}
	got := validateInstance(mock, config.ServerInstance{Name: "srv"}, 20*time.Millisecond)
	if want := []string{"srv", "no", "n/a"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
