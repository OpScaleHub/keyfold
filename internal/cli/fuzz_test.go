// SPDX-License-Identifier: Apache-2.0

package cli

import "testing"

// Kubernetes manifests listed in k8s_secret_paths are read from commits the
// hooks are checking, so their parser sees attacker-controlled input.
func FuzzParseK8sManifest(f *testing.F) {
	f.Add([]byte("apiVersion: v1\nkind: Secret\nmetadata:\n  name: a\n  namespace: b\nstringData:\n  k: v\n"))
	f.Add([]byte("stringData: [1, 2]\n"))
	f.Add([]byte("kind: Secret\nstringData:\n  k: ENC[abc]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, sd, err := parseK8sManifest(data, "f.yaml")
		if err != nil || sd == nil {
			return
		}
		for i := 1; i < len(sd.Content); i += 2 {
			_, _, _ = decodeK8sValue(sd.Content[i].Value)
		}
		_, _ = lintK8sManifest(data, "f.yaml", nil, nil)
	})
}
