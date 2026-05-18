-- Health check for ManifestWorkRollout
-- Adapted from Argo Rollouts health check

function getNumberValueOrDefault(field, default)
  if field ~= nil then
    return field
  end
  return default
end

function checkPaused(obj)
  local hs = {}
  hs.status = "Suspended"
  hs.message = "Rollout is paused"
  
  -- Check if there are pause conditions
  if obj.status ~= nil and obj.status.pauseConditions ~= nil and table.getn(obj.status.pauseConditions) > 0 then
    return hs
  end
  
  -- Check if explicitly paused in spec
  if obj.spec ~= nil and obj.spec.paused ~= nil and obj.spec.paused then
    return hs
  end
  
  return nil
end

-- Check if the rollout spec has been observed by the controller
function isGenerationObserved(obj)
  if obj.status == nil then
    return false
  end
  
  local observedGeneration = tonumber(obj.status.observedGeneration)
  if observedGeneration == nil then
    -- No observedGeneration field, assume observed for backward compatibility
    return true
  end
  
  return observedGeneration == obj.metadata.generation
end

-- Check if rollout is progressing through steps
function checkStepProgression(obj)
  if obj.spec == nil or obj.spec.strategy == nil or obj.spec.strategy.steps == nil then
    -- No steps defined, nothing to progress through
    return nil
  end
  
  if obj.status == nil then
    return nil
  end
  
  local totalSteps = table.getn(obj.spec.strategy.steps)
  local currentStepIndex = getNumberValueOrDefault(obj.status.currentStepIndex, 0)
  
  -- If we haven't reached the last step, we're still progressing
  if currentStepIndex < totalSteps then
    local hs = {}
    hs.status = "Progressing"
    hs.message = string.format("Waiting for rollout to finish: step %d/%d", currentStepIndex + 1, totalSteps)
    return hs
  end
  
  return nil
end

-- Main health check logic
local hs = {}

-- Check if generation is observed
if not isGenerationObserved(obj) then
  hs.status = "Progressing"
  hs.message = "Waiting for rollout spec update to be observed"
  return hs
end

-- Use status.phase if available (similar to Argo Rollouts v1.0+)
if obj.status ~= nil and obj.status.phase ~= nil then
  local phase = obj.status.phase
  -- Map controller phases to valid ArgoCD health statuses
  if phase == "Paused" then
    hs.status = "Suspended"
  elseif phase == "Completed" or phase == "Healthy" then
    hs.status = "Healthy"
  elseif phase == "Failed" then
    hs.status = "Degraded"
  elseif phase == "Progressing" then
    hs.status = "Progressing"
  else
    -- Default to Progressing for any unknown phase
    hs.status = "Progressing"
  end

  hs.message = obj.status.message or ""
  return hs
end

-- Check conditions for errors
if obj.status ~= nil and obj.status.conditions ~= nil then
  for _, condition in ipairs(obj.status.conditions) do
    if condition.type == "InvalidSpec" then
      hs.status = "Degraded"
      hs.message = condition.message
      return hs
    end
    
    if condition.type == "Progressing" and condition.reason == "RolloutAborted" then
      hs.status = "Degraded"
      hs.message = condition.message
      return hs
    end
    
    if condition.type == "Progressing" and condition.reason == "RolloutFailed" then
      hs.status = "Degraded"
      hs.message = condition.message
      return hs
    end
  end
end

-- Check if paused
local isPaused = checkPaused(obj)
if isPaused ~= nil then
  return isPaused
end

-- Check if progressing through steps
local stepProgression = checkStepProgression(obj)
if stepProgression ~= nil then
  return stepProgression
end

-- If we get here, rollout is healthy and complete
hs.status = "Healthy"
hs.message = "Rollout completed successfully"
return hs
