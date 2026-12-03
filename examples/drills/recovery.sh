#!/usr/bin/env bash
# Recovery drill (#179): prove, on your own cluster and keyring, that a lost
# cluster and a lost controller key are both recoverable, and that keyfold
# fails closed in between. Safe to run on a schedule: it touches only a
# throwaway Secret in a scratch namespace, and deletes that namespace at the
# end.
#
#   1. seal a random canary to your keyring and apply it; the controller
#      creates the Secret
#   2. lost cluster: recover the value offline from the manifest with one
#      recipient key (yours), without the cluster
#   3. lost controller key: generate a throwaway replacement identity, then
#      `recipients add` (new) and `recipients remove` (old). Values must not
#      be re-encrypted, and the new key alone must decrypt
#   4. fail closed: apply the rewrapped object to the cluster, which still
#      runs the old controller; it must report UnsealFailed and keep the
#      last good Secret
#   5. clean up
#
# Usage:
#   KEYRING=path/to/keyring.yaml examples/drills/recovery.sh
#
#   KEYRING     keyring file with every recipient's publicKey (required)
#   NAMESPACE   scratch namespace, created and deleted (default keyfold-drill)
#   KEYFOLD     keyfold binary (default: `keyfold` on PATH)
#   GNUPGHOME   keyring holding *your* recipient private key (default ~/.gnupg)
#   KEEP=1      keep the namespace and work files for inspection
#
# Needs kubectl (current context), gpg, python3 with PyYAML. Exit 0 only if
# every step passed. The offline recovery key is deliberately not used here;
# see "Drilling the offline recovery key" in docs/security/disaster-recovery.md.
set -euo pipefail

: "${KEYRING:?set KEYRING to your keyring file (with publicKey entries)}"
NS=${NAMESPACE:-keyfold-drill}
KEYFOLD=${KEYFOLD:-keyfold}
NAME=drill-canary
WORK=$(mktemp -d)
chmod 700 "$WORK"

ok()   { printf '  \033[32mok\033[0m  %s\n' "$*"; }
fail() { printf '  \033[31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\n== %s\n' "$*"; }
reason() { kubectl -n "$NS" get gitsecret "$NAME" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}' 2>/dev/null; }
wait_reason() {
  for _ in $(seq 90); do [ "$(reason)" = "$1" ] && return 0; sleep 1; done
  fail "Ready reason is '$(reason)', want $1"
}
secret_val() { kubectl -n "$NS" get secret "$NAME" -o jsonpath='{.data.CANARY}' 2>/dev/null | base64 -d; }
cleanup() {
  if [ "${KEEP:-}" = 1 ]; then echo "kept: namespace $NS, files in $WORK"; return; fi
  kubectl delete namespace "$NS" --ignore-not-found --wait=false >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

command -v "$KEYFOLD" >/dev/null || fail "keyfold not found (set KEYFOLD)"
OLD_CTRL=$(python3 -c '
import sys, yaml
r = yaml.safe_load(open(sys.argv[1]))["recipients"]
c = [x["fingerprint"] for x in r if x.get("role") == "controller"]
if len(c) != 1: sys.exit("keyring must list exactly one controller, found %d" % len(c))
print(c[0])' "$KEYRING")
CANARY=$(head -c 18 /dev/urandom | base64 | tr -d '/+=')

step "1. seal and apply a canary"
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
"$KEYFOLD" seal --namespace "$NS" --name "$NAME" --keyring "$KEYRING" \
  --from-literal CANARY="$CANARY" > "$WORK/canary.yaml"
kubectl apply -f "$WORK/canary.yaml" >/dev/null
wait_reason Synced
[ "$(secret_val)" = "$CANARY" ] && ok "controller created the Secret" || fail "Secret value differs"

step "2. lost cluster: offline unseal with one recipient key"
got=$("$KEYFOLD" unseal -f "$WORK/canary.yaml" --key CANARY)
[ "$got" = "$CANARY" ] && ok "recovered from the manifest alone" || fail "offline unseal"

step "3. lost controller key: rotate in a replacement identity"
mkdir -m 700 "$WORK/newctrl"
GNUPGHOME="$WORK/newctrl" gpg --batch --quiet --passphrase '' \
  --quick-generate-key "keyfold-drill-controller <drill@example.invalid>" default default 1d 2>/dev/null
NEW_CTRL=$(GNUPGHOME="$WORK/newctrl" gpg --batch --list-secret-keys --with-colons | awk -F: '/^fpr/{print $10; exit}')
{ cat "$KEYRING"; printf '  - fingerprint: %s\n    role: controller\n    publicKey: |\n' "$NEW_CTRL"
  GNUPGHOME="$WORK/newctrl" gpg --batch --armor --export "$NEW_CTRL" | sed 's/^/      /'; } > "$WORK/keyring2.yaml"
start=$(date +%s%N)
"$KEYFOLD" recipients add "$NEW_CTRL" --role controller -f "$WORK/canary.yaml" \
  --keyring "$WORK/keyring2.yaml" > "$WORK/added.yaml"
"$KEYFOLD" recipients remove "$OLD_CTRL" -f "$WORK/added.yaml" \
  --keyring "$WORK/keyring2.yaml" > "$WORK/rotated.yaml"
ms=$(( ($(date +%s%N) - start) / 1000000 ))
data() { python3 -c 'import sys,yaml;print(yaml.safe_load(open(sys.argv[1]))["spec"]["encryptedData"])' "$1"; }
[ "$(data "$WORK/canary.yaml")" = "$(data "$WORK/rotated.yaml")" ] \
  && ok "rewrapped in ${ms} ms; values not re-encrypted" || fail "encryptedData changed"
got=$(GNUPGHOME="$WORK/newctrl" "$KEYFOLD" unseal -f "$WORK/rotated.yaml" --key CANARY)
[ "$got" = "$CANARY" ] && ok "replacement key alone decrypts" || fail "replacement key cannot decrypt"

step "4. fail closed on a controller that is no longer a recipient"
kubectl apply -f "$WORK/rotated.yaml" >/dev/null
wait_reason UnsealFailed
[ "$(secret_val)" = "$CANARY" ] && ok "UnsealFailed; last good Secret kept, nothing leaked" \
  || fail "the Secret changed or disappeared"

step "5. clean up"
echo "  namespace $NS and the throwaway controller key are removed on exit"
printf '\nRecovery drill passed (%s).\n' "$(date -u +%Y-%m-%dT%H:%MZ)"
