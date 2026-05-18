-- Resume a ManifestWorkRollout
-- This sets spec.paused to false and clears pause conditions

-- Clear pause conditions (Argo Rollouts pattern)
if obj.status ~= nil and obj.status.pauseConditions ~= nil and table.getn(obj.status.pauseConditions) > 0 then
    obj.status.pauseConditions = nil
end

-- Unpause the rollout
if obj.spec ~= nil and obj.spec.paused ~= nil and obj.spec.paused then
    obj.spec.paused = false
end

return obj
