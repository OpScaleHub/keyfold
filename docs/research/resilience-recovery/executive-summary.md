# Executive summary

**Keyfold resilience and recoverability study, December 2026 (v0.12.13).**

We tested, in two independently operated Kubernetes clusters, whether a
separately provisioned Keyfold controller can recover encrypted Secrets
without the original controller's private key.

- **Independent recovery: PASS in both clusters.** A test controller holding
  only its own key recovered 7 synthetic test cases (binary, empty, Unicode,
  multi-key, 4-recipient and ~512 KiB data). Every value matched its digest
  from before sealing.
- **Survives restart and reinstall: PASS.** After uninstalling the controller
  and deleting every Secret, a reinstall with the retained key rebuilt them
  from ciphertext alone.
- **Key retirement works as designed.** Adding or removing a recipient changes
  only the wrapped content key, never the encrypted values. Removal is not
  revocation: a removed key still opens older copies until `keyfold rekey`.
- **Fails closed.** Corrupted, misrouted or moved ciphertext and bad keys left
  no partial Secret, and existing Secrets kept serving.
- **Production untouched.** Production controllers, keys, Secrets and GitOps
  configuration were unchanged before, during and after (verified by digest).

Five minor observations (none affecting confidentiality) are listed in
[results.md](results.md). Limitations, including the use of a virtual control
plane and disposable test identities, are in [limitations.md](limitations.md).

*This is an engineering study by the project's maintainers. It is not an
independent security audit, a certification, or an endorsement by the CNCF or
any other organization.*
