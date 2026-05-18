-- Set promoteFull to true in status
if obj.status == nil then
    obj.status = {}
end
obj.status.promoteFull = true

-- Clear pause conditions
if obj.status ~= nil and obj.status.pauseConditions ~= nil and table.getn(obj.status.pauseConditions) > 0 then
    obj.status.pauseConditions = nil
end

-- Unpause the rollout if it was paused
if obj.spec ~= nil and obj.spec.paused ~= nil and obj.spec.paused then
    obj.spec.paused = false
end

return obj
