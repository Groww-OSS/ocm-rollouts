package conditions

import (
	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	timeutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/time"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func GetPauseCondition(rollout *cellv1beta1.ManifestWorkRollout, reason cellv1beta1.PauseReason) *cellv1beta1.PauseCondition {
	for i := range rollout.Status.PauseConditions {
		if rollout.Status.PauseConditions[i].Reason == reason {
			return &rollout.Status.PauseConditions[i]
		}
	}
	return nil
}

func GetRolloutCondition(rolloutStatus cellv1beta1.ManifestWorkRolloutStatus, conditionType cellv1beta1.RolloutConditionType) *cellv1beta1.RolloutCondition {
	for i := range rolloutStatus.Conditions {
		if rolloutStatus.Conditions[i].Type == conditionType {
			return &rolloutStatus.Conditions[i]
		}
	}
	return nil
}

// NewRolloutCondition creates a new rollout condition.
func NewRolloutCondition(condType cellv1beta1.RolloutConditionType, status metav1.ConditionStatus, reason, message string) *cellv1beta1.RolloutCondition {
	now := timeutil.MetaNow()
	return &cellv1beta1.RolloutCondition{
		Type:               condType,
		Status:             status,
		LastUpdateTime:     now,
		LastTransitionTime: now,
		Reason:             reason,
		Message:            message,
	}
}

// SetRolloutCondition updates the rollout to include the provided condition.
// If the condition already exists with the same status and reason, only the LastUpdateTime is updated.
// Returns true if the condition was added or updated (transition occurred).
func SetRolloutCondition(status *cellv1beta1.ManifestWorkRolloutStatus, condition cellv1beta1.RolloutCondition) bool {
	currentCond := GetRolloutCondition(*status, condition.Type)
	if currentCond != nil && currentCond.Status == condition.Status && currentCond.Reason == condition.Reason {
		// Condition exists with same status and reason, only update time
		currentCond.Message = condition.Message
		currentCond.Reason = condition.Reason
		currentCond.LastUpdateTime = condition.LastUpdateTime
		return false
	}

	// Condition changed or doesn't exist
	if currentCond != nil && currentCond.Status == condition.Status {
		// Status is the same, preserve the last transition time
		condition.LastTransitionTime = currentCond.LastTransitionTime
	}

	// Remove old condition and add new one
	RemoveRolloutCondition(status, condition.Type)
	status.Conditions = append(status.Conditions, condition)
	return true
}

// RemoveRolloutCondition removes the rollout condition with the provided type.
func RemoveRolloutCondition(status *cellv1beta1.ManifestWorkRolloutStatus, condType cellv1beta1.RolloutConditionType) {
	newConditions := []cellv1beta1.RolloutCondition{}
	for _, cond := range status.Conditions {
		if cond.Type != condType {
			newConditions = append(newConditions, cond)
		}
	}
	status.Conditions = newConditions
}
