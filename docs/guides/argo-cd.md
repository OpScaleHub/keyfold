# Argo CD: GitSecret health checks

Argo CD decides whether a resource is *Healthy* or *Degraded* from its
status. A `GitSecret` reports the standard `Ready` condition
([`api/v1alpha1/gitsecret_types.go`](../reference/format.md)), but Argo CD
does not know how to read it: a `GitSecret` that fails to decrypt —
`Ready=False`, e.g. `UnsealFailed` — still shows as **Healthy** in the Argo
CD UI. A Lua [custom health
check](https://argo-cd.readthedocs.io/en/stable/operator-manual/health/#custom-health-checks)
fixes that.

## The health check

```lua
health_status = {}
if obj.status == nil or obj.status.conditions == nil then
  health_status.status = "Progressing"
  health_status.message = "Waiting for the Keyfold controller to reconcile"
  return health_status
end
if obj.metadata.generation ~= obj.status.observedGeneration then
  health_status.status = "Progressing"
  health_status.message = "Waiting for the Keyfold controller to observe the latest spec"
  return health_status
end
for _, condition in ipairs(obj.status.conditions) do
  if condition.type == "Ready" then
    if condition.status == "True" then
      health_status.status = "Healthy"
    else
      health_status.status = "Degraded"
      health_status.message = condition.message
    end
    return health_status
  end
end
health_status.status = "Progressing"
health_status.message = "No Ready condition yet"
return health_status
```

Mapping, and why:

| GitSecret status | Argo CD | Why |
|---|---|---|
| no `status`, or no conditions | Progressing | the controller has not reconciled yet |
| `observedGeneration` behind `metadata.generation` | Progressing | a spec change is still being processed |
| `Ready=True` | Healthy | the target `Secret` matches the encrypted data |
| `Ready=False` (`UnsealFailed`, `TargetConflict`, `ApplyFailed`, …) | Degraded | the condition message is surfaced in the UI |

`UnsealFailed` means the controller cannot decrypt `encryptedKey` — for
example a recipient was removed without a rewrap
([ADR-0004](../adr/0004-rewrap-is-not-revocation.md)) — and the target
`Secret` does not match the object. Surfacing that as *Degraded* is the
whole point of the check.

## Installing it

### Option A: `argocd-cm` (all namespaces)

Add the snippet to `argocd-cm` (the Argo CD config map), then restart
`argo-cd-server` / `argocd-repo-server`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: argocd-cm
  namespace: argocd
data:
  resource.customizations.health.keyfold.opscalehub.io_GitSecret: |
    health_status = {}
    if obj.status == nil or obj.status.conditions == nil then
      health_status.status = "Progressing"
      health_status.message = "Waiting for the Keyfold controller to reconcile"
      return health_status
    end
    if obj.metadata.generation ~= obj.status.observedGeneration then
      health_status.status = "Progressing"
      health_status.message = "Waiting for the Keyfold controller to observe the latest spec"
      return health_status
    end
    for _, condition in ipairs(obj.status.conditions) do
      if condition.type == "Ready" then
        if condition.status == "True" then
          health_status.status = "Healthy"
        else
          health_status.status = "Degraded"
          health_status.message = condition.message
        end
        return health_status
      end
    end
    health_status.status = "Progressing"
    health_status.message = "No Ready condition yet"
    return health_status
```

The key format is `<group>_Kind` — here
`keyfold.opscalehub.io_GitSecret` — with the group's `/v1alpha1` suffix
removed.

### Option B: `.argocd` sidecar files

Alternatively (Argo CD ≥ 2.10), ship the Lua in a
`.argocd/health.yaml`-style sidecar file next to the manifests in the Git
repo Argo CD watches; the `resource.customizations` route above is the
supported cluster-wide one.

## Upstream

The [argoproj/argo-cd](https://github.com/argoproj/argo-cd) built-in
library (`resource_customizations`) is the natural home for this check, so
Argo CD users get GitSecret health for free. The snippet above is written
to be upstreamable as-is.

## Testing the snippet locally

`argo-cd-health_test.lua` next to this document runs the Lua against
eight GitSecret shapes (no status, stale generation, `Ready=True`,
`UnsealFailed`, `TargetConflict`, no `Ready` condition, …) with plain
Lua 5.x — no Argo CD install needed:

```bash
lua5.4 docs/guides/argo-cd-health_test.lua
```
