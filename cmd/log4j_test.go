package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lazy-ants/remote-manager/internal/runner"
)

func TestLog4jCommandFindsCoreJars(t *testing.T) {
	root := t.TempDir()
	jar := filepath.Join(root, "opt", "app", "lib", "log4j-core-2.14.1.jar")
	for _, path := range []string{
		jar,
		filepath.Join(root, "opt", "app", "lib", "log4j-api-2.14.1.jar"),
		filepath.Join(root, "proc", "log4j-core-1.jar"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	command := strings.Replace(log4jCommand, "find / -path /proc", "find "+root+" -path "+root+"/proc", 1)
	// The same wrapping a sudo command gets on the server.
	out, err := exec.Command("sh", "-c", "sh -c '"+command+"'").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != jar {
		t.Errorf("got %q, want %q", got, jar)
	}
}

func TestExplainNoLog4j(t *testing.T) {
	got := explainNoLog4j([]runner.Result{{Name: "a"}, {Name: "b", Value: "/opt/log4j-core-2.14.1.jar"}})
	if got[0].Value != "no log4j-core jar found" || got[1].Value != "/opt/log4j-core-2.14.1.jar" {
		t.Errorf("unexpected values: %+v", got)
	}
}
