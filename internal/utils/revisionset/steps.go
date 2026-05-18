package revisionset

import (
	"github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
)

// GetCurrentStep returns the current step. If there are no steps or the rollout
// has already executed the last step, the func returns nil
func GetCurrentStep(rollout *v1beta1.ManifestWorkRollout) (*v1beta1.RolloutStep, *int32) {
	// Strategy is a required struct value (not pointer), so no nil check needed
	// Only check if Steps slice is empty
	if len(rollout.Spec.Strategy.Steps) == 0 {
		return nil, nil
	}
	currentStepIndex := int32(0)
	if rollout.Status.CurrentStepIndex != nil {
		currentStepIndex = *rollout.Status.CurrentStepIndex
	}
	if len(rollout.Spec.Strategy.Steps) <= int(currentStepIndex) {
		return nil, &currentStepIndex
	}
	return &rollout.Spec.Strategy.Steps[currentStepIndex], &currentStepIndex
}
