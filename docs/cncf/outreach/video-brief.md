# Keyfold introduction video: brief for an AI video tool

How to use this file: paste everything under **Prompt** into Gemini (or
another video or slide generator) as a single message. It asks for a
2½-minute explainer, about 340 spoken words. Check the result against
**Facts the video must get right** before you publish it: generators make
up features.

Where to use it: the cncf/sandbox#565 thread, the README, the site
(keyfold.opscale.ir), a TAG Security and Compliance presentation, LinkedIn,
and CNCF Slack (#sig-security, #gitops).

---

## Prompt

> Produce a 2½-minute (max 3:00) technical explainer video, with narration
> script, storyboard and on-screen text, introducing **Keyfold**, an
> open-source (Apache-2.0) Kubernetes project that keeps secrets encrypted in
> Git and lets you recover them from any single remaining key.
>
> **Audience:** platform engineers, SREs and GitOps users who already know
> Kubernetes, Sealed Secrets, SOPS or External Secrets. Also reviewers on the
> CNCF Technical Oversight Committee.
>
> **Tone:** calm, precise, engineering-first. No hype words ("revolutionary",
> "game-changing"), no stock footage of hooded hackers, no padlock clip art.
> Diagrams that build up step by step, terminal recordings and short captions.
> Brand: dark navy background, one accent colour, monospace for code.
>
> **Story (use these scenes and timings):**
>
> 1. **0:00–0:20 · The 2 a.m. problem.** A cluster is gone. Its Sealed
>    Secrets key went with it. Every encrypted secret in Git is now
>    unreadable. Caption: *"Your secrets were in Git. Your key was in the
>    cluster."*
> 2. **0:20–0:45 · The idea.** Keyfold encrypts each secret once with a
>    random content key, then wraps that small key to several independent GPG
>    recipients: each cluster's controller, the people who manage it, and an
>    offline recovery key. Any one recipient can open it. Show one ciphertext
>    with three keys pointing at it.
> 3. **0:45–1:15 · How it works day to day.** A terminal:
>    `keyfold seal …` → `git commit` (ciphertext only) → GitOps tool or
>    `kubectl apply` → the Keyfold controller turns the `GitSecret` into a
>    normal Kubernetes `Secret`. Stress that the controller never clones a
>    repository and makes no network calls to decrypt. There is no vault or
>    cloud KMS to run.
> 4. **1:15–1:40 · Add a cluster without re-encrypting.**
>    `keyfold recipients add <new-cluster> -f deploy/prod/ --write`. Only the
>    small wrapped key changes per object. The secret values stay as they are.
>    The Git diff shows exactly who gained access.
> 5. **1:40–2:05 · Lose everything, recover anyway.** No cluster left:
>    `keyfold unseal` with the offline recovery key reads every secret back
>    from the repository. Mention the published recoverability study (v0.12.13):
>    across two independently operated clusters, every test secret was
>    recovered from Git and matched exactly, after uninstall/reinstall and key
>    retirement.
> 6. **2:05–2:20 · Honest limits.** Multiple recipients protect you against
>    *losing* a key, not against a *leaked* one. For a leak you rotate the
>    secret itself. The threat model states this. (Being honest about limits
>    builds trust with this audience; keep it.)
> 7. **2:20–2:40 · Trust signals and call to action.** On-screen badges:
>    OpenSSF Best Practices (passing), OpenSSF Scorecard, signed images and
>    SLSA provenance, Helm chart on Artifact Hub (Verified Publisher and
>    Official). "Applied to the CNCF Sandbox." Then: *Try it:
>    `helm install keyfold oci://ghcr.io/opscalehub/charts/keyfold`. Star,
>    adopt, contribute: github.com/OpScaleHub/keyfold.*
>
> **Deliverables:** (a) narration script with timestamps, about 340 words;
> (b) a scene-by-scene storyboard with visuals and on-screen text; (c) the
> video itself if you can produce it; (d) a 6-slide version of the same story
> for a talk; (e) a 30-second cut (scenes 1, 2, 5, 7) for social media.

---

## Facts the video must get right

| Claim | Correct | Common generator mistakes |
|---|---|---|
| Encryption | GPG recipients wrap a per-secret content key | "AES vault", "uses cloud KMS" |
| Where secrets live | Inline ciphertext in a `GitSecret` CRD in your repository | "stored in Keyfold's server" |
| Controller | Decrypts locally; never clones Git, no outbound calls | "pulls from Git" |
| Leaked key | Needs the secret rotated; rewrap is not revocation (ADR-0004) | "just remove the recipient" |
| CNCF status | **Applied** to Sandbox (cncf/sandbox#565), not accepted | "a CNCF project" (the sandbox rules forbid saying this before the vote) |
| Licence | Apache-2.0 | — |

The CNCF rule matters: until the TOC votes and the Contribution Agreement is
signed, nothing may call Keyfold "a CNCF project" or "donated to the CNCF".
Use "applied to the CNCF Sandbox".

## Recording real footage (recommended)

AI-generated terminal footage often contains invented commands. Record the
real commands from the README "How it looks" section with `asciinema` or
`vhs` on a kind cluster, and give the generator only the narration and
diagram scenes.

---

## NotebookLM Video Overview: steering prompt (v2)

The first render (December 2026) ended by suggesting that removing a
cluster's key "instantly" cuts off its access. That contradicts ADR-0004, so
the clip on the landing page stops before that scene. Use this version for
any new render.

**Sources to load into the notebook. Use only these and remove the rest,
because NotebookLM bases the script on them:**

1. `README.md`
2. `docs/concepts.md` (the model, and "Removing someone is not revoking what they saw")
3. `docs/adr/0004-rewrap-is-not-revocation.md`
4. `docs/adr/0003-multi-recipient-envelope.md`
5. `docs/security/threat-model.md`
6. `docs/research/resilience-recovery/executive-summary.md`

**Steering prompt (paste it into the "customise" box):**

> Make a 2 to 2½ minute explainer, in landscape 16:9, for platform engineers
> who already use Kubernetes and GitOps. The subject is **how Keyfold shares
> one secret across several clusters without re-encrypting it, and exactly
> what happens when access is added or removed.** Use only the sources. Keep
> the tone calm and precise, with no hype.
>
> **1. Problem (about 20 s).** Many setups depend on one key held inside one
> cluster. If that cluster is lost, the encrypted secrets in Git cannot be
> read any more. Don't name or criticise other projects.
>
> **2. Envelope (about 30 s).** Each secret's values are encrypted once with
> a random content key. That small key is then wrapped separately to each
> recipient: every cluster's controller, the operators, and an offline
> recovery key. Any **one** recipient can decrypt on its own. Show one locked
> payload with several small wrapped-key cards under it.
>
> **3. Adding a cluster (about 30 s).** `keyfold recipients add` wraps the
> *same* content key for Cluster B. This is a **rewrap**: the encrypted
> values do not change, and the Git diff adds one recipient. Only an existing
> recipient can do this; a new cluster's public key cannot add itself.
>
> **4. Recovery (about 20 s).** Even with every cluster gone, the repository
> plus any one remaining key (for example the offline recovery key) reads
> every secret back with `keyfold unseal`. Mention the recoverability study:
> on two separately operated clusters, every test secret was recovered from
> Git and matched exactly.
>
> **5. Removing access, stated exactly (about 35 s).** This is the most
> important scene. Narrate these three steps in this order:
> - "`recipients remove` stops that recipient from opening **future**
>   versions."
> - "But Git keeps every earlier version, still wrapped to them, and they
>   may already have read the values. Removing a recipient does not undo
>   that."
> - "`keyfold rekey` replaces the content key, so a key they kept no longer
>   opens the current version. If a key **leaked**, rotate the secret at its
>   source. That is the only step that protects a value someone has already
>   seen."
>
>   Visual: the removed recipient's wrapped-key card disappears while the
>   payload **stays** locked. For the leak, show the value itself being
>   replaced. Never show the payload fading away or "locking someone out".
>
> **6. Close (about 10 s).** "Loss is cheap. A leak is not." Then
> "Open source, Apache-2.0, applied to the CNCF Sandbox", and
> github.com/OpScaleHub/keyfold on screen. End on that card, not on a blank
> or loading frame.
>
> **Never say or imply:** "instantly", "revoke" or "revoked", "cuts off
> access", "locks them out", "the payload never changes" (true for a rewrap
> only: a rekey re-encrypts every value), "a CNCF project" (say "applied to
> the CNCF Sandbox"), "uses a vault or cloud KMS", "the controller pulls
> from Git" (it never clones a repository), or "unbreakable" and similar.
>
> **Visual style:** the hand-drawn whiteboard look, with Cluster A in blue,
> Cluster B in pink and the payload in teal. Commands appear on screen in a
> monospace font exactly as written here.

The landing-page video (`docs/assets/video/keyfold-explainer.mp4`) is the v2 render, cut at 81.8 s to drop the Gemini Notebook end card.

**Check before publishing:** listen to scene 5 and the last 10 seconds. If
anything on the "never say" list appears, regenerate it: don't patch it with
edits.
