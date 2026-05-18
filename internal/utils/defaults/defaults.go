package defaults

import "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"

// GetRevisionHistoryLimitOrDefault returns the revision history limit for a rollout.
// If the revision history limit is not specified, it returns 5.
func GetRevisionHistoryLimitOrDefault(r *v1beta1.ManifestWorkRollout, state v1beta1.RevisionSetState) int32 {
	switch state {
	case v1beta1.RevisionSetStateProd:
		if r.Spec.RevisionHistoryLimit != nil {
			return *r.Spec.RevisionHistoryLimit
		}
		return 5
	default:
		return 1
	}
}
