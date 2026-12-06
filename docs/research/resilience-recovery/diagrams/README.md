# Diagrams

ASCII, matching `docs/architecture/`. Five figures, referenced from the study.

## Figure 1 — Controller A (production) and test Controller B

```
 host cluster (one of two, independent)
 ┌──────────────────────────────────────────────────────────────────────────┐
 │  host API server ◀── Controller A (production, cluster-wide watch,       │
 │        ▲             own key Secret, untouched by the study)             │
 │        │             admission webhook (Cluster 1 only)                  │
 │        │  sees: production GitSecrets + Secrets. Never the objects below │
 │        │                                                                 │
 │  ns kf-study-<run>  (label keyfold-study=<run>, ResourceQuota)           │
 │  ┌───────────────────────────────────────────────────────────────────┐  │
 │  │ vcluster: its own API server + datastore                           │  │
 │  │   CRD gitsecrets.keyfold.opscalehub.io (virtual copy)              │  │
 │  │   ns keyfold-study-ctrl     Controller B   watch: [study]          │  │
 │  │   ns keyfold-study-ctrl-b8  Controller B″  watch: [study-retire]   │  │
 │  │   ns study / study-retire   test GitSecrets ──▶ test Secrets       │  │
 │  └───────────────────────────────────────────────────────────────────┘  │
 │   pods of B/B″ run on the real nodes (synced); their GitSecrets and the  │
 │   Secrets they write stay in the virtual API server                      │
 └──────────────────────────────────────────────────────────────────────────┘
```

## Figure 2 — Multi-recipient envelope

```
 plaintext values ──▶ XChaCha20-Poly1305, one random 32-byte content key (CEK),
                      AAD = "<namespace>/<name>/<key>"
                      ──▶ spec.encryptedData  {key: base64(envelope)}

 CEK ──▶ OpenPGP public-key encryption to every recipient at once
         ──▶ spec.encryptedKey (one armored blob, N wrapped copies of the CEK)
             spec.recipients   [FPR1, FPR2, ...]  (documentation; the blob is
                                                   authoritative)
 decrypt: any ONE recipient's private key ──▶ CEK ──▶ every value
```

## Figure 3 — Independent recovery workflow (Tests 3–6)

```
 operator (holds A′)                        virtual cluster
 ─────────────────────                      ─────────────────────────────────
 seal  to {A′, R}      ──▶ original.yaml
 recipients add B      ──▶ rewrapped.yaml   (encryptedData unchanged,
   (needs A′: a current                      encryptedKey replaced)
    recipient rewraps)
                           apply ─────────▶ GitSecret ──▶ Controller B (key B only)
                                                           │ unwrap CEK with B
                                                           ▼
                                                        Secret  ──▶ SHA-256 per value
                                                                     == pre-seal digest
 restart B / uninstall + reinstall B with the retained key ──▶ same digests
```

## Figure 4 — Disposable-key retirement (Test 8)

```
  state            recipients        encryptedKey   encryptedData   who decrypts
  0 sealed         {A″, R}           K0             D               A″, R
  1 add B″         {A″, B″, R}       K1             D (same)        A″, B″, R
  2 remove A″      {B″, R}           K2             D (same)        B″, R   (A″ cannot open K2)
  3 destroy A″ key {B″, R}           K2             D               B″, R   (B″ verified again)
  4 rekey          {B″, R}           K3             D′ (new)        B″, R   (old copies 0–2 useless
                                                                             to a holder of A″)
  Between 2 and 4: A″ + a copy of state 0 or 1 still decrypts D.
  Removal is not revocation (ADR-0004); rekey is.
```

## Figure 5 — Two clusters, nothing shared

```
   Cluster 1                                  Cluster 2
  ┌──────────────────────────┐               ┌──────────────────────────┐
  │ Controller A₁ (prod)     │               │ Controller A₂ (prod)     │
  │ run c1-…: A′,B,B′,R,A″,B″│   no keys,    │ run c2-…: A′,B,B′,R,A″,B″│
  │ test data set 1          │   no data,    │ test data set 2          │
  │ evidence/cluster-1       │   no network  │ evidence/cluster-2       │
  └──────────────────────────┘   path shared └──────────────────────────┘
            ▲                                            ▲
            └──── one operator workstation, separate per-run GNUPGHOMEs ┘
```
