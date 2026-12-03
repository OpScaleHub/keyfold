// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

// `keyfold help` used to fall through to sealing and fail with
// "--namespace and --name are required" (#175).
func TestHelpPrintsUsage(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help", "-help"} {
		t.Run(arg, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run([]string{arg}, &out, &errOut); code != exitOK {
				t.Fatalf("exit %d, want %d; stderr: %s", code, exitOK, errOut.String())
			}
			if !strings.Contains(out.String(), "Usage") {
				t.Fatalf("stdout has no usage text: %q", out.String())
			}
			if errOut.Len() != 0 {
				t.Fatalf("unexpected stderr: %q", errOut.String())
			}
		})
	}
}

func TestNoArgsPrintsUsageAsUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != exitUsage {
		t.Fatalf("exit %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut.String(), "Usage") {
		t.Fatalf("stderr has no usage text: %q", errOut.String())
	}
}

// An unknown flag is still a usage error, and must not dump flag defaults.
func TestUnknownFlagIsUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--no-such-flag"}, &out, &errOut); code != exitUsage {
		t.Fatalf("exit %d, want %d", code, exitUsage)
	}
	if strings.Contains(errOut.String(), "Usage of keyfold") {
		t.Fatalf("raw flag dump printed: %q", errOut.String())
	}
}
