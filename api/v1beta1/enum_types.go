package v1beta1

// RolloutPhase represents the phase of the rollout
// +kubebuilder:validation:Enum=Healthy;Progressing;Paused;Failed;Completed
type RolloutPhase string

const (
	// RolloutPhaseHealthy indicates the rollout is in a healthy state
	RolloutPhaseHealthy RolloutPhase = "Healthy"
	// RolloutPhaseProgressing indicates the rollout is in progress
	RolloutPhaseProgressing RolloutPhase = "Progressing"
	// RolloutPhasePaused indicates the rollout is paused
	RolloutPhasePaused RolloutPhase = "Paused"
	// RolloutPhaseFailed indicates the rollout has failed
	RolloutPhaseFailed RolloutPhase = "Failed"
	// RolloutPhaseCompleted indicates the rollout has completed successfully
	RolloutPhaseCompleted RolloutPhase = "Completed"
)

type GwClusterType string

const (
	BetaCluster GwClusterType = "Beta"
	ProdCluster GwClusterType = "Prod"
)

// PauseReason reasons that the rollout can pause
type PauseReason string

const (
	// PauseReasonPauseStep pause rollout for pause step
	PauseReasonPauseStep PauseReason = "PauseStep"
)

const (
	// DefaultRolloutUniqueLabelKey is the default key of the selector that is added
	// to existing ReplicaSets (and label key that is added to its pods) to prevent the existing ReplicaSets
	// to select new pods (and old pods being select by new ReplicaSet).
	DefaultRolloutUniqueLabelKey string = "rollouts-helm-values-hash"

	// StableRevisionSetLabel is the label key to mark the current stable RevisionSet
	// Only one RevisionSet should have this label set to "true" at a time
	StableRevisionSetLabel = "rollouts.open-cluster-management.io/stable"

	// RevisionAnnotation is the annotation key for storing the monotonically increasing revision number
	RevisionAnnotation = "rollouts.open-cluster-management.io/revision"

	// ProdRevisionAnnotation is the annotation key for storing the production revision number
	ProdRevisionAnnotation = "rollouts.open-cluster-management.io/prod-revision"

	// AppliedClustersLabel is the label key for storing comma-separated list of applied cluster names
	AppliedClustersLabel = "rollouts.open-cluster-management.io/applied-clusters"
)

// RolloutConditionType defines the conditions of Rollout
type RolloutConditionType string

// These are valid conditions of a rollout.
const (
	// InvalidSpec means the rollout has an invalid spec and will not progress until
	// the spec is fixed.
	InvalidSpec RolloutConditionType = "InvalidSpec"
	// RolloutAvailable means the rollout is available
	// revision set with the required cluster up and running for at least minReadySeconds.
	RolloutAvailable RolloutConditionType = "Available"
	// RolloutProgressing means the rollout is progressing. Progress for a rollout is
	// considered when a new revision set is created or adopted, when manifest works
	// are updated. Progress is not estimated for paused rollouts.
	RolloutProgressing RolloutConditionType = "Progressing"
	// RolloutReplicaFailure ReplicaFailure is added in a deployment when one of its pods
	// fails to be created or deleted.
	RolloutReplicaFailure RolloutConditionType = "ReplicaFailure"
	// RolloutPaused means that rollout is in a paused state. It is still progressing at this point.
	RolloutPaused RolloutConditionType = "Paused"
	// RolloutCompleted indicates that the rollout completed its update to the desired revision and is not in the middle
	// of any update. Note that a Completed rollout could also be considered Progressing or Degraded, if its ManifestWorks become
	// unavailable sometime after the update completes.
	RolloutCompleted RolloutConditionType = "Completed"
	// RolloutHealthy means that rollout is in a completed state and is healthy. Which means that all the manifest works have been updated
	// and are passing their health checks and are applied to cluster.
	RolloutHealthy RolloutConditionType = "Healthy"
)
