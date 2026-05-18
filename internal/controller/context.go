package controller

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	conditions "github.com/Groww-OSS/ocm-rollouts/internal/utils/conditions"
	hash "github.com/Groww-OSS/ocm-rollouts/internal/utils/hash"
	logutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/log"
	revisionsetutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/revisionset"
	synclabels "github.com/Groww-OSS/ocm-rollouts/internal/utils/synclabels"
	timeutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/time"
	log "github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type rolloutContext struct {
	reconcilerBase

	log *log.Entry
	// rollout is the rollout being reconciled
	rollout *cellv1beta1.ManifestWorkRollout
	// newRollout is the rollout after reconciliation. used to write back to informer
	newRollout *cellv1beta1.ManifestWorkRollout

	// newRs is the "new" RevisionSet. Also referred to as current, or to be applied.
	// newRs will be nil when the pod template spec changes.
	newRs *cellv1beta1.ManifestWorkRevisionSet

	// inProgressRSs is the "in progress" RevisionSet. Also referred to as canary revision set.
	// inProgressRSs will be nil when all the clusters are on Stable RevisionSet and Rollout Spec has changed.
	inProgressRSs []*cellv1beta1.ManifestWorkRevisionSet
	// stableRS is the "stable" RevisionSet which will be scaled up upon an abort.
	// stableRS will be nil when a Rollout is first deployed, and will be equal to inProgressRSs when fully promoted
	stableRS *cellv1beta1.ManifestWorkRevisionSet

	//
	// allRSs are all the RevisionSets associated with the Rollout
	allRSs []*cellv1beta1.ManifestWorkRevisionSet

	// otherRSs are old RevisionSets that are neither stable nor in progress
	// These are candidates for cleanup based on revision history limits
	otherRSs []*cellv1beta1.ManifestWorkRevisionSet

	newStatus cellv1beta1.ManifestWorkRolloutStatus

	pauseContext *pauseContext
}

func (c *rolloutContext) reconcile() (ctrl.Result, error) {
	ctrlResult, err := c.progressRollout()
	if err != nil {
		return ctrlResult, err
	}
	if err := c.reconcileRevisionHistoryLimit(c.otherRSs); err != nil {
		return ctrlResult, err
	}
	return ctrlResult, nil
}

func (c *rolloutContext) progressRollout() (ctrl.Result, error) {
	var err error
	// Note: If a new RevisionSet was just created, HelmValuesOrStepsChanged
	// will return true and cause early return to let cache sync naturally
	if revisionsetutil.HelmValuesOrStepsChanged(c.rollout, c.newRs) {
		// Check if cluster to be applied is of type Prod , then apply Prod Revision Number
		// Apply revision number to rollout
		return c.syncRolloutStatus()
	}

	// Add clusters to desired revision sets and remove from other revision sets
	scalingOccurred, err := c.reconcileRevisionSets()
	if err != nil {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}
	if scalingOccurred {
		c.log.Info("Not finished reconciling RevisionSets")
		return c.syncRolloutStatus()
	}

	stillReconciling := c.reconcilePause()
	if stillReconciling {
		c.log.Infof("Not finished reconciling Canary Pause")
	}

	return c.syncRolloutStatus()
}

func (c *rolloutContext) syncRolloutStatus() (ctrl.Result, error) {
	newStatus := c.calculateBaseStatus()

	_, currentStepIndex := revisionsetutil.GetCurrentStep(c.rollout)
	newStatus.StableRevisionSet = c.rollout.Status.StableRevisionSet
	newStatus.CurrentStepHash = hash.ComputeStepHash(c.rollout)
	stepCount := int32(len(c.rollout.Spec.Strategy.Steps))

	if revisionsetutil.HelmValuesOrStepsChanged(c.rollout, c.newRs) {
		c.resetRolloutStatus(&newStatus)
		if c.newRs != nil && stepCount > 0 {
			if c.rollout.Status.StableRevisionSet == revisionsetutil.GetHelmConfigHash(c.newRs) {
				// If we get here, we detected that we've moved back to the stable ReplicaSet
				// TODO : Implement event recorder
				// c.recorder.Eventf(c.rollout, record.EventOptions{EventReason: "SkipSteps"}, "Rollback to stable ReplicaSets")
				newStatus.CurrentStepIndex = &stepCount
			} else if c.isRollbackWithinWindow() && revisionsetutil.IsActive(c.newRs) {
				// Else if we get here we detected that we are within the rollback window we can skip steps and move back to the active ReplicaSet
				// c.recorder.Eventf(c.rollout, record.EventOptions{EventReason: "SkipSteps"}, "Rollback to active ReplicaSets within RollbackWindow")
				newStatus.CurrentStepIndex = &stepCount
			}
		}

		newStatus = c.calculateRolloutConditions(newStatus)
		return c.persistRolloutStatus(&newStatus)
	}

	if c.rollout.Status.PromoteFull || c.isRollbackWithinWindow() {
		c.pauseContext.ClearPauseConditions()
		if stepCount > 0 {
			currentStepIndex = &stepCount
		}
	}

	if reason := c.shouldFullPromote(newStatus); reason != "" {
		err := c.promoteStable(&newStatus, reason)
		if err != nil {
			return ctrl.Result{}, err
		}
		newStatus = c.calculateRolloutConditions(newStatus)
		return c.persistRolloutStatus(&newStatus)
	}

	if c.completedCurrentStep() {
		// stepStr := rolloututil.StepString(*currentStep)
		*currentStepIndex++
		// c.recorder.Eventf(c.rollout, record.EventOptions{EventReason: conditions.RolloutStepCompletedReason}, conditions.RolloutStepCompletedMessage, int(*currentStepIndex), stepCount, stepStr)
		c.pauseContext.RemovePauseCondition(v1beta1.PauseReasonPauseStep)
	}

	newStatus.CurrentStepIndex = currentStepIndex
	newStatus = c.calculateRolloutConditions(newStatus)
	return c.persistRolloutStatus(&newStatus)
}

func (c *rolloutContext) completedCurrentStep() bool {
	if c.rollout.Spec.Paused {
		return false
	}
	currentStep, _ := revisionsetutil.GetCurrentStep(c.rollout)
	if currentStep == nil {
		return false
	}
	switch {
	case currentStep.Pause != nil:
		return c.pauseContext.CompletedPauseStep(*currentStep.Pause)
	case currentStep.SetClusterCount != nil:
		if !revisionsetutil.AtDesiredClusterCountsForNewRevision(c.rollout, c.newRs, c.stableRS, c.inProgressRSs) {
			return false
		}
		return true
	}
	return false
}

func (c *rolloutContext) persistRolloutStatus(newStatus *cellv1beta1.ManifestWorkRolloutStatus) (ctrl.Result, error) {
	ctx := context.TODO()
	logCtx := logutil.WithVersionFields(c.log, c.rollout)

	prevStatus := c.rollout.Status

	// Calculate pause status from pause context
	c.pauseContext.CalculatePauseStatus(newStatus)

	// Calculate the rollout conditions
	*newStatus = c.calculateRolloutConditions(*newStatus)

	// Calculate the phase based on conditions and pause state
	newStatus.Phase, newStatus.Message = c.calculateRolloutPhase(*newStatus)

	// Update last update time
	now := timeutil.MetaNow()
	newStatus.LastUpdateTime = &now

	// Check if status actually changed
	if c.statusEqual(prevStatus, *newStatus) {
		logCtx.Info("No status changes. Skipping update")
		// Requeue if still in a time-driven state to ensure progress
		if isProgressingOrPaused(prevStatus) {
			return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
		}
		return ctrl.Result{}, nil
	}

	// Create a copy of the rollout for update
	updatedRollout := c.rollout.DeepCopy()
	updatedRollout.Status = *newStatus

	// Update the status subresource
	if err := c.Client.Status().Update(ctx, updatedRollout); err != nil {
		logCtx.Errorf("Error updating rollout status: %v", err)
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}

	logCtx.Info("Successfully updated rollout status")
	c.newRollout = updatedRollout
	// Requeue as the status was updated
	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// calculateRolloutPhase determines the rollout phase based on conditions and pause state
func (c *rolloutContext) calculateRolloutPhase(status cellv1beta1.ManifestWorkRolloutStatus) (v1beta1.RolloutPhase, string) {
	// Check if rollout is paused
	if len(status.PauseConditions) > 0 || c.rollout.Spec.Paused {
		return v1beta1.RolloutPhasePaused, "Rollout is paused"
	}

	// Check if rollout is completed
	completedCond := conditions.GetRolloutCondition(status, v1beta1.RolloutCompleted)
	if completedCond != nil && completedCond.Status == metav1.ConditionTrue {
		return v1beta1.RolloutPhaseCompleted, "Rollout completed successfully"
	}

	// Check if rollout is progressing
	progressingCond := conditions.GetRolloutCondition(status, v1beta1.RolloutProgressing)
	if progressingCond != nil && progressingCond.Status == metav1.ConditionTrue {
		return v1beta1.RolloutPhaseProgressing, "Rollout is progressing"
	}

	// Default to healthy if no other phase applies
	return v1beta1.RolloutPhaseHealthy, "Rollout is healthy"
}

// statusEqual checks if two rollout statuses are equal (ignoring LastUpdateTime)
func (c *rolloutContext) statusEqual(old, new cellv1beta1.ManifestWorkRolloutStatus) bool {
	// Ignore LastUpdateTime for comparison
	oldCopy := old.DeepCopy()
	newCopy := new.DeepCopy()
	oldCopy.LastUpdateTime = nil
	newCopy.LastUpdateTime = nil

	// Use reflect.DeepEqual for comprehensive comparison
	return reflect.DeepEqual(oldCopy, newCopy)
}

func (c *rolloutContext) isRollbackWithinWindow() bool {
	if c.newRs == nil || c.stableRS == nil {
		return false
	}
	// first check if this is a rollback
	if c.newRs.CreationTimestamp.Before(&c.stableRS.CreationTimestamp) {
		// then check if we are within window
		if c.rollout.Spec.RollbackWindow != nil {
			if c.rollout.Spec.RollbackWindow.Revisions > 0 {
				var windowSize int32
				for _, rs := range c.allRSs {
					if rs.Spec.State == v1beta1.RevisionSetStateBeta {
						continue
					}
					// is newRS < rs < stableRS ? then it's part of the window
					if rs.CreationTimestamp.Before(&c.stableRS.CreationTimestamp) &&
						c.newRs.CreationTimestamp.Before(&rs.CreationTimestamp) {
						windowSize = windowSize + 1
					}
				}
				if windowSize < c.rollout.Spec.RollbackWindow.Revisions {
					c.log.Infof("Rollback within the window: %d (%v)", windowSize, c.rollout.Spec.RollbackWindow.Revisions)
					return true
				}
				c.log.Infof("Rollback outside the window: %d (%v)", windowSize, c.rollout.Spec.RollbackWindow.Revisions)
			}
		}
	}
	return false
}

func (c *rolloutContext) resetRolloutStatus(newStatus *cellv1beta1.ManifestWorkRolloutStatus) {
	c.pauseContext.ClearPauseConditions()
	newStatus.PromoteFull = false
	newStatus.CurrentStepIndex = revisionsetutil.ResetCurrentStepIndex(c.rollout)
}

// calculateStatus calculates the common fields for all rollouts by looking into the provided revision sets.
func (c *rolloutContext) calculateBaseStatus() cellv1beta1.ManifestWorkRolloutStatus {
	prevStatus := c.rollout.Status

	// prevCond := conditions.GetRolloutCondition(prevStatus, v1alpha1.InvalidSpec)
	// err := c.getRolloutValidationErrors()
	// if err == nil && prevCond != nil {
	// 	conditions.RemoveRolloutCondition(&prevStatus, v1alpha1.InvalidSpec)
	// }

	var currentHelmConfigHash string
	if c.newRs == nil {
		// newRS potentially might be nil when called by syncReplicasOnly(). For this
		// to happen, the user would have had to simultaneously change the number of replicas, and
		// the pod template spec at the same time.
		currentHelmConfigHash = hash.ComputeHelmConfigsHash(c.rollout.Spec.ChartYaml.Raw, &c.rollout.Spec.HelmValues, c.rollout.Spec.ReleaseConfig, c.rollout.Spec.ConfigMapChecksum, c.rollout.Status.CollisionCount)
		c.log.Infof("Assuming %s for new revisionset helm config hash", currentHelmConfigHash)
	} else {
		currentHelmConfigHash = c.newRs.Labels[cellv1beta1.DefaultRolloutUniqueLabelKey]
	}

	newStatus := c.newStatus
	newStatus.CurrentHelmValuesHash = currentHelmConfigHash
	newStatus.CollisionCount = c.rollout.Status.CollisionCount
	newStatus.Conditions = prevStatus.Conditions
	newStatus.PromoteFull = (newStatus.CurrentHelmValuesHash != newStatus.StableRevisionSet) && prevStatus.PromoteFull
	return newStatus
}

func (c *rolloutContext) createDesiredRevisionSet() (*v1beta1.ManifestWorkRevisionSet, error) {
	ctx := context.TODO()

	// Compute the hash of the ChartConfigs and HelmValues to uniquely identify this RevisionSet
	helmConfigsHash := hash.ComputeHelmConfigsHash(c.rollout.Spec.ChartYaml.Raw, &c.rollout.Spec.HelmValues, c.rollout.Spec.ReleaseConfig, c.rollout.Spec.ConfigMapChecksum, c.rollout.Status.CollisionCount)

	// Determine the initial state for the new RevisionSet
	// New RevisionSets always start in Beta state
	initialState := cellv1beta1.RevisionSetStateBeta

	// Compute the next revision numbers based on the state and existing RevisionSets
	revision, prodRevision := revisionsetutil.ComputeNextRevision(c.allRSs, initialState)

	// Build annotations with revision numbers following Kubernetes ReplicaSet pattern
	annotations := map[string]string{
		v1beta1.RevisionAnnotation: fmt.Sprintf("%d", revision),
	}
	// Only set prod-revision when it's been promoted to production (prodRevision > 0)
	if prodRevision > 0 {
		annotations[v1beta1.ProdRevisionAnnotation] = fmt.Sprintf("%d", prodRevision)
	}

	// Build revision labels with prefixes in values
	labels := map[string]string{
		v1beta1.DefaultRolloutUniqueLabelKey: helmConfigsHash,
		v1beta1.RevisionAnnotation:           fmt.Sprintf("rev-%d", revision),
	}
	// Only add prod-revision label when promoted to Prod
	if prodRevision > 0 {
		labels[v1beta1.ProdRevisionAnnotation] = fmt.Sprintf("prod-%d", prodRevision)
	}

	// Copy ALL labels from Rollout to RevisionSet (except Kubernetes system labels)
	// The RevisionSet Controller will filter which labels to apply to manifests
	// based on the syncLabels configuration (ENV + ConfigMap)
	// This ensures we don't need to know the syncLabels config at Rollout creation time
	if c.rollout.Labels != nil {
		copiedCount := 0
		for k, v := range c.rollout.Labels {
			// Skip Kubernetes system labels and our internal labels
			if synclabels.IsSystemLabel(k) {
				continue
			}
			// Don't override revision-specific labels we already set
			if _, exists := labels[k]; !exists {
				labels[k] = v
				copiedCount++
			}
		}
		if copiedCount > 0 {
			c.log.Infof("Copied %d labels from Rollout to RevisionSet", copiedCount)
		}
	}

	// Create the new RevisionSet
	newRevisionSet := &cellv1beta1.ManifestWorkRevisionSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        c.rollout.Name + "-" + helmConfigsHash,
			Namespace:   c.rollout.Namespace,
			Labels:      labels,
			Annotations: annotations,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion:         c.rollout.APIVersion,
					Kind:               c.rollout.Kind,
					Name:               c.rollout.Name,
					UID:                c.rollout.UID,
					Controller:         ptr.To(true),
					BlockOwnerDeletion: ptr.To(true),
				},
			},
		},
		Spec: cellv1beta1.ManifestWorkRevisionSetSpec{
			// Initial state for a new RevisionSet - starts in Beta
			State: initialState,
			// TargetClusters will be empty initially, populated during rollout progression
			TargetClusters: []cellv1beta1.GwCluster{},
			// Copy the ChartYaml from the Rollout spec
			ChartYaml: *c.rollout.Spec.ChartYaml.DeepCopy(),
			// Copy the HelmValues from the Rollout spec
			HelmValues: *c.rollout.Spec.HelmValues.DeepCopy(),
			// Copy the ReleaseConfig from the Rollout spec (if present)
			ReleaseConfig: c.rollout.Spec.ReleaseConfig.DeepCopy(),
			// Copy the ConfigMapChecksum from the Rollout spec
			ConfigMapChecksum: c.rollout.Spec.ConfigMapChecksum,
		},
	}

	// Create the RevisionSet using the Kubernetes API
	alreadyExists := false
	err := c.Client.Create(ctx, newRevisionSet)

	switch {
	// We may end up hitting this due to a slow cache or a fast resync of the Rollout.
	case errors.IsAlreadyExists(err):
		alreadyExists = true
		c.log.Infof("RevisionSet %s already exists, fetching existing resource", newRevisionSet.Name)

		// Fetch the existing RevisionSet
		existingRS := &cellv1beta1.ManifestWorkRevisionSet{}
		err = c.Client.Get(ctx, client.ObjectKey{
			Namespace: newRevisionSet.Namespace,
			Name:      newRevisionSet.Name,
		}, existingRS)
		if err != nil {
			c.log.Errorf("Failed to get existing RevisionSet %s: %v", newRevisionSet.Name, err)
			return nil, err
		}

		// Check if the Rollout owns the RevisionSet and the configs/values are semantically equal
		controllerRef := metav1.GetControllerOf(existingRS)
		if controllerRef != nil && controllerRef.UID == c.rollout.UID {
			// Verify ChartConfigs and HelmValues match (this protects against hash collisions)
			if revisionsetutil.HelmConfigsEqualIgnoreHash(existingRS, c.rollout.Spec.ChartYaml, c.rollout.Spec.HelmValues, c.rollout.Spec.ReleaseConfig, c.rollout.Spec.ConfigMapChecksum) {
				c.log.Infof("Found existing RevisionSet %s owned by this Rollout with matching ChartConfigs and HelmValues", existingRS.Name)
				return existingRS, nil
			}
		}

		// Hash collision detected - increment collision count and retry
		c.log.Warnf("Hash collision detected for RevisionSet %s", newRevisionSet.Name)
		if c.rollout.Status.CollisionCount == nil {
			c.rollout.Status.CollisionCount = new(int32)
		}
		preCollisionCount := *c.rollout.Status.CollisionCount
		*c.rollout.Status.CollisionCount++

		// Update the Rollout status with new collision count
		if updateErr := c.Client.Status().Update(ctx, c.rollout); updateErr == nil {
			c.log.Warnf("Bumped collisionCount from %d to %d to resolve hash collision", preCollisionCount, *c.rollout.Status.CollisionCount)
		}
		return nil, fmt.Errorf("hash collision detected, incremented collision count and will retry")

	case err != nil:
		// Some other error occurred during creation
		c.log.Errorf("Failed to create RevisionSet %s: %v", newRevisionSet.Name, err)
		return nil, fmt.Errorf("failed to create RevisionSet %s: %w", newRevisionSet.Name, err)

	default:
		// Successfully created the RevisionSet
		c.log.Infof("Successfully created RevisionSet %s with helm-configs-hash: %s", newRevisionSet.Name, helmConfigsHash)
	}

	if !alreadyExists {
		// RevisionSet was newly created
		// HelmValuesOrStepsChanged will handle early return to let cache sync
		c.log.Infof("RevisionSet %s is newly created", newRevisionSet.Name)
	}

	return newRevisionSet, nil
}

// isProgressingOrPaused returns true if the rollout status indicates a time-driven state
// that requires periodic reconciliation to make progress
func isProgressingOrPaused(status v1beta1.ManifestWorkRolloutStatus) bool {
	return status.Phase == v1beta1.RolloutPhaseProgressing || status.Phase == v1beta1.RolloutPhasePaused
}
