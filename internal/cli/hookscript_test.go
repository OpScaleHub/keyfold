// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A hook whose git-keyfold binary is missing must still block (fail
// closed), and must say what to do about it (#176).
func TestHookScriptMissingBinaryFailsClosedWithMessage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh hook script")
	}
	dir := t.TempDir()
	hook := filepath.Join(dir, "pre-commit")
	if err := os.WriteFile(hook, []byte(shHookScript("pre-commit")), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", hook)
	// A PATH that has sh's basics but no git-keyfold.
	cmd.Env = []string{"PATH=" + dir}
	out, err := cmd.CombinedOutput()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 1 {
		t.Fatalf("want exit 1, got %v; output: %s", err, out)
	}
	for _, want := range []string{"git-keyfold is not installed", "KEYFOLD_SKIP_HOOKS=1"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output missing %q: %s", want, out)
		}
	}
}

func TestHookScriptSkipStillWorks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh hook script")
	}
	dir := t.TempDir()
	hook := filepath.Join(dir, "pre-push")
	if err := os.WriteFile(hook, []byte(shHookScript("pre-push")), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", hook)
	cmd.Env = []string{"PATH=" + dir, "KEYFOLD_SKIP_HOOKS=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("skip should exit 0: %v %s", err, out)
	}
}

func TestPowerShellHookScriptChecksBinary(t *testing.T) {
	s := psHookScript("pre-commit")
	if !strings.Contains(s, "Get-Command git-keyfold") || !strings.Contains(s, "exit 1") {
		t.Fatalf("ps hook lacks the missing-binary check:\n%s", s)
	}
}
