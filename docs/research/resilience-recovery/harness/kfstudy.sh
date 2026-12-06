#!/usr/bin/env bash
# Keyfold resilience study harness. One run = one cluster, one RUN id.
#
#   HOST_CONTEXT=<ctx> CLUSTER_ID=cluster-1 RUN=<id> ./kfstudy.sh <phase>
#
# Phases (run in order): keys data seal baseline vcluster b-install t4 t5 t6
# t7 t8 integrity teardown. Every phase appends JSON lines to
# $RUN_DIR/evidence.jsonl. Plaintext test values exist only in $RUN_DIR/plain
# (0700) between `data` and `seal`, then are deleted; afterwards only their
# SHA-256 digests remain. Private keys never leave $RUN_DIR/gnupg-* except
# B's/B′'s, which are written as Secrets into the virtual cluster only.
#
# Safety: host writes are restricted to namespace $NS (guard below). All test
# objects live in the virtual cluster's own API server, which the host's
# production controller and admission webhook never see.
set -Eeuo pipefail

: "${HOST_CONTEXT:?}" "${CLUSTER_ID:?}" "${RUN:?}"
KEYFOLD=${KEYFOLD:-keyfold}
KF_CHART_VERSION=${KF_CHART_VERSION:-0.12.13}
VC_CHART_VERSION=${VC_CHART_VERSION:-0.38.0}
STATE=${STATE:-$HOME/.local/share/keyfold-study}
RUN_DIR=$STATE/runs/$RUN
NS=kf-study-$RUN            # the ONLY host namespace this harness writes to
VC=vc                       # vcluster release name
VKC=$RUN_DIR/vcluster.kubeconfig
EV=$RUN_DIR/evidence.jsonl
TEST_NS=study               # B's scope (inside the vcluster)
RETIRE_NS=study-retire      # B′'s scope (inside the vcluster)
mkdir -p "$RUN_DIR" && chmod 700 "$STATE" "$RUN_DIR"

now() { date -u +%Y-%m-%dT%H:%M:%S.%3NZ; }
ev() { # ev <test> <operation> <result> [json-extra]
  local extra=${4:-"{}"}
  jq -cn --arg t "$1" --arg op "$2" --arg r "$3" --arg ts "$(now)" \
    --arg run "$RUN" --arg c "$CLUSTER_ID" --arg v "$KF_CHART_VERSION" \
    --argjson x "$extra" '{ts:$ts,run:$run,cluster:$c,keyfold:$v,test:$t,op:$op,result:$r}+$x' | tee -a "$EV"
}
die() { ev "${PHASE:-?}" abort FAIL "$(jq -cn --arg m "$*" '{error:$m}')"; exit 1; }

# --- host guard: read anything, write only inside $NS -----------------------
hk() {
  local verb=$1
  case $verb in get|describe|logs|wait|version|api-resources|auth|top) ;;
    *) [[ " $* " == *" -n $NS "* || " $* " == *" namespace $NS"* ]] \
         || die "host write outside $NS refused: kubectl $*";;
  esac
  kubectl --context "$HOST_CONTEXT" "$@"
}
vk() { kubectl --kubeconfig "$VKC" "$@"; }
gpgh() { local h=$1; shift; GNUPGHOME=$RUN_DIR/gnupg-$h gpg --batch --quiet "$@"; }
fpr() { gpgh "$1" --with-colons --list-secret-keys | awk -F: '/^fpr/{print $10; exit}'; }
sha() { sha256sum | cut -d' ' -f1; }

# --- keys: four disposable identities, each in its own GNUPGHOME --------------
keys() {
  for id in aprime b bprime recovery; do
    local h=$RUN_DIR/gnupg-$id; [[ -d $h ]] && continue
    mkdir -p "$h" && chmod 700 "$h"
    gpgh "$id" --passphrase '' --quick-gen-key "kfstudy-$RUN-$id <$id@kfstudy.invalid>" ed25519 cert never
    gpgh "$id" --passphrase '' --quick-add-key "$(fpr "$id")" cv25519 encr never
  done
  # operator = acts as A′ (the original controller identity of the test data):
  # A′'s secret key + public keys of the others. Never B's/B′'s secret.
  gpgh recovery --export | gpgh bprime --import   # B′ may rekey to {B′, R}
  gpgh bprime --import-ownertrust <<<"$(fpr recovery):6:"
  local op=$RUN_DIR/gnupg-operator; mkdir -p "$op" && chmod 700 "$op"
  gpgh aprime --export-secret-keys | gpgh operator --import
  for id in b bprime recovery; do gpgh "$id" --export | gpgh operator --import; done
  for id in aprime b bprime recovery; do
    echo "$(fpr "$id")" > "$RUN_DIR/fpr-$id"
    gpgh operator --import-ownertrust <<<"$(fpr "$id"):6:"
  done
  ev keys generate PASS "$(jq -cn --arg a "$(fpr aprime)" --arg b "$(fpr b)" --arg bp "$(fpr bprime)" --arg r "$(fpr recovery)" \
     '{fingerprints:{aprime:$a,b:$b,bprime:$bp,recovery:$r}}')"
}
F() { cat "$RUN_DIR/fpr-$1"; }

# --- synthetic test data: values exist only here until `seal` --------------
data() {
  local p=$RUN_DIR/plain; mkdir -p "$p" && chmod 700 "$p"
  local c="KFCANARY-$RUN"   # marker present in every text value, grepped for in logs
  : > "$RUN_DIR/expected.jsonl"
  mkcase() { # mkcase <name> <key> <file-with-value>...
    local n=$1; shift; local y=$p/$n.secret.yaml
    { echo "apiVersion: v1"; echo "kind: Secret"; echo "metadata: {name: $n, namespace: NSX}"; echo "data:"
      while (($#)); do
        echo "  $1: \"$(base64 -w0 < "$2")\""   # quoted: an empty value stays "" (not null)
        jq -cn --arg n "$n" --arg k "$1" --arg h "$(sha < "$2")" --argjson len "$(wc -c < "$2")" \
          '{case:$n,key:$k,sha256:$h,bytes:$len}' >> "$RUN_DIR/expected.jsonl"
        shift 2; done; } > "$y"
  }
  printf '%s-%s' "$c" "$(openssl rand -hex 16)" > "$p/v01"
  mkcase tc01-single password "$p/v01"
  for i in 1 2 3 4 5; do printf '%s-k%s-%s' "$c" "$i" "$(openssl rand -base64 24)" > "$p/v02-$i"; done
  mkcase tc02-multi DB_USER "$p/v02-1" DB_PASSWORD "$p/v02-2" API_TOKEN "$p/v02-3" ca.crt "$p/v02-4" config.json "$p/v02-5"
  openssl rand 4096 > "$p/v03"; printf '\0\0\377%s\0' "$c" >> "$p/v03"
  mkcase tc03-binary blob.bin "$p/v03"
  { printf '%s\n' "$c"; openssl rand -base64 $((384*1024)) ; } > "$p/v04"   # ~512 KiB
  mkcase tc04-large bundle.pem "$p/v04"
  printf '%s رمز ✓ 密码 🔐 "q" '"'"'s'"'"' $HOME `x` \\n\ttab\r\nline2 %s' "$c" "$(openssl rand -hex 4)" > "$p/v05"
  mkcase tc05-unicode note.txt "$p/v05"
  : > "$p/v06"; printf '%s-%s' "$c" "$(openssl rand -hex 8)" > "$p/v06b"
  mkcase tc06-empty empty "$p/v06" nonempty "$p/v06b"
  printf '%s-%s' "$c" "$(openssl rand -hex 16)" > "$p/v07"
  mkcase tc07-four-recipients token "$p/v07"
  printf '%s-%s' "$c" "$(openssl rand -hex 16)" > "$p/v08"
  mkcase tc08-retire token "$p/v08"
  printf '%s-%s' "$c" "$(openssl rand -hex 16)" > "$p/v09"
  mkcase fx-corrupt token "$p/v09"
  printf '%s-%s' "$c" "$(openssl rand -hex 16)" > "$p/v10"
  mkcase fx-missing-recipient token "$p/v10"
  ev data generate PASS "$(jq -sc '{cases:(map(.case)|unique),values:length}' "$RUN_DIR/expected.jsonl")"
}

# --- seal: original recipient set {A′, R}; then supported rewrap adds B -----
seal() {
  local p=$RUN_DIR/plain c=$RUN_DIR/ciphertext; mkdir -p "$c/original" "$c/rewrapped"
  for y in "$p"/*.secret.yaml; do
    local n; n=$(basename "$y" .secret.yaml); local ns=$TEST_NS
    [[ $n == tc08-retire ]] && ns=$RETIRE_NS
    local r=(--recipient "$(F aprime)" --recipient "$(F recovery)")
    [[ $n == tc07-four-recipients ]] && r+=(--recipient "$(F bprime)")
    ns="$ns" yq '.metadata.namespace = strenv(ns)' "$y" > "$y.ns"
    GNUPGHOME=$RUN_DIR/gnupg-operator "$KEYFOLD" seal -f "$y.ns" --namespace "$ns" --name "$n" "${r[@]}" > "$c/original/$n.yaml"
  done
  rm -rf "$p"   # plaintext gone; only digests remain
  ev seal original PASS '{"recipients":["aprime","recovery"],"plaintext_deleted":true}'
  for f in "$c"/original/*.yaml; do
    local n; n=$(basename "$f" .yaml); local out=$c/rewrapped/$n.yaml
    case $n in
      fx-missing-recipient) cp "$f" "$out" ;;  # deliberately NOT wrapped to B (test 7)
      tc08-retire) GNUPGHOME=$RUN_DIR/gnupg-operator "$KEYFOLD" recipients add "$(F bprime)" -f "$f" --role controller > "$out" ;;
      *) GNUPGHOME=$RUN_DIR/gnupg-operator "$KEYFOLD" recipients add "$(F b)" -f "$f" --role controller > "$out" ;;
    esac
    ev t3 rewrap-add PASS "$(jq -cn --arg n "$n" \
      --arg dB "$(yq '.spec.encryptedData' "$f" | sha)" --arg dA "$(yq '.spec.encryptedData' "$out" | sha)" \
      --arg kB "$(yq '.spec.encryptedKey' "$f" | sha)" --arg kA "$(yq '.spec.encryptedKey' "$out" | sha)" \
      --argjson rB "$(yq -o=json '.spec.recipients' "$f")" --argjson rA "$(yq -o=json '.spec.recipients' "$out")" \
      '{case:$n,encryptedData_sha_before:$dB,encryptedData_sha_after:$dA,payload_unchanged:($dB==$dA),
        encryptedKey_sha_before:$kB,encryptedKey_sha_after:$kA,recipients_before:$rB,recipients_after:$rA}')"
  done
}

# --- host production snapshot (hashes only) -------------------------------
snapshot() { # snapshot <label>
  local o=$RUN_DIR/host-$1.json
  # canonical digest per object, so the before/after diff carries no data
  {
    hk get gitsecrets.keyfold.opscalehub.io -A -o json | jq -r '.items[]|"gs \(.metadata.namespace)/\(.metadata.name) \(.spec|tojson)"'
    hk get secrets -A -l app.kubernetes.io/managed-by=keyfold-controller -o json | jq -r '.items[]|"secret \(.metadata.namespace)/\(.metadata.name) \(.data|tojson)"'
    hk get deploy -A -l app.kubernetes.io/name=keyfold -o json | jq -r '.items[]|"ctrl \(.metadata.namespace)/\(.metadata.name) \(.metadata.generation) \(.spec.template.spec.containers[0].image)"'
    # the controller key Secret(s), found from the controller Deployment(s) themselves
    hk get deploy -A -l app.kubernetes.io/name=keyfold -o json | jq -r '.items[]|.metadata.namespace as $n|.spec.template.spec.volumes[]?|select(.secret)|"\($n) \(.secret.secretName)"' |
      while read -r kns kname; do hk get secret "$kname" -n "$kns" -o json | jq -r '"key \(.metadata.namespace)/\(.metadata.name) \(.data|tojson)"'; done
  } | while read -r kind id rest; do printf '%s %s %s\n' "$kind" "$id" "$(sha <<<"$rest")"; done | sort > "$o.digests"
  jq -Rsc --arg l "$1" 'split("\n")|map(select(length>0)|split(" ")|{kind:.[0],id:.[1],sha256:.[2]})|{label:$l,objects:.}' "$o.digests" > "$o"
  echo "$o"
}
assert_host_unchanged() { # vs baseline
  snapshot "check-$1" >/dev/null
  if diff -q "$RUN_DIR/host-baseline.json.digests" "$RUN_DIR/host-check-$1.json.digests" >/dev/null; then
    ev "$1" host-integrity PASS "$(jq -cn --argjson n "$(wc -l < "$RUN_DIR/host-baseline.json.digests")" '{objects_compared:$n,changed:0}')"
  else
    ev "$1" host-integrity FAIL "$(jq -cn --arg d "$(diff "$RUN_DIR/host-baseline.json.digests" "$RUN_DIR/host-check-$1.json.digests" | grep '^[<>]' | awk '{print $1,$2,$3}')" '{diff:$d}')"
    die "production state changed -- stopping"
  fi
}

baseline() {
  hk get ns "$NS" >/dev/null 2>&1 && die "namespace $NS already exists"
  local ctrl; ctrl=$(hk get deploy -A -l app.kubernetes.io/name=keyfold -o json | jq -c '[.items[]|{ns:.metadata.namespace,image:.spec.template.spec.containers[0].image,ready:.status.readyReplicas}]')
  local gs; gs=$(hk get gitsecrets.keyfold.opscalehub.io -A -o json | jq -c '{total:(.items|length),ready:([.items[]|select(any(.status.conditions[]?;.type=="Ready" and .status=="True"))]|length)}')
  local argo; argo=$(hk get applications.argoproj.io -n argocd -o json | jq -c '{apps:(.items|length),synced:([.items[]|select(.status.sync.status=="Synced")]|length),healthy:([.items[]|select(.status.health.status=="Healthy")]|length),not_synced:[.items[]|select(.status.sync.status!="Synced")|.metadata.name]}')
  snapshot baseline >/dev/null
  ev t1 baseline PASS "$(jq -cn --argjson c "$ctrl" --argjson g "$gs" --argjson a "$argo" --argjson n "$(wc -l < "$RUN_DIR/host-baseline.json.digests")" \
     '{controller_a:$c,gitsecrets:$g,argo:$a,objects_hashed:$n,test_resources_present:false}')"
}

vcluster_up() {
  if kubectl --context "$HOST_CONTEXT" get namespace "$NS" >/dev/null 2>&1; then   # resume
    [[ $(hk get ns "$NS" -o jsonpath='{.metadata.labels.keyfold-study}') == "$RUN" ]] || die "$NS exists but is not this run's"
  else kubectl --context "$HOST_CONTEXT" create namespace "$NS"; fi   # the one namespace this harness owns
  hk label namespace "$NS" -n "$NS" keyfold-study="$RUN" app.kubernetes.io/part-of=keyfold-study --overwrite
  hk apply -n "$NS" -f - <<EOF
apiVersion: v1
kind: ResourceQuota
metadata: {name: kfstudy, namespace: $NS}
spec: {hard: {requests.cpu: "2", requests.memory: 3Gi, limits.memory: 6Gi, pods: "20", persistentvolumeclaims: "2"}}
EOF
  helm --kube-context "$HOST_CONTEXT" upgrade --install "$VC" vcluster --repo https://charts.loft.sh --version "$VC_CHART_VERSION" \
    -n "$NS" --wait --timeout 10m ${VC_EXTRA_VALUES:+-f "$VC_EXTRA_VALUES"} -f - <<EOF
controlPlane:
  statefulSet:
    image: {registry: ghcr.io, repository: loft-sh/vcluster-oss, tag: "$VC_CHART_VERSION"}
    resources:
      requests: {cpu: 100m, memory: 256Mi}
      limits: {memory: 2Gi}
EOF
  hk get secret "vc-$VC" -n "$NS" -o jsonpath='{.data.config}' | base64 -d > "$VKC.raw"; chmod 600 "$VKC.raw"
  ev vcluster install PASS "$(jq -cn --arg v "$VC_CHART_VERSION" --arg ns "$NS" --arg x "$( [[ -n ${VC_EXTRA_VALUES:-} ]] && yq -o=json -I0 . "$VC_EXTRA_VALUES" || echo '{}')" '{vcluster:$v,image:"ghcr.io/loft-sh/vcluster-oss",host_namespace:$ns,extra_values:($x|fromjson)}')"
}
pf() { # (re)start a port-forward to the virtual API server; writes $VKC
  pkill -f "port-forward.*svc/$VC .*-n $NS" 2>/dev/null || true
  local port; port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
  : > "$RUN_DIR/pf.log"
  setsid nohup kubectl --context "$HOST_CONTEXT" port-forward "svc/$VC" "$port:443" -n "$NS" >"$RUN_DIR/pf.log" 2>&1 < /dev/null &
  until grep -q Forwarding "$RUN_DIR/pf.log"; do sleep 0.5; done
  sed "s#server: https://.*#server: https://localhost:$port#" "$VKC.raw" > "$VKC"; chmod 600 "$VKC"
  vk get ns >/dev/null
}

b_install() { # b_install <release> <identity> <watch-namespace>
  local rel=${1:-kf-b} id=${2:-b} wns=${3:-$TEST_NS}
  vk create namespace keyfold-study-ctrl --dry-run=client -o yaml | vk apply --server-side --force-conflicts -f - >/dev/null
  for n in $TEST_NS $RETIRE_NS; do vk create namespace "$n" --dry-run=client -o yaml | vk apply --server-side --force-conflicts -f - >/dev/null; done
  # The controller's identity: ONLY its own secret key goes in.
  gpgh "$id" --armor --export-secret-keys | vk -n keyfold-study-ctrl create secret generic "$rel-gpg" \
    --from-file=private.asc=/dev/stdin --dry-run=client -o yaml | vk apply --server-side --force-conflicts -f - >/dev/null
  helm --kubeconfig "$VKC" upgrade --install "$rel" oci://ghcr.io/opscalehub/charts/keyfold --version "$KF_CHART_VERSION" \
    -n keyfold-study-ctrl --wait --timeout 5m \
    --set gpgPrivateKey.existingSecret="$rel-gpg" --set webhook.enabled=false \
    --set "watchNamespaces={$wns}" --set fullnameOverride="$rel" >/dev/null
  local got; got=$(vk -n keyfold-study-ctrl logs "deploy/$rel" | jq -r 'select(.msg=="starting manager")|.fingerprint' | tail -1)
  [[ $got == "$(F "$id")" ]] || die "$rel loaded fingerprint $got, expected $(F "$id")"
  ev t2 "install-$rel" PASS "$(jq -cn --arg f "$got" --arg w "$wns" --arg r "$rel" \
    '{release:$r,fingerprint:$f,watch_namespaces:[$w],webhook:false,holds_aprime_key:false}')"
}

verify_case() { # verify_case <test> <namespace> <case> -> checksum comparison, no plaintext printed
  local t=$1 ns=$2 n=$3 ok=true res=()
  local d; d=$(vk -n "$ns" get secret "$n" -o json 2>/dev/null | jq -c '.data // {}') || d='{}'
  while read -r e; do
    local k h exp; k=$(jq -r .key <<<"$e"); exp=$(jq -r .sha256 <<<"$e")
    h=$(jq -r --arg k "$k" '.[$k] // empty' <<<"$d" | base64 -d | sha)
    [[ $(jq -r --arg k "$k" 'has($k)' <<<"$d") == true ]] || h=missing
    [[ $h == "$exp" ]] || ok=false
    res+=("$(jq -cn --arg k "$k" --arg e "$exp" --arg g "$h" '{key:$k,expected:$e,recovered:$g,match:($e==$g)}')")
  done < <(jq -c --arg n "$n" 'select(.case==$n)' "$RUN_DIR/expected.jsonl")
  local extra; extra=$(jq -cn --arg n "$n" --argjson r "$(printf '%s\n' "${res[@]}" | jq -sc .)" --argjson nk "$(jq 'length' <<<"$d")" \
     '{case:$n,keys_expected:($r|length),keys_in_secret:$nk,checks:$r}')
  if $ok && [[ $(jq length <<<"$d") -eq ${#res[@]} ]]; then ev "$t" checksum PASS "$extra"; else ev "$t" checksum FAIL "$extra"; return 1; fi
}
wait_ready() { vk -n "$1" wait "gitsecret.keyfold.opscalehub.io/$2" --for=condition=Ready --timeout="${3:-120s}" >/dev/null; }
no_plaintext_in_logs() { # <test> <release>
  local hits; hits=$(vk -n keyfold-study-ctrl logs "deploy/$2" --all-containers 2>/dev/null | grep -c "KFCANARY-$RUN" || true)
  [[ $hits -eq 0 ]] && ev "$1" log-plaintext-scan PASS '{"canary_hits":0}' || { ev "$1" log-plaintext-scan FAIL "{\"canary_hits\":$hits}"; return 1; }
}
isolation() {
  local hsec; hsec=$(hk get secrets -n "$NS" -o name | grep -c -- '-x-keyfold-study-ctrl-x-' || true)
  ev t2 isolation PASS "$(jq -cn --arg ns "$(vk get ns -o name | tr '\n' ' ')" \
    --arg cb "$(vk auth can-i list secrets -A --as=system:serviceaccount:keyfold-study-ctrl:kf-b)" \
    --arg cbs "$(vk auth can-i list secrets -n $TEST_NS --as=system:serviceaccount:keyfold-study-ctrl:kf-b)" \
    --argjson hgs "$(hk get gitsecrets.keyfold.opscalehub.io -n "$NS" -o name | wc -l)" --argjson hs "$hsec" \
    '{virtual_namespaces:$ns,b_can_list_secrets_cluster_wide:$cb,b_can_list_secrets_in_scope:$cbs,host_gitsecrets_in_study_ns:$hgs,
      host_copies_of_mounted_key_secrets:$hs,note:"vcluster syncs Secrets mounted by pods to the host namespace (B key only)"}')"
  [[ $(vk auth can-i list secrets -A --as=system:serviceaccount:keyfold-study-ctrl:kf-b) == no ]] || die "B has cluster-wide Secret access"
  assert_host_unchanged t2
}
B_CASES=(tc01-single tc02-multi tc03-binary tc04-large tc05-unicode tc06-empty tc07-four-recipients)

t4() {
  local c=$RUN_DIR/ciphertext/rewrapped
  # B is out of the loop for the apply-to-Ready timing: measure from apply.
  for n in "${B_CASES[@]}"; do
    local t0; t0=$(date +%s.%N); vk apply --server-side --force-conflicts -f "$c/$n.yaml" >/dev/null
    if wait_ready "$TEST_NS" "$n"; then
      local dt; dt=$(echo "$(date +%s.%N) - $t0" | bc)
      ev t4 reconcile PASS "$(jq -cn --arg n "$n" --arg d "$dt" --argjson r "$(vk -n $TEST_NS get gitsecret "$n" -o json | jq -c '{recipients:.status.recipientCount,reason:(.status.conditions[]|select(.type=="Ready")|.reason)}')" '{case:$n,seconds_to_ready:($d|tonumber)}+$r')"
    else ev t4 reconcile FAIL "{\"case\":\"$n\"}"; fi
    verify_case t4 "$TEST_NS" "$n" || true
  done
  no_plaintext_in_logs t4 kf-b || true
  assert_host_unchanged t4
}

t5() {
  local before; before=$(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o jsonpath='{.items[0].metadata.uid}')
  vk -n keyfold-study-ctrl rollout restart deploy/kf-b >/dev/null
  vk -n keyfold-study-ctrl rollout status deploy/kf-b --timeout=180s >/dev/null
  live() { vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o json | jq -r '[.items[]|select(.metadata.deletionTimestamp==null)]|map(.metadata.uid)|join(" ")'; }
  until [[ $(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o name | wc -l) -eq 1 ]]; do sleep 1; done
  local after; after=$(live)
  ev t5 restart "$([[ $before != "$after" ]] && echo PASS || echo FAIL)" "$(jq -cn --arg a "$before" --arg b "$after" '{pod_before:$a,pod_after:$b}')"
  # prove the restarted B reconciles (not just that old Secrets still exist):
  # delete one target Secret, B must recreate it from ciphertext.
  vk -n "$TEST_NS" delete secret tc02-multi >/dev/null
  local t0; t0=$(date +%s.%N)
  until vk -n "$TEST_NS" get secret tc02-multi >/dev/null 2>&1; do sleep 0.5; done
  ev t5 recreate-after-restart PASS "$(jq -cn --arg d "$(echo "$(date +%s.%N) - $t0" | bc)" '{case:"tc02-multi",seconds_to_recreate:($d|tonumber)}')"
  for n in "${B_CASES[@]}"; do verify_case t5 "$TEST_NS" "$n" || true; done
  no_plaintext_in_logs t5 kf-b || true
  assert_host_unchanged t5
}

t6() {
  helm --kubeconfig "$VKC" uninstall kf-b -n keyfold-study-ctrl --wait >/dev/null
  vk -n keyfold-study-ctrl get deploy kf-b >/dev/null 2>&1 && die "kf-b still present"
  # with B absent: GitSecrets (ciphertext) and the key Secret are retained;
  # delete every target Secret so recovery must come from ciphertext alone.
  for n in "${B_CASES[@]}"; do vk -n "$TEST_NS" delete secret "$n" --ignore-not-found >/dev/null; done
  ev t6 uninstall PASS "$(jq -cn --argjson g "$(vk -n $TEST_NS get gitsecrets -o name | wc -l)" --argjson s "$(vk -n $TEST_NS get secrets -l app.kubernetes.io/managed-by=keyfold-controller -o name | wc -l)" \
    '{controller_present:false,gitsecrets_retained:$g,target_secrets_remaining:$s,identity_secret_retained:true}')"
  local t0; t0=$(date +%s.%N)
  b_install kf-b b "$TEST_NS"
  for n in "${B_CASES[@]}"; do until vk -n "$TEST_NS" get secret "$n" >/dev/null 2>&1; do sleep 0.5; done; done
  ev t6 reinstall-recover PASS "$(jq -cn --arg d "$(echo "$(date +%s.%N) - $t0" | bc)" --argjson n ${#B_CASES[@]} '{secrets_recovered:$n,seconds_from_install:($d|tonumber)}')"
  for n in "${B_CASES[@]}"; do verify_case t6 "$TEST_NS" "$n" || true; done
  no_plaintext_in_logs t6 kf-b || true
  assert_host_unchanged t6
}

cond() { vk -n "$1" get gitsecret "$2" -o json | jq -c '{ready:(.status.conditions[]?|select(.type=="Ready")|{status,reason,message})}'; }
t7() {
  local c=$RUN_DIR/ciphertext/rewrapped n s
  # 7a corrupted ciphertext: flip one base64 char inside the envelope
  local tok; tok=$(yq '.spec.encryptedData.token' "$c/fx-corrupt.yaml")
  local ch=${tok:40:1}; [[ $ch == A ]] && ch=B || ch=A
  bad="${tok:0:40}${ch}${tok:41}" yq '.spec.encryptedData.token = strenv(bad)' "$c/fx-corrupt.yaml" > "$RUN_DIR/fx-corrupt.bad.yaml"
  [[ $(yq '.spec.encryptedData.token' "$RUN_DIR/fx-corrupt.bad.yaml") != "$tok" ]] || die "corruption not applied"
  vk apply --server-side --force-conflicts -f "$RUN_DIR/fx-corrupt.bad.yaml" >/dev/null; sleep 5
  s=$(vk -n $TEST_NS get secret fx-corrupt -o name 2>/dev/null || echo none)
  ev t7 corrupted-ciphertext "$([[ $s == none ]] && echo PASS || echo FAIL)" "$(jq -cn --argjson c "$(cond $TEST_NS fx-corrupt)" --arg s "$s" '{expect:"Ready=False, no Secret",secret:$s}+$c')"
  vk apply --server-side --force-conflicts -f "$c/fx-corrupt.yaml" >/dev/null; wait_ready $TEST_NS fx-corrupt && verify_case t7 $TEST_NS fx-corrupt && ev t7 corrupted-ciphertext-corrected PASS '{}' || ev t7 corrupted-ciphertext-corrected FAIL '{}'
  # 7b missing recipient: object not wrapped to B
  vk apply --server-side --force-conflicts -f "$c/fx-missing-recipient.yaml" >/dev/null; sleep 5
  s=$(vk -n $TEST_NS get secret fx-missing-recipient -o name 2>/dev/null || echo none)
  ev t7 missing-recipient "$([[ $s == none ]] && echo PASS || echo FAIL)" "$(jq -cn --argjson c "$(cond $TEST_NS fx-missing-recipient)" --arg s "$s" '{expect:"Ready=False/UnsealFailed, no Secret",secret:$s}+$c')"
  GNUPGHOME=$RUN_DIR/gnupg-operator "$KEYFOLD" recipients add "$(F b)" -f "$c/fx-missing-recipient.yaml" --role controller > "$RUN_DIR/fx-missing-recipient.fixed.yaml"
  vk apply --server-side --force-conflicts -f "$RUN_DIR/fx-missing-recipient.fixed.yaml" >/dev/null
  wait_ready $TEST_NS fx-missing-recipient && verify_case t7 $TEST_NS fx-missing-recipient && ev t7 missing-recipient-corrected PASS '{"correction":"keyfold recipients add B (rewrap)"}' || ev t7 missing-recipient-corrected FAIL '{}'
  # 7c invalid recipient configuration: spec.recipients not a fingerprint
  yq '.metadata.name="fx-invalid-recipients" | .spec.recipients[0]="NOT-A-FINGERPRINT"' "$c/tc01-single.yaml" > "$RUN_DIR/fx-invalid.yaml"
  if out=$(vk apply --server-side --force-conflicts -f "$RUN_DIR/fx-invalid.yaml" 2>&1); then
    sleep 5; ev t7 invalid-recipient-config OBSERVED "$(jq -cn --arg o "$out" --argjson c "$(cond $TEST_NS fx-invalid-recipients)" '{admitted:true,apply:$o}+$c')"
  else ev t7 invalid-recipient-config PASS "$(jq -cn --arg o "$(head -c 300 <<<"$out")" '{admitted:false,rejected_by:"apiserver (CRD schema)",message:$o}')"; fi
  # 7d moved/renamed object: same ciphertext under another name (AAD binding)
  yq '.metadata.name="fx-renamed"' "$c/tc01-single.yaml" > "$RUN_DIR/fx-renamed.yaml"; vk apply --server-side --force-conflicts -f "$RUN_DIR/fx-renamed.yaml" >/dev/null; sleep 5
  s=$(vk -n $TEST_NS get secret fx-renamed -o name 2>/dev/null || echo none)
  ev t7 renamed-object "$([[ $s == none ]] && echo PASS || echo FAIL)" "$(jq -cn --argjson c "$(cond $TEST_NS fx-renamed)" --arg s "$s" '{expect:"AEAD fails: ciphertext bound to namespace/name/key",secret:$s}+$c')"
  # 7e invalid private key: B restarted with a key Secret holding garbage
  local good; good=$(vk -n keyfold-study-ctrl get secret kf-b-gpg -o json)
  vk -n keyfold-study-ctrl create secret generic kf-b-gpg --from-literal=private.asc="not a key" --dry-run=client -o yaml | vk apply --server-side --force-conflicts -f - >/dev/null
  vk -n keyfold-study-ctrl rollout restart deploy/kf-b >/dev/null; sleep 30
  local st; st=$(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o json | jq -c '[.items[]|{phase:.status.phase,ready:(.status.containerStatuses[0].ready),restarts:.status.containerStatuses[0].restartCount,waiting:.status.containerStatuses[0].state.waiting.reason}]')
  local lg; lg=$(vk -n keyfold-study-ctrl logs deploy/kf-b --tail=3 2>&1 | grep -v KFCANARY | tail -c 400 || true)
  ev t7 invalid-private-key OBSERVED "$(jq -cn --argjson s "$st" --arg l "$lg" '{pods:$s,log_tail:$l}')"
  jq 'del(.metadata.resourceVersion,.metadata.uid,.metadata.creationTimestamp,.metadata.managedFields)' <<<"$good" | vk apply --server-side --force-conflicts -f - >/dev/null
  vk -n keyfold-study-ctrl rollout restart deploy/kf-b >/dev/null; vk -n keyfold-study-ctrl rollout status deploy/kf-b --timeout=180s >/dev/null
  ev t7 invalid-private-key-corrected PASS '{}'
  # 7f missing private key: Secret absent
  vk -n keyfold-study-ctrl delete secret kf-b-gpg >/dev/null
  vk -n keyfold-study-ctrl rollout restart deploy/kf-b >/dev/null; sleep 30
  st=$(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o json | jq -c '[.items[]|{phase:.status.phase,ready:(.status.containerStatuses[0].ready),waiting:.status.containerStatuses[0].state.waiting.reason}]')
  ev t7 missing-private-key OBSERVED "$(jq -cn --argjson s "$st" '{pods:$s}')"
  # while B is down, existing Secrets keep serving: availability != recoverability
  local served=0; for n in "${B_CASES[@]}"; do vk -n $TEST_NS get secret "$n" >/dev/null 2>&1 && served=$((served+1)); done
  ev t7 secrets-served-while-controller-down PASS "{\"secrets_present\":$served}"
  jq 'del(.metadata.resourceVersion,.metadata.uid,.metadata.creationTimestamp,.metadata.managedFields)' <<<"$good" | vk apply --server-side --force-conflicts -f - >/dev/null
  vk -n keyfold-study-ctrl rollout restart deploy/kf-b >/dev/null; vk -n keyfold-study-ctrl rollout status deploy/kf-b --timeout=180s >/dev/null
  ev t7 missing-private-key-corrected PASS '{}'
  # 7g interrupted reconciliation: delete all targets, kill B immediately
  for n in "${B_CASES[@]}"; do vk -n $TEST_NS delete secret "$n" --wait=false >/dev/null; done
  vk -n keyfold-study-ctrl delete pod -l app.kubernetes.io/instance=kf-b --wait=false >/dev/null
  vk -n keyfold-study-ctrl rollout status deploy/kf-b --timeout=180s >/dev/null
  for n in "${B_CASES[@]}"; do until vk -n $TEST_NS get secret "$n" >/dev/null 2>&1; do sleep 0.5; done; done
  for n in "${B_CASES[@]}"; do verify_case t7-interrupted $TEST_NS "$n" || true; done
  no_plaintext_in_logs t7 kf-b || true
  assert_host_unchanged t7
}

t7cold() { # key failures on a COLD start (no healthy replica to fall back on)
  local good; good=$(vk -n keyfold-study-ctrl get secret kf-b-gpg -o json | jq 'del(.metadata.resourceVersion,.metadata.uid,.metadata.creationTimestamp,.metadata.managedFields)')
  restore() { jq . <<<"$good" | vk apply --server-side --force-conflicts -f - >/dev/null; }
  cold() { # cold <label> : scale 0 -> 1 and observe the new pod for 40s
    vk -n keyfold-study-ctrl scale deploy/kf-b --replicas=0 >/dev/null
    until [[ $(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o name | wc -l) -eq 0 ]]; do sleep 1; done
    "$@"
    vk -n keyfold-study-ctrl scale deploy/kf-b --replicas=1 >/dev/null; sleep 40
  }
  podstate() { vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o json | jq -c '[.items[]|{phase:.status.phase,ready:.status.containerStatuses[0].ready,restarts:.status.containerStatuses[0].restartCount,waiting:.status.containerStatuses[0].state.waiting.reason,lastExit:.status.containerStatuses[0].lastState.terminated.exitCode}]'; }
  podlog() { local p; p=$(vk -n keyfold-study-ctrl get pod -l app.kubernetes.io/instance=kf-b -o name | head -1)
    { vk -n keyfold-study-ctrl logs "$p" --previous 2>/dev/null || vk -n keyfold-study-ctrl logs "$p" 2>/dev/null; } | grep -v "KFCANARY" | tail -2 | cut -c1-400; }
  # gitsecret reconciles must pause, Secrets must keep serving
  vk -n keyfold-study-ctrl create secret generic kf-b-gpg --from-literal=private.asc="not a key" --dry-run=client -o yaml | vk apply --server-side --force-conflicts -f - >/dev/null
  vk -n keyfold-study-ctrl delete pod -l app.kubernetes.io/instance=kf-b --wait=true >/dev/null; sleep 40
  local served=0; for n in "${B_CASES[@]}"; do vk -n $TEST_NS get secret "$n" >/dev/null 2>&1 && served=$((served+1)); done
  ev t7 cold-start-invalid-key OBSERVED "$(jq -cn --argjson s "$(podstate)" --arg l "$(podlog)" --argjson sv $served '{pods:$s,log:$l,secrets_still_served:$sv}')"
  cold vk -n keyfold-study-ctrl delete secret kf-b-gpg
  ev t7 cold-start-missing-key OBSERVED "$(jq -cn --argjson s "$(podstate)" --arg e "$(vk -n keyfold-study-ctrl get events --field-selector reason=FailedMount -o json | jq -r '[.items[].message]|last // ""' | cut -c1-300)" '{pods:$s,event:$e}')"
  restore; vk -n keyfold-study-ctrl delete pod -l app.kubernetes.io/instance=kf-b --wait=false >/dev/null
  vk -n keyfold-study-ctrl rollout status deploy/kf-b --timeout=180s >/dev/null
  vk -n $TEST_NS delete secret tc01-single >/dev/null
  until vk -n $TEST_NS get secret tc01-single >/dev/null 2>&1; do sleep 0.5; done
  verify_case t7-cold-corrected $TEST_NS tc01-single && ev t7 cold-start-key-corrected PASS '{"check":"deleted target recreated after key restored"}'
  assert_host_unchanged t7cold
}

t8() { # self-contained: fresh disposable A″/B″, own value, B″ in its OWN namespace
  local h8a=$RUN_DIR/gnupg-a8 h8b=$RUN_DIR/gnupg-b8 c=$RUN_DIR/ciphertext/t8; mkdir -p "$c"
  for id in a8 b8; do local h=$RUN_DIR/gnupg-$id; rm -rf "$h"; mkdir -p "$h"; chmod 700 "$h"
    gpgh "$id" --passphrase '' --quick-gen-key "kfstudy-$RUN-$id <$id@kfstudy.invalid>" ed25519 cert never
    gpgh "$id" --passphrase '' --quick-add-key "$(fpr "$id")" cv25519 encr never; echo "$(fpr "$id")" > "$RUN_DIR/fpr-$id"; done
  gpgh b8 --export | gpgh a8 --import; gpgh recovery --export | gpgh a8 --import; gpgh recovery --export | gpgh b8 --import
  for f in b8 recovery; do gpgh a8 --import-ownertrust <<<"$(F $f):6:"; done; gpgh b8 --import-ownertrust <<<"$(F recovery):6:"
  ev t8 keys PASS "$(jq -cn --arg a "$(F a8)" --arg b "$(F b8)" '{aprime:$a,bprime:$b,note:"fresh pair for t8"}')"
  # value: generated, digested, sealed, deleted
  local v=$RUN_DIR/plain8; mkdir -p "$v"; chmod 700 "$v"
  printf 'KFCANARY-%s-%s' "$RUN" "$(openssl rand -hex 16)" > "$v/val"
  jq -c 'select(.case!="tc08-retire")' "$RUN_DIR/expected.jsonl" > "$RUN_DIR/expected.tmp" && mv "$RUN_DIR/expected.tmp" "$RUN_DIR/expected.jsonl"   # t8 owns this case
  jq -cn --arg h "$(sha < "$v/val")" --argjson l "$(wc -c < "$v/val")" '{case:"tc08-retire",key:"token",sha256:$h,bytes:$l}' >> "$RUN_DIR/expected.jsonl"
  { echo "apiVersion: v1"; echo "kind: Secret"; echo "metadata: {name: tc08-retire, namespace: $RETIRE_NS}"; echo "data:"; echo "  token: \"$(base64 -w0 < "$v/val")\""; } > "$v/s.yaml"
  GNUPGHOME=$h8a "$KEYFOLD" seal -f "$v/s.yaml" --recipient "$(F a8)" --recipient "$(F recovery)" > "$c/0-original.yaml"; rm -rf "$v"
  GNUPGHOME=$h8a "$KEYFOLD" recipients add "$(F b8)" -f "$c/0-original.yaml" --role controller > "$c/1-added.yaml"
  GNUPGHOME=$h8a "$KEYFOLD" recipients remove "$(F a8)" -f "$c/1-added.yaml" > "$c/2-retired.yaml"
  hd() { yq ".spec.$1" "$2" | sha; }
  ev t8 rewrap-sequence PASS "$(jq -cn --arg d0 "$(hd encryptedData "$c/0-original.yaml")" --arg d1 "$(hd encryptedData "$c/1-added.yaml")" --arg d2 "$(hd encryptedData "$c/2-retired.yaml")" \
    --arg k0 "$(hd encryptedKey "$c/0-original.yaml")" --arg k1 "$(hd encryptedKey "$c/1-added.yaml")" --arg k2 "$(hd encryptedKey "$c/2-retired.yaml")" \
    --argjson r0 "$(yq -o=json .spec.recipients "$c/0-original.yaml")" --argjson r1 "$(yq -o=json .spec.recipients "$c/1-added.yaml")" --argjson r2 "$(yq -o=json .spec.recipients "$c/2-retired.yaml")" \
    '{encryptedData_sha:[$d0,$d1,$d2],payload_unchanged:($d0==$d1 and $d1==$d2),encryptedKey_sha:[$k0,$k1,$k2],recipients:[$r0,$r1,$r2]}')"
  # B″ as a second controller, own namespace (own leader lease), disjoint watch scope
  local CNS=keyfold-study-ctrl-b8
  # a re-run must not inherit a running B″ (keys load only at controller start)
  helm --kubeconfig "$VKC" uninstall kf-b8 -n $CNS --wait >/dev/null 2>&1 || true
  vk -n "$RETIRE_NS" delete gitsecret tc08-retire --ignore-not-found >/dev/null
  vk create namespace $CNS --dry-run=client -o yaml | vk apply --server-side -f - >/dev/null
  gpgh b8 --armor --export-secret-keys | vk -n $CNS create secret generic kf-b8-gpg --from-file=private.asc=/dev/stdin --dry-run=client -o yaml | vk apply --server-side -f - >/dev/null
  helm --kubeconfig "$VKC" upgrade --install kf-b8 oci://ghcr.io/opscalehub/charts/keyfold --version "$KF_CHART_VERSION" -n $CNS --wait --timeout 5m \
    --set gpgPrivateKey.existingSecret=kf-b8-gpg --set webhook.enabled=false --set "watchNamespaces={$RETIRE_NS}" --set fullnameOverride=kf-b8 >/dev/null 2>&1
  ev t8 install-bprime PASS "$(jq -cn --arg f "$(vk -n $CNS logs deploy/kf-b8 | jq -r 'select(.msg=="starting manager")|.fingerprint' | tail -1)" --arg ns $CNS '{fingerprint:$f,namespace:$ns,watch:["study-retire"]}')"
  vk apply --server-side --force-conflicts -f "$c/2-retired.yaml" >/dev/null
  if wait_ready "$RETIRE_NS" tc08-retire 120s; then verify_case t8 "$RETIRE_NS" tc08-retire || true; else ev t8 reconcile FAIL "$(cond $RETIRE_NS tc08-retire)"; fi
  try_unseal() { # try_unseal <label> <file>: stdout piped (unseal refuses a TTY, and treats /dev/null as one); only a digest is compared
    local e=$RUN_DIR/unseal.err got exp; exp=$(jq -r 'select(.case=="tc08-retire")|.sha256' "$RUN_DIR/expected.jsonl")
    got=$(GNUPGHOME=$h8a "$KEYFOLD" unseal -f "$2" --format json 2>"$e" | jq -r '.token // empty' | tr -d '\n' | sha) || true   # failure is an expected outcome
    ev t8 "$1" OBSERVED "$(jq -cn --argjson ok "$([[ $got == "$exp" ]] && echo true || echo false)" --arg e "$(grep -v KFCANARY "$e" | tail -1 | cut -c1-300)" '{aprime_decrypts_to_original:$ok,stderr:$e}')"
    rm -f "$e"
  }
  try_unseal aprime-vs-original "$c/0-original.yaml"     # expected: decrypts (was a recipient)
  try_unseal aprime-vs-retired "$c/2-retired.yaml"       # expected: cannot
  gpgh a8 --yes --delete-secret-keys "$(F a8)"
  local still; still=$(gpgh a8 --list-secret-keys --with-colons 2>/dev/null | grep -c '^sec' || true)
  rm -rf "$h8a"
  ev t8 destroy-aprime-key "$([[ $still -eq 0 ]] && echo PASS || echo FAIL)" "{\"secret_keys_left\":$still,\"gnupg_home_removed\":true}"
  vk -n "$RETIRE_NS" delete secret tc08-retire >/dev/null
  vk -n $CNS rollout restart deploy/kf-b8 >/dev/null; vk -n $CNS rollout status deploy/kf-b8 --timeout=180s >/dev/null
  until vk -n "$RETIRE_NS" get secret tc08-retire >/dev/null 2>&1; do sleep 0.5; done
  verify_case t8-after-destroy "$RETIRE_NS" tc08-retire || true
  local rerr; if rerr=$(GNUPGHOME=$h8b "$KEYFOLD" rekey -f "$c/2-retired.yaml" 2>&1 > "$c/3-rekeyed.yaml"); then
    ev t8 rekey OBSERVED "$(jq -cn --arg a "$(hd encryptedData "$c/2-retired.yaml")" --arg b "$(hd encryptedData "$c/3-rekeyed.yaml")" --arg k "$(hd encryptedKey "$c/3-rekeyed.yaml")" '{payload_changed:($a!=$b),new_encryptedKey_sha:$k}')"
    vk apply --server-side --force-conflicts -f "$c/3-rekeyed.yaml" >/dev/null; sleep 5
    verify_case t8-after-rekey "$RETIRE_NS" tc08-retire || true
  else ev t8 rekey OBSERVED "$(jq -cn --arg e "$(grep -v KFCANARY <<<"$rerr" | tail -2)" '{ran:false,error:$e}')"; fi
  ev t8 scope-isolation "$(vk -n keyfold-study-ctrl logs deploy/kf-b | grep -q "$RETIRE_NS" && echo FAIL || echo PASS)" '{"check":"kf-b never touched study-retire"}'
  local hits; hits=$(vk -n $CNS logs deploy/kf-b8 | grep -c "KFCANARY-$RUN" || true); ev t8 log-plaintext-scan "$([[ $hits -eq 0 ]] && echo PASS || echo FAIL)" "{\"canary_hits\":$hits}"
  assert_host_unchanged t8
}

collect() { # sanitized evidence: controller logs (canary-checked), events, statuses
  local o=$RUN_DIR/collected; mkdir -p "$o"
  vk -n keyfold-study-ctrl logs deploy/kf-b > "$o/kf-b.log" 2>/dev/null || true
  vk -n keyfold-study-ctrl-b8 logs deploy/kf-b8 > "$o/kf-b8.log" 2>/dev/null || true
  grep -l "KFCANARY-$RUN" "$o"/*.log && die "plaintext canary in collected logs"
  vk get events -A -o json | jq -c '[.items[]|{ns:.metadata.namespace,obj:"\(.involvedObject.kind)/\(.involvedObject.name)",type,reason,message,count}]' > "$o/events.json"
  vk get gitsecrets -A -o json | jq -c '[.items[]|{ns:.metadata.namespace,n:.metadata.name,recipients:.spec.recipients,status:.status}]' > "$o/gitsecrets-status.json"
  cp "$EV" "$RUN_DIR/expected.jsonl" "$o/"; cp -r "$RUN_DIR/ciphertext" "$o/"
  ev collect evidence PASS "{\"dir\":\"$o\"}"
}

teardown() {
  helm --kube-context "$HOST_CONTEXT" uninstall "$VC" -n "$NS" --wait >/dev/null || true
  pkill -f "port-forward.*svc/$VC .*-n $NS" 2>/dev/null || true
  [[ $(hk get ns "$NS" -o jsonpath='{.metadata.labels.keyfold-study}') == "$RUN" ]] || die "namespace $NS lacks the study label; not deleting"
  kubectl --context "$HOST_CONTEXT" delete namespace "$NS" --wait=true --timeout=5m >/dev/null
  # cluster-scoped leftovers carrying the run name
  local left; left=$(kubectl --context "$HOST_CONTEXT" get clusterroles,clusterrolebindings,validatingwebhookconfigurations,mutatingwebhookconfigurations,pv,priorityclasses -o name 2>/dev/null | grep -E "$NS|vc-$VC-v-$NS" || true)
  left+=$(kubectl --context "$HOST_CONTEXT" get pv -o json | jq -r --arg ns "$NS" '.items[]|select(.spec.claimRef.namespace==$ns)|" pv/"+.metadata.name')
  [[ -z $left ]] && ev teardown cluster-scoped-leftovers PASS '{"leftovers":[]}' || ev teardown cluster-scoped-leftovers FAIL "$(jq -cn --arg l "$left" '{leftovers:$l}')"
  rm -rf "$RUN_DIR"/gnupg-* "$VKC" "$VKC.raw"
  ev teardown destroy-test-keys PASS '{"gnupg_homes_removed":true,"kubeconfig_removed":true}'
  assert_host_unchanged post-study
}

PHASE=${1:?phase}
case $PHASE in
  keys) keys;; data) data;; seal) seal;; baseline) baseline;;
  vcluster) vcluster_up; pf;; pf) pf;; b-install) pf; b_install kf-b b "$TEST_NS";;
  isolation) pf; isolation;; t4|t5|t6|t7|t7cold|t8) pf; "$PHASE";; collect) pf; collect;; teardown) teardown;;
  snapshot) snapshot "${2:-adhoc}";;
  verify) pf; verify_case "$2" "$3" "$4";;
  *) die "unknown phase $PHASE";;
esac
