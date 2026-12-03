// SPDX-License-Identifier: Apache-2.0

package keybackend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveConfined_RefusesSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "keys")); err != nil {
		t.Skip("symlinks unsupported:", err)
	}
	if _, err := resolveConfined(root, "keys/master.key"); err == nil {
		t.Fatal("expected a symlinked key_source component to be refused")
	}
	if _, err := resolveConfined(root, "fresh/master.key"); err != nil {
		t.Fatalf("non-existent path should be allowed: %v", err)
	}
}
