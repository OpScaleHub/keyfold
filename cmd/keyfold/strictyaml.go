// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
	sigsyaml "sigs.k8s.io/yaml"
)

// maxManifestBytes bounds any single manifest or keyring this tool parses.
const maxManifestBytes = 8 << 20

// checkYAML refuses input the lenient sigs.k8s.io/yaml path would silently
// misread: more than one YAML document (only the first would be used, and
// a rewrite would drop the rest), duplicate mapping keys (last one would
// silently win), and alias "bombs" (yaml.v3 enforces an expansion budget).
func checkYAML(raw []byte) error {
	if len(raw) > maxManifestBytes {
		return fmt.Errorf("input is %d bytes, over the %d limit", len(raw), maxManifestBytes)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	docs := 0
	for {
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if v == nil {
			continue // empty document (e.g. a leading or trailing "---")
		}
		docs++
		if docs > 1 {
			return fmt.Errorf("input holds more than one YAML document; pass one object per file")
		}
	}
	return nil
}

// strictUnmarshal is sigsyaml.Unmarshal guarded by checkYAML.
func strictUnmarshal(raw []byte, out any) error {
	if err := checkYAML(raw); err != nil {
		return err
	}
	return sigsyaml.Unmarshal(raw, out)
}
