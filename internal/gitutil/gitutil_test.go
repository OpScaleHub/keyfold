// SPDX-License-Identifier: Apache-2.0

package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A path is a literal name, not a pathspec: "a*" must not report the mode
// of an executable "a!" that the glob also matches (and that sorts first).
func TestStagedModeTreatsPathLiterally(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a!"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a*"), []byte("y"), 0o644); err != nil {
		t.Skipf("filesystem refuses '*' in names: %v", err)
	}
	git("add", "--", "a!")
	git("--literal-pathspecs", "add", "--", "a*")
	mode, err := StagedMode(root, "a*")
	if err != nil {
		t.Fatal(err)
	}
	if mode != "100644" {
		t.Fatalf("StagedMode(a*) = %q, want 100644 (must not match a!)", mode)
	}
}
