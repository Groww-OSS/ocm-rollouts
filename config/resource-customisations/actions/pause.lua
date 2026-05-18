-- Pause a ManifestWorkRollout
-- This sets spec.paused to true to halt the rollout progression

-- Set paused to true
if obj.spec == nil then
    obj.spec = {}
end
obj.spec.paused = true

-- Return the modified object
return obj
