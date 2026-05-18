-- Discovery script for ManifestWorkRollout resource actions
-- This tells ArgoCD which resources can use these actions

actions = {}

-- Check if this is a ManifestWorkRollout resource
if obj.apiVersion == "rollouts.open-cluster-management.io/v1beta1" and obj.kind == "ManifestWorkRollout" then
    -- Available actions based on rollout state
    
    -- Pause action: available when rollout is not paused
    if obj.spec.paused ~= true then
        actions["pause"] = {["disabled"] = false}
    else
        actions["pause"] = {["disabled"] = true}
    end
    
    -- Resume action: available when rollout is paused or has pause conditions
    local isPaused = obj.spec.paused == true
    local hasPauseConditions = obj.status ~= nil and 
                                obj.status.pauseConditions ~= nil and 
                                table.getn(obj.status.pauseConditions) > 0
    
    if isPaused or hasPauseConditions then
        actions["resume"] = {["disabled"] = false}
    else
        actions["resume"] = {["disabled"] = true}
    end
    
    -- Promote Full action: available when rollout is progressing
    local isProgressing = obj.status ~= nil and 
                          obj.status.phase == "Progressing"
    local hasSteps = obj.spec.strategy ~= nil and 
                     obj.spec.strategy.steps ~= nil and 
                     table.getn(obj.spec.strategy.steps) > 0
    
    if isProgressing and hasSteps then
        actions["promote-full"] = {["disabled"] = false}
    else
        actions["promote-full"] = {["disabled"] = true}
    end
end

return actions
