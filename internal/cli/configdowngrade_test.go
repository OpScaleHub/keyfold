// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpScaleHub/keyfold/internal/gitutil"
)

// A pushed commit must not downgrade protection the local config gives a
// path: re-listing a whole-file-encrypted path as a k8s manifest, with a
// plaintext allowlist covering its keys, used to make pre-push lint it as a
// manifest (and accept the allowlisted plaintext) instead of requiring the
// whole file to be encrypted.
const downgradedConfig = `patterns:
  - secrets/**
k8s_secret_paths:
  - secrets/db.yaml
k8s_plaintext_keys:
  secrets/db.yaml: [password]
`

const plaintextSecret = `apiVersion: v1
kind: Secret
metadata:
  name: db
  namespace: prod
stringData:
  password: hunter2
`

func commitDowngrade(t *testing.T, root string) string {
	t.Helper()
	if _, err := Init(InitOptions{Patterns: []string{"secrets/**"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitInitConfig(t, root)
	// The local (working-tree) config stays as Init wrote it; only the
	// committed revision carries the downgrade.
	local := runGit(t, root, "show", "HEAD:.keyfold.yml")
	writeRepoFile(t, root, ".keyfold.yml", local+strings.TrimPrefix(downgradedConfig, "patterns:\n  - secrets/**\n"))
	writeRepoFile(t, root, "secrets/db.yaml", plaintextSecret)
	runGit(t, root, "add", ".keyfold.yml", "secrets/db.yaml")
	runGit(t, root, "commit", "-q", "--no-verify", "-m", "downgrade")
	head := strings.TrimSpace(runGit(t, root, "rev-parse", "HEAD"))
	writeRepoFile(t, root, ".keyfold.yml", local)
	return head
}

func TestPrePushLocalConfigWinsOverCommittedDowngrade(t *testing.T) {
	root := newTestRepo(t)
	head := commitDowngrade(t, root)
	ctx, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	stdin := strings.NewReader(fmt.Sprintf("refs/heads/main %s refs/heads/main %s\n", head, gitutil.ZeroOID))
	err = ctx.HookPrePush(stdin)
	if err == nil || !strings.Contains(err.Error(), "secrets/db.yaml") {
		t.Fatalf("pre-push must refuse plaintext secrets/db.yaml despite the committed allowlist; got %v", err)
	}
}

func TestVerifyLocalConfigWinsOverCommittedDowngrade(t *testing.T) {
	root := newTestRepo(t)
	commitDowngrade(t, root)
	ctx, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	problems, err := ctx.Verify()
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	found := false
	for _, p := range problems {
		if strings.HasPrefix(p, "secrets/db.yaml") {
			found = true
		}
	}
	if !found {
		t.Fatalf("Verify must flag plaintext secrets/db.yaml; got %v", problems)
	}
}

// The local config lists a manifest with no plaintext allowlist; a commit
// widens the allowlist in its own config. verify must keep using the
// local allowlist.
func TestVerifyLocalAllowlistWinsOverCommittedWidening(t *testing.T) {
	root := newTestRepo(t)
	if _, err := Init(InitOptions{Patterns: []string{"other/**"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	initCfg, err := os.ReadFile(filepath.Join(root, ".keyfold.yml"))
	if err != nil {
		t.Fatal(err)
	}
	local := string(initCfg) + "k8s_secret_paths:\n  - k8s/db.yaml\n"
	writeRepoFile(t, root, ".keyfold.yml", local+"k8s_plaintext_keys:\n  k8s/db.yaml: [password]\n")
	writeRepoFile(t, root, "k8s/db.yaml", plaintextSecret)
	runGit(t, root, "add", ".keyfold.yml", ".gitignore", "k8s/db.yaml")
	runGit(t, root, "commit", "-q", "--no-verify", "-m", "widen allowlist")
	writeRepoFile(t, root, ".keyfold.yml", local)

	ctx, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	problems, err := ctx.Verify()
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(problems) == 0 {
		t.Fatalf("Verify must flag k8s/db.yaml#password: the local config does not allowlist it")
	}
}
