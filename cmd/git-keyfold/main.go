// SPDX-License-Identifier: Apache-2.0

// Command git-keyfold (invoked as `git keyfold <command>`) transparently
// encrypts pattern-matched files in a git repository. main.go only parses
// arguments, maps errors to exit codes, and formats output; all behavior
// lives in internal/cli so it can be tested without a subprocess.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/OpScaleHub/keyfold/internal/cli"
	"github.com/OpScaleHub/keyfold/internal/config"
	"github.com/OpScaleHub/keyfold/internal/gitutil"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"github.com/OpScaleHub/keyfold/keybackend"
)

// version is stamped at build time via:
//
//	go build -ldflags "-X main.version=v1.2.3" .
//
// A plain `go build .` leaves it at "dev"; cmdVersion falls back to Go's
// own build info (module version/vcs revision) in that case.
var version = "dev"

const helpText = `git-keyfold - transparent repo encryption for git

Usage: git keyfold <command> [args]

Commands:
  init [pattern...]    Bootstrap: write .keyfold.yml, generate a key if
                       needed, and install git hooks. Patterns default to
                       "secrets/**" if none are given. Safe to re-run.
                         --key-backend file|env|gpg   (default: file)
                         --gpg-recipient <fingerprint> (repeatable; with
                           --key-backend gpg and none given, picks
                           interactively from your local GPG keys)
  status               Show which config-matched files are currently
                       plaintext vs encrypted in the working tree (and,
                       for the gpg backend, who currently has access).
                       With --check, exit 1 if the key has drifted from
                       its keyring source (for CI).
  lock                 Encrypt every config-matched file in place
                       (end of session).
  unlock               Decrypt every config-matched file in place
                       (start of session).
  encrypt <path...>    Encrypt specific files in place.
  decrypt <path...>    Decrypt specific files in place.
  rotate-keys          Generate a new key and re-encrypt every
                       config-matched file under it.
  verify               Check that every config-matched file committed at
                       HEAD is actually encrypted (exit 3 if not).
    --since <rev>      Instead, check every commit in <rev>..HEAD, without
                       the key (for CI; the config at <rev> decides).
  adduser [recipient]  gpg backend only: grant a GPG recipient access
                       (cheap -- rewraps the existing key, no file
                       re-encryption). Omit the argument to pick from
                       your local public keyring interactively.
  removeuser <recipient>
                       gpg backend only: revoke a recipient and rotate
                       to a brand new key (a removed recipient already
                       saw the old one, so this re-encrypts every file).
  sync-recipients      gpg backend with recipients: in the config: rewrap
                       the key to the keyring's selected roles and record
                       them in gpg_recipients (no file re-encryption).
  hook <name>          Internal: invoked by the installed git hooks
                       (pre-commit, post-checkout, post-merge, pre-push).
  version              Show version information.
  help                 Show this help.

Exit codes: 0 ok, 1 error, 2 key unavailable, 3 verify found plaintext in history.
`

// Exit codes, referenced by the installed hooks and documented above.
const (
	exitOK          = 0
	exitError       = 1
	exitKeyMissing  = 2
	exitVerifyFound = 3
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Print(helpText)
		return exitError
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(helpText)
		return exitOK
	case "version", "-v", "--version":
		return cmdVersion()
	case "init":
		return cmdInit(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "lock":
		return cmdLockUnlock("Encrypted", (*cli.Context).Lock)
	case "unlock":
		return cmdLockUnlock("Decrypted", (*cli.Context).Unlock)
	case "encrypt":
		return cmdEncryptDecrypt("Encrypted", args[1:], (*cli.Context).EncryptPaths)
	case "decrypt":
		return cmdEncryptDecrypt("Decrypted", args[1:], (*cli.Context).DecryptPaths)
	case "rotate-keys":
		return cmdRotateKeys()
	case "verify":
		return cmdVerify(args[1:])
	case "hook":
		return cmdHook(args[1:])
	case "sync-recipients":
		return cmdSyncRecipients()
	case "adduser":
		return cmdAddUser(args[1:])
	case "removeuser":
		return cmdRemoveUser(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", args[0])
		fmt.Print(helpText)
		return exitError
	}
}

// cmdVersion prints the release version when this binary was built with
// -ldflags, or falls back to Go's own build info (module version, VCS
// revision/dirty state) for a plain `go build .`.
func cmdVersion() int {
	v := version
	var commit, buildTime string
	dirty := false
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			v = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				commit = s.Value
			case "vcs.time":
				buildTime = s.Value
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}
	}
	fmt.Printf("git-keyfold %s\n", v)
	if commit != "" {
		if len(commit) > 12 {
			commit = commit[:12]
		}
		if dirty {
			commit += "-dirty"
		}
		fmt.Printf("  commit:  %s\n", commit)
	}
	if buildTime != "" {
		fmt.Printf("  built:   %s\n", buildTime)
	}
	fmt.Printf("  go:      %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return exitOK
}

// stringSliceFlag implements flag.Value for a repeatable string flag,
// e.g. --gpg-recipient a --gpg-recipient b.
type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// isTerminal reports whether f is an interactive terminal, so a prompt
// that would otherwise block forever on Scan() can fail fast instead
// (e.g. init run from a script with redirected/empty stdin).
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	keyBackend := fs.String("key-backend", "", "key backend: file, env, or gpg (default: file)")
	var recipients stringSliceFlag
	fs.Var(&recipients, "gpg-recipient", "GPG recipient fingerprint (repeatable)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}
	patterns := fs.Args()

	recips := []string(recipients)
	if *keyBackend == "gpg" && len(recips) == 0 {
		if !isTerminal(os.Stdin) {
			fmt.Fprintln(os.Stderr, "Error: --key-backend gpg needs at least one --gpg-recipient in a non-interactive session")
			return exitError
		}
		if !gpgutil.Available() {
			fmt.Fprintf(os.Stderr, "Error: %v\n", gpgutil.ErrNotInstalled)
			return exitError
		}
		keys, err := gpgutil.ListSecretKeys()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		picked, err := cli.PickGPGRecipient(os.Stdin, os.Stdout, keys)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		recips = []string{picked}
	}

	result, err := cli.Init(cli.InitOptions{Patterns: patterns, KeyBackend: *keyBackend, GPGRecipients: recips})
	if err != nil {
		return fail(err)
	}
	fmt.Printf("Initialized Keyfold: config at %s\n", result.ConfigPath)
	if result.GeneratedKey {
		fmt.Println("Generated a new encryption key.")
		if result.KeyExportVar != "" {
			fmt.Printf("This key backend can't store the key for you — export it now:\n  export %s=%s\n", result.KeyExportVar, result.KeyExportHex)
		}
		if result.KeyIsCommittable {
			fmt.Printf("Commit %s along with %s — it's safe to commit (only a matching GPG secret key can unwrap it).\n", result.KeySource, filepath.Base(result.ConfigPath))
		}
	}
	fmt.Printf("Installed hooks: %s\n", strings.Join(result.HooksInstalled, ", "))
	if result.BackendDefaultedToFile {
		fmt.Println()
		fmt.Println("Note: using the 'file' key backend (the default). Fine for solo use,")
		fmt.Println("but its raw key never enters git: every teammate and CI job needs a")
		fmt.Println("copy handed to them, and losing it loses the files. For a team, re-run")
		fmt.Println("in a fresh repo with --key-backend gpg, every person and CI job as its")
		fmt.Println("own recipient (see docs/getting-started/git-plugin.md).")
		fmt.Println("See docs/security/recipient-lifecycle.md.")
	}
	return exitOK
}

func cmdAddUser(args []string) int {
	var recipient string
	if len(args) > 0 {
		recipient = args[0]
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	if recipient == "" {
		if !isTerminal(os.Stdin) {
			fmt.Fprintln(os.Stderr, "Error: 'adduser' needs a recipient argument in a non-interactive session")
			return exitError
		}
		if !gpgutil.Available() {
			fmt.Fprintf(os.Stderr, "Error: %v\n", gpgutil.ErrNotInstalled)
			return exitError
		}
		keys, err := gpgutil.ListPublicKeys("")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		picked, err := cli.PickGPGRecipient(os.Stdin, os.Stdout, keys)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		recipient = picked
	}
	result, err := ctx.AddUser(recipient)
	if err != nil {
		return fail(err)
	}
	if result.AlreadyPresent {
		fmt.Printf("%s already has access.\n", result.Recipient)
		return exitOK
	}
	fmt.Printf("Added %s.\n", result.Recipient)
	fmt.Printf("Commit %s and %s.\n", configName(ctx.RepoRoot), ctx.Config.KeySource)
	return exitOK
}

func cmdRemoveUser(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: 'removeuser' requires a recipient argument")
		return exitError
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	result, err := ctx.RemoveUser(args[0])
	if err != nil {
		return fail(err)
	}
	fmt.Printf("Removed %s. Rotated %d file(s) to a new key.\n", result.Recipient, len(result.RotateResult.RotatedFiles))
	fmt.Println("Commit the changes.")
	return exitOK
}

// cmdStatus prints the files' states and, with a keyring source, recipient
// drift. --check makes drift (and only drift) exit 1, so CI can enforce
// that the repository key follows the keyring.
func cmdStatus(args []string) int {
	check := false
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		default:
			return fail(fmt.Errorf("status: unknown argument %q (usage: git keyfold status [--check])", a))
		}
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	states, err := ctx.Status()
	if err != nil {
		return fail(err)
	}
	if len(states) == 0 {
		fmt.Println("No files match the configured patterns.")
	}
	for _, s := range states {
		hidden := ""
		if s.Hidden {
			hidden = "  (hidden from git status)"
		}
		fmt.Printf("  %-10s %s%s\n", s.State, s.Path, hidden)
	}
	if ctx.Config.KeyBackend == "gpg" {
		fmt.Println("GPG recipients:")
		for _, r := range ctx.Config.GPGRecipients {
			fmt.Printf("  %s\n", r)
		}
		drift, err := ctx.RecipientDrift()
		if err != nil {
			return fail(err)
		}
		if drift != nil {
			if drift.InSync() {
				fmt.Printf("In sync with %s.\n", drift.Keyring)
			} else {
				fmt.Printf("Out of sync with %s -- run `git keyfold sync-recipients`:\n", drift.Keyring)
				for _, r := range drift.Add {
					fmt.Printf("  + %s\n", r)
				}
				for _, r := range drift.Remove {
					fmt.Printf("  - %s\n", r)
				}
				if check {
					return exitError
				}
			}
		}
	}
	return exitOK
}

func cmdSyncRecipients() int {
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	d, err := ctx.SyncRecipients()
	if err != nil {
		return fail(err)
	}
	if d.InSync() {
		fmt.Printf("Already in sync with %s.\n", d.Keyring)
		return exitOK
	}
	for _, r := range d.Add {
		fmt.Printf("  + %s\n", r)
	}
	for _, r := range d.Remove {
		fmt.Printf("  - %s\n", r)
	}
	fmt.Printf("Rewrapped the key to %d recipient(s) from %s. Commit %s and %s.\n", len(d.Selected), d.Keyring, ctx.Config.KeySource, config.FileName)
	if len(d.Remove) > 0 {
		fmt.Println("Removed recipients may have kept the old key: run `git keyfold rotate-keys` if that matters (rewrap is not revocation).")
	}
	return exitOK
}

func cmdLockUnlock(verb string, fn func(*cli.Context) ([]string, error)) int {
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	touched, err := fn(ctx)
	if err != nil {
		return fail(err)
	}
	reportTouched(verb, touched)
	if verb == "Decrypted" && len(touched) > 0 {
		fmt.Println("git status will stay quiet about these while you view them.")
		fmt.Println("If you edit one, run `git keyfold lock` before `git add` — a plain `git add` on a still-unlocked file will be refused by git.")
	}
	return exitOK
}

func cmdEncryptDecrypt(verb string, paths []string, fn func(*cli.Context, []string) ([]string, error)) int {
	if len(paths) == 0 {
		fmt.Fprintf(os.Stderr, "Error: at least one file path is required\n")
		return exitError
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	touched, err := fn(ctx, paths)
	if err != nil {
		return fail(err)
	}
	reportTouched(verb, touched)
	return exitOK
}

func cmdRotateKeys() int {
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	if d, err := ctx.RecipientDrift(); err != nil {
		return fail(err)
	} else if d != nil && !d.InSync() {
		return fail(fmt.Errorf("rotate-keys: gpg_recipients is out of sync with %s -- run `git keyfold sync-recipients` first, so the new key is wrapped to the keyring's recipients", d.Keyring))
	}
	result, err := ctx.RotateKeys()
	if result != nil && result.KeyExportHex != "" {
		fmt.Printf("New key generated — export it now, the old key will no longer be used:\n  export %s=%s\n", result.KeyExportVar, result.KeyExportHex)
	}
	if err != nil {
		return fail(err)
	}
	if err := ctx.PersistGPGRecipients(); err != nil {
		return fail(fmt.Errorf("rotate-keys: files were rotated, but persisting the effective gpg_recipients failed: %w", err))
	}
	fmt.Printf("Rotated %d file(s) to a new key.\n", len(result.RotatedFiles))
	return exitOK
}

func cmdVerify(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	since := fs.String("since", "", "check every commit in <rev>..HEAD (keyless, for CI) instead of HEAD")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "Error: verify takes no arguments (got %q)\n", fs.Args())
		return exitError
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	if *since != "" {
		problems, err := ctx.VerifyRange(*since, "HEAD")
		if err != nil {
			return fail(err)
		}
		if len(problems) > 0 {
			fmt.Fprintf(os.Stderr, "verify: found plaintext in commits %s..HEAD:\n", *since)
			for _, p := range problems {
				fmt.Fprintf(os.Stderr, "  %s\n", p)
			}
			return exitVerifyFound
		}
		fmt.Printf("verify: OK - every commit in %s..HEAD keeps matched files encrypted.\n", *since)
		return exitOK
	}
	if !gitutil.HasCommits(ctx.RepoRoot) {
		fmt.Println("verify: nothing committed yet - there is no HEAD to check.")
		return exitOK
	}
	problems, err := ctx.Verify()
	if err != nil {
		return fail(err)
	}
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, "verify: found plaintext committed at HEAD for:")
		for _, p := range problems {
			fmt.Fprintf(os.Stderr, "  %s\n", p)
		}
		return exitVerifyFound
	}
	fmt.Println("verify: OK - all matched files are encrypted at HEAD.")
	return exitOK
}

func cmdHook(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: 'hook' requires a hook name")
		return exitError
	}
	// Hooks stay installed across checkouts, so they also run on branches
	// and commits that predate .keyfold.yml. With no config there is
	// nothing to encrypt or verify: exit quietly instead of failing every
	// checkout and pull. A config that exists but is invalid still fails.
	if root, err := gitutil.RepoRoot(); err == nil {
		if p, err := config.Path(root); err == nil {
			if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
				return exitOK
			}
		}
	}
	ctx, err := cli.Load()
	if err != nil {
		return fail(err)
	}
	var hookErr error
	switch args[0] {
	case "pre-commit":
		hookErr = ctx.HookPreCommit()
	case "post-checkout":
		hookErr = ctx.HookPostCheckout()
	case "post-merge":
		hookErr = ctx.HookPostMerge()
	case "pre-push":
		hookErr = ctx.HookPrePush(os.Stdin)
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown hook %q\n", args[0])
		return exitError
	}
	if hookErr != nil {
		return fail(hookErr)
	}
	return exitOK
}

func reportTouched(verb string, paths []string) {
	if len(paths) == 0 {
		fmt.Println("Nothing to do.")
		return
	}
	fmt.Printf("%s %d file(s):\n", verb, len(paths))
	for _, p := range paths {
		fmt.Printf("  %s\n", p)
	}
}

func fail(err error) int {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	if errors.Is(err, keybackend.ErrKeyNotFound) {
		return exitKeyMissing
	}
	return exitError
}

// configName is the repo's config file name for messages: .keyfold.yml, or
// .repo-enc.yml in a repository set up before the rename.
func configName(repoRoot string) string {
	if p, err := config.Path(repoRoot); err == nil {
		return filepath.Base(p)
	}
	return config.FileName
}
