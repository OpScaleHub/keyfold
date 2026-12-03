// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/OpScaleHub/keyfold/crypto"
	"github.com/OpScaleHub/keyfold/internal/config"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"github.com/OpScaleHub/keyfold/internal/keyring"
)

// RecipientDrift compares the keyring selection (config `recipients:`)
// with gpg_recipients, the record of who the key is wrapped to.
type RecipientDrift struct {
	Keyring  string
	Selected []string // what the keyring selects
	Add      []string // selected, but the key is not wrapped to them
	Remove   []string // the key is wrapped to them, but not selected
}

// InSync reports whether the key matches the keyring.
func (d *RecipientDrift) InSync() bool { return len(d.Add) == 0 && len(d.Remove) == 0 }

// errKeyringIsSource is returned by adduser/removeuser when the keyring
// owns the recipient list.
func (c *Context) errKeyringIsSource(cmd string) error {
	return fmt.Errorf("%s: this repository takes its recipients from %s (recipients: in %s) -- edit that keyring, then run `git keyfold sync-recipients`", cmd, c.Config.Recipients.Keyring, config.FileName)
}

func (c *Context) loadKeyringSelection() ([]keyring.Entry, []string, error) {
	src := c.Config.Recipients
	entries, err := keyring.Load(filepath.Join(c.RepoRoot, filepath.FromSlash(src.Keyring)))
	if err != nil {
		return nil, nil, err
	}
	selected, err := keyring.Select(entries, src.Roles)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", src.Keyring, err)
	}
	return entries, selected, nil
}

// RecipientDrift returns nil, nil when the config has no `recipients:`.
func (c *Context) RecipientDrift() (*RecipientDrift, error) {
	if c.Config.Recipients == nil {
		return nil, nil
	}
	_, selected, err := c.loadKeyringSelection()
	if err != nil {
		return nil, err
	}
	d := &RecipientDrift{Keyring: c.Config.Recipients.Keyring, Selected: selected}
	have := map[string]bool{}
	for _, r := range c.Config.GPGRecipients {
		have[strings.ToUpper(r)] = true
	}
	want := map[string]bool{}
	for _, r := range selected {
		want[r] = true
		if !have[r] {
			d.Add = append(d.Add, r)
		}
	}
	for _, r := range c.Config.GPGRecipients {
		if !want[strings.ToUpper(r)] {
			d.Remove = append(d.Remove, strings.ToUpper(r))
		}
	}
	return d, nil
}

// SyncRecipients rewraps the repository key to exactly the keyring's
// selection and records it in gpg_recipients. Like adduser it needs a
// current recipient's private key, and it changes no encrypted file.
// Removing someone this way is not revocation (ADR-0004): run
// rotate-keys if they may have kept the key.
func (c *Context) SyncRecipients() (*RecipientDrift, error) {
	if c.Config.KeyBackend != "gpg" || c.Config.Recipients == nil {
		return nil, fmt.Errorf("sync-recipients: needs key_backend: gpg and recipients: in %s", config.FileName)
	}
	d, err := c.RecipientDrift()
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	if d.InSync() {
		return d, nil
	}
	entries, _, err := c.loadKeyringSelection()
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	dek, err := c.Key()
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	cleanup, err := keyring.UsePublicKeys(entries, d.Selected)
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	defer cleanup()
	wrapped, err := gpgutil.Encrypt(dek, d.Selected)
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	keyAbs, err := c.abs(c.Config.KeySource)
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: %w", err)
	}
	// Same order as adduser: stage the key, save the config, then promote,
	// so a failed save never leaves the key wrapped to an unrecorded list.
	tmp, err := crypto.StageFileAtomic(keyAbs, wrapped, 0o644)
	if err != nil {
		return nil, fmt.Errorf("sync-recipients: stage %s: %w", c.Config.KeySource, err)
	}
	newCfg := *c.Config
	newCfg.GPGRecipients = append([]string(nil), d.Selected...)
	if err := config.Save(c.RepoRoot, &newCfg); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("sync-recipients: save config: %w", err)
	}
	if err := os.Rename(tmp, keyAbs); err != nil {
		return nil, fmt.Errorf("sync-recipients: %s now lists the keyring's recipients but promoting the rewrapped key failed (the key file is unchanged) -- run sync-recipients again after fixing: %w", config.FileName, err)
	}
	c.Config = &newCfg
	return d, nil
}
