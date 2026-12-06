-- Test harness for the Argo CD GitSecret health check Lua snippet.
-- Mirrors argo-cd's health check evaluation: the script sets a global
-- obj and expects the snippet to set a global health_status table.
-- Run: lua5.4 health_test.lua

local snippet = [=[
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
]=]

local function eval(obj)
  local chunk, err = load("return function(obj)\n" .. snippet .. "\nend", "health")
  if not chunk then error(err) end
  return chunk()(obj)
end

local function newGitSecret(status)
  return { metadata = { generation = 1 }, status = status }
end

local failures = 0
local function check(name, got, wantStatus)
  if got.status ~= wantStatus then
    print(("FAIL %-28s got %s, want %s (msg: %s)"):format(name, tostring(got.status), wantStatus, tostring(got.message)))
    failures = failures + 1
  else
    print(("ok   %-28s %s"):format(name, wantStatus))
  end
end

-- no status at all -> Progressing
check("no status", eval(newGitSecret(nil)), "Progressing")

-- status but no conditions -> Progressing
check("no conditions",
  eval(newGitSecret({ observedGeneration = 1, conditions = {} })), "Progressing")

-- stale generation -> Progressing
check("stale observedGeneration",
  eval({ metadata = { generation = 2 },
         status = { observedGeneration = 1,
                    conditions = { { type = "Ready", status = "True" } } } }),
  "Progressing")

-- Ready=True, generation observed -> Healthy
check("ready true", eval(newGitSecret({
  observedGeneration = 1,
  conditions = { { type = "Ready", status = "True", reason = "Reconciled", message = "" } },
})), "Healthy")

-- Ready=False (UnsealFailed) -> Degraded with the condition message
local d = eval(newGitSecret({
  observedGeneration = 1,
  conditions = { { type = "Ready", status = "False", reason = "UnsealFailed",
                  message = "no decrypting recipient in keyring" } },
}))
check("ready false unseal", d, "Degraded")
assert(d.message == "no decrypting recipient in keyring", "message not surfaced")
print("ok   message surfaced            " .. d.message)

-- Ready=False (TargetConflict) -> Degraded
check("ready false conflict", eval(newGitSecret({
  observedGeneration = 1,
  conditions = { { type = "Ready", status = "False", reason = "TargetConflict",
                  message = "target Secret owned by another object" } },
})), "Degraded")

-- conditions present but no Ready type -> Progressing
check("no ready condition", eval(newGitSecret({
  observedGeneration = 1,
  conditions = { { type = "SomethingElse", status = "True" } },
})), "Progressing")

if failures > 0 then
  print(("\n%d FAILURES"):format(failures))
  os.exit(1)
end
print("\nall health-check tests passed")
