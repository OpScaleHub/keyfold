// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"

	"github.com/OpScaleHub/keyfold/internal/config"
	"github.com/OpScaleHub/keyfold/internal/gitutil"
)

// Verify checks that every config-matched file and every k8s_secret_paths
// manifest, as committed at HEAD, is genuinely and authentically
// encrypted. It never looks at the working tree or index — only at what
// HEAD actually contains — because a plaintext working copy is expected
// while unlocked, and staged-but-uncommitted state (a staged deletion, a
// dirty .repo-enc.yml edit) must not be able to hide what's really in
// history. See VerifyAtRevision for exactly what "genuinely encrypted"
// means and why it needs the key.
//
// The returned slice describes every problem found; a non-empty result
// means history has leaked a secret (or the raw file-backend key) and
// `verify` should exit non-zero.
func (c *Context) Verify() ([]string, error) {
	return c.VerifyAtRevision("HEAD")
}

// VerifyAtRevision is Verify, generalized to any revision. It loads
// .repo-enc.yml as committed *at rev* (not off disk), so a dirty or
// stale working-tree config can't change what gets enforced, and it
// authenticates every matched blob with c.openFile / crypto.Open — not the old
// magic-prefix-only IsEnvelope check, which accepted any four bytes
// "RENC" followed by garbage (corrupted ciphertext, or literally
// handwritten fake plaintext) as proof of encryption. Authenticating
// requires the key; if it's unavailable, this fails closed (an error,
// not a false "OK") rather than silently skipping the one check that
// proves anything.
func (c *Context) VerifyAtRevision(rev string) ([]string, error) {
	cfg, err := configAtRevision(c.RepoRoot, rev)
	if err != nil {
		if !gitutil.IsMissingPath(err) {
			return nil, err
		}
		// No repo config at this revision (a commit before `init`, or
		// one that deleted it): enforce the local config, if any.
		if c.Config == nil {
			return nil, nil
		}
		cfg = c.Config
	}
	key, err := c.Key()
	if err != nil {
		return nil, fmt.Errorf("verify: %w (proving encryption requires the key; verify fails closed rather than skipping the check)", err)
	}

	paths, err := matchedPathsAtRevision(c.RepoRoot, rev, cfg)
	if err != nil {
		return nil, err
	}
	// Also enforce the local config: a revision whose committed config was
	// deleted or narrowed must not exempt the paths it stopped listing.
	if c.Config != nil {
		extra, err := matchedPathsAtRevision(c.RepoRoot, rev, c.Config)
		if err != nil {
			return nil, err
		}
		for _, p := range extra {
			if !containsString(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	var problems []string
	for _, p := range paths {
		data, err := gitutil.ReadAtRev(c.RepoRoot, rev, p)
		if err != nil {
			if gitutil.IsMissingPath(err) {
				continue
			}
			return problems, err
		}
		if _, err := c.openFile(data, key, p); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", p, err))
		}
	}

	// The raw file-backend key must never be committed, regardless of
	// whether it happens to also match `patterns` — it's checked
	// independently of Config.Matches.
	seenKey := map[string]bool{}
	for _, cc := range []*config.Config{cfg, c.Config} {
		if cc == nil || cc.KeyBackend != "file" || seenKey[cc.KeySource] {
			continue
		}
		seenKey[cc.KeySource] = true
		if _, err := gitutil.ReadAtRev(c.RepoRoot, rev, cc.KeySource); err == nil {
			problems = append(problems, cc.KeySource+": raw file-backend key must never be committed")
		} else if !gitutil.IsMissingPath(err) {
			return problems, err
		}
	}

	// k8s_secret_paths manifests are a separate, independent policy from
	// Patterns/Exclude — they must be enforced here too, not just when a
	// repo also happens to list them under whole-file `patterns`.
	// The local config's manifests and allowlists win: a revision cannot
	// widen the plaintext allowlist for a path the local config lists.
	k8sAllow := map[string][]string{}
	var k8sPaths []string
	for _, cc := range []*config.Config{c.Config, cfg} {
		if cc == nil {
			continue
		}
		for _, kp := range cc.K8sSecretPaths {
			if _, ok := k8sAllow[kp]; ok {
				continue
			}
			k8sAllow[kp] = cc.K8sPlaintextKeys[kp]
			k8sPaths = append(k8sPaths, kp)
		}
	}
	for _, kp := range k8sPaths {
		data, err := gitutil.ReadAtRev(c.RepoRoot, rev, kp)
		if err != nil {
			if gitutil.IsMissingPath(err) {
				continue
			}
			return problems, err
		}
		leaks, err := lintK8sManifest(data, kp, key, k8sAllow[kp])
		if err != nil {
			return problems, fmt.Errorf("verify %s: %w", kp, err)
		}
		problems = append(problems, leaks...)
	}

	return problems, nil
}

// configAtRevision loads the repo config as committed at rev (merged with
// the machine-local global config, same as Load), instead of off disk. It
// looks for .keyfold.yml, then the pre-rename .repo-enc.yml; a revision
// with neither returns the missing-path error from the last lookup.
func configAtRevision(repoRoot, rev string) (*config.Config, error) {
	var lastErr error
	for _, name := range []string{config.FileName, config.LegacyFileName} {
		data, err := gitutil.ReadAtRev(repoRoot, rev, name)
		if err != nil {
			lastErr = err
			if gitutil.IsMissingPath(err) {
				continue
			}
			return nil, err
		}
		repo, err := config.ParseBytes(data)
		if err != nil {
			return nil, fmt.Errorf("%s at %s: %w", name, rev, err)
		}
		return config.MergeGlobalFor(name, repo)
	}
	return nil, lastErr
}

// matchedPathsAtRevision lists every path in the tree committed at rev
// that cfg's patterns/exclude match — the revision-pinned equivalent of
// MatchedFiles, which reflects the working tree/index instead.
func matchedPathsAtRevision(repoRoot, rev string, cfg *config.Config) ([]string, error) {
	all, err := gitutil.LsTree(repoRoot, rev)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range all {
		ok, err := cfg.Matches(f)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, f)
		}
	}
	return out, nil
}

// containsString reports whether s is present in list.
func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
