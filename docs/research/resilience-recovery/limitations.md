# Threats to Validity and Limitations

- **Two clusters.** Both run k0s 1.36.2 on amd64 and are operated by the same
  team. Other distributions, versions, architectures and network setups are
  not covered.
- **One version.** Keyfold v0.12.13, vcluster 0.38.0, GnuPG 2.4.8. Results
  are not claimed for other versions.
- **Virtual control plane.** B ran against a vcluster API server on the real
  nodes, not the host API server, because a second controller on the host
  could not be isolated from the production controller without changing
  production configuration. This proves cryptographic and controller-level
  recovery, not co-existence of two controllers on one host API server.
- **Disposable identities.** A′/A″ stood in for the original controller.
  Production Controller A and its key were never used, rotated or replaced.
  Retiring a disposable key does not show that a live production controller
  can be replaced; that needs its own migration exercise.
- **Key custody is assumed.** Recovery depends on a recipient's private key
  surviving. The study kept B's key in a Secret and on the workstation; it does
  not test backup media, hardware tokens or key escrow.
- **Ciphertext is assumed.** Recovery of keys is shown; recovery of lost
  ciphertext is not. If the Git repository (or other copy of the GitSecrets)
  is lost, nothing here helps.
- **Controlled, not a full disaster.** No cluster was lost; there was no
  outage of Git, the registry, DNS or the network. Time measurements cover
  reconciliation only, not rebuilding infrastructure.
- **Synthetic data.** Sizes and encodings were chosen to cover edge cases; no
  real workload consumed the recovered Secrets.
- **Harness defects.** Seven harness defects were found and fixed during the
  runs; each is recorded with the raw before/after record. A defect in the
  harness that produced a false PASS would not be caught this way; every
  value check compares to a digest taken from the raw bytes before sealing,
  and corrected digests are recorded beside the originals.
- **Timing.** Single runs, no repetition; Cluster 2 timings include slow
  image pulls. Numbers are indicative only.
- **Operator = author.** The study was planned, run and written by the
  project's maintainers with an AI assistant. It is not an independent audit,
  a certification, or an endorsement by any foundation.
- **vcluster side effect.** Secrets mounted by B's pod (its test key) are
  copied by vcluster into the host study namespace for the run. Host
  administrators could read the test key while the run lasted.
