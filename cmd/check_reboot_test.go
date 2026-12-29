package cmd

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInterpretRebootCheck(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"yes", "yes"},
		{"no\n", "no"},
		{"Welcome to web1\nyes", "yes"},
		{"", "unknown"},
		{"This account is currently not available.", "unknown"},
	}

	for _, tt := range tests {
		got := interpretRebootCheck(tt.input)
		if got != tt.want {
			t.Errorf("interpretRebootCheck(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestRebootCheckCommandSucceedsEitherWay(t *testing.T) {
	for path, want := range map[string]string{
		t.TempDir():                           "yes",
		filepath.Join(t.TempDir(), "missing"): "no",
	} {
		command := strings.ReplaceAll(rebootCheckCommand, "/var/run/reboot-required", path)
		out, err := exec.Command("sh", "-c", command).CombinedOutput()
		if err != nil {
			t.Fatalf("%q failed: %v", command, err)
		}
		if got := interpretRebootCheck(string(out)); got != want {
			t.Errorf("%q gave %q, want %q", command, got, want)
		}
	}
}
