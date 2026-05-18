package controller

import (
	"context"
	"fmt"
	"sort"

	"github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	conditions "github.com/Groww-OSS/ocm-rollouts/internal/utils/conditions"
	defaults "github.com/Groww-OSS/ocm-rollouts/internal/utils/defaults"
	revisionsetutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/revisionset"
	errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (c *rolloutContext) shouldFullPromote(newStatus v1beta1.ManifestWorkRolloutStatus) string {
	// NOTE: the order of these checks are significant
	if c.stableRS == nil {
		return "Initial deploy"
	} else if c.rollout.Spec.Strategy.Steps != nil {
		if c.newRs == nil {
			return ""
		}
		if c.rollout.Status.PromoteFull {
			return "Full promotion requested"
		}
		if c.isRollbackWithinWindow() {
			return "Rollback within window"
		}
		_, currentStepIndex := revisionsetutil.GetCurrentStep(c.rollout)
		stepCount := len(c.rollout.Spec.Strategy.Steps)
		completedAllSteps := stepCount == 0 || (currentStepIndex != nil && *currentStepIndex == int32(stepCount))
		if completedAllSteps {
			return fmt.Sprintf("Completed all %d canary steps", stepCount)
		}
	}
	return ""
}

func (c *rolloutContext) promoteStable(newStatus *v1beta1.ManifestWorkRolloutStatus, reason string) error {
	c.pauseContext.ClearPauseConditions()
	newStatus.PromoteFull = false
	if c.rollout.Spec.Strategy.Steps != nil {
		stepCount := int32(len(c.rollout.Spec.Strategy.Steps))
		if stepCount > 0 {
			newStatus.CurrentStepIndex = &stepCount
		} else {
			newStatus.CurrentStepIndex = nil
		}
	}
	previousStableHash := newStatus.StableRevisionSet
	// revision, _ := revisionsetutil.Revision(c.rollout)
	if previousStableHash != newStatus.CurrentHelmValuesHash {
		// only emit this event when we switched stable
		newStatus.StableRevisionSet = newStatus.CurrentHelmValuesHash

		// c.recorder.Eventf(c.rollout, record.EventOptions{EventReason: conditions.RolloutCompletedReason},
		// 	conditions.RolloutCompletedMessage, revision, newStatus.CurrentPodHash, reason)
	}
	return nil
}

func (c *rolloutContext) reconcilePause() bool {
	if c.rollout.Spec.Paused {
		return false
	}
	if c.rollout.Status.PromoteFull {
		return false
	}
	totalSteps := len(c.rollout.Spec.Strategy.Steps)
	if totalSteps == 0 {
		c.log.Info("Rollout does not have any steps")
		return false
	}
	currentStep, currentStepIndex := revisionsetutil.GetCurrentStep(c.rollout)

	if totalSteps <= int(*currentStepIndex) {
		c.log.Info("No Steps remain in the canary steps")
		return false
	}

	if currentStep.Pause == nil {
		return false
	}
	c.log.Infof("Reconciling canary pause step (stepIndex: %d/%d)", *currentStepIndex, totalSteps)
	cond := conditions.GetPauseCondition(c.rollout, v1beta1.PauseReasonPauseStep)
	if cond == nil {
		// When the pause condition is null, that means the rollout is in an not paused state.
		// As a result, the controller needs to detect whether a rollout was unpaused or the
		// rollout needs to be paused for the first time. If the ControllerPause is false,
		// the controller has not paused the rollout yet and needs to do so before it
		// can proceed.
		c.pauseContext.AddPauseCondition(v1beta1.PauseReasonPauseStep)
		return true
	}
	if currentStep.Pause.Duration == nil {
		return true
	}
	// TODO : Implement these using worker queues and then add the method mentioned here
	// c.checkEnqueueRolloutDuringWait(cond.StartTime, currentStep.Pause.DurationSeconds())
	return true
}

func (c *rolloutContext) reconcileRevisionSets() (bool, error) {
	ctx := context.TODO()
	allClusters := c.rollout.Spec.Clusters

	// Calculate desired cluster count for newRs based on current step
	desiredClusterCount := c.calculateDesiredClusterCount()
	c.log.Infof("Desired cluster count for newRs: %d (total clusters: %d)", desiredClusterCount, len(allClusters))

	// Log RS classification for debugging
	newRsName := "<none>"
	newRsClusters := []string{}
	if c.newRs != nil {
		newRsName = c.newRs.Name
		newRsClusters = c.clusterNamesFromClusters(c.newRs.Spec.TargetClusters)
	}

	c.log.Infof("RS Classification: newRs=%s (clusters: %v), stableRS=%s, inProgressRSs=%d, otherRSs=%d",
		newRsName,
		newRsClusters,
		func() string {
			if c.stableRS != nil {
				return c.stableRS.Name
			}
			return "<none>"
		}(),
		len(c.inProgressRSs),
		len(c.otherRSs))

	if c.newRs == nil {
		c.log.Info("No new revision set exists yet")
		return false, nil
	}

	// PHASE 1: Determine all desired states
	c.log.Info("Phase 1: Calculating desired cluster distribution")

	// Get current cluster assignments
	currentNewRsClusterNames := c.getClusterNamesFromRS(c.newRs)
	currentStableClusterNames := []string{}
	if c.stableRS != nil {
		currentStableClusterNames = c.getClusterNamesFromRS(c.stableRS)
	}

	// Build desired cluster list for newRs
	desiredNewRsClusters := c.buildDesiredClusterList(desiredClusterCount, allClusters, currentNewRsClusterNames, currentStableClusterNames)
	desiredNewRsClusterNames := c.clusterNamesFromList(desiredNewRsClusters)

	// Determine which clusters are moving TO newRs (not already there)
	desiredNewRsClusterSet := make(map[string]bool)
	for _, name := range desiredNewRsClusterNames {
		desiredNewRsClusterSet[name] = true
	}
	currentNewRsClusterSet := make(map[string]bool)
	for _, name := range currentNewRsClusterNames {
		currentNewRsClusterSet[name] = true
	}

	// Determine which RSs need updates
	// Must check: 1) cluster changes, 2) promotion needed (State change)
	clustersChanged := !c.clusterObjectsEqual(c.newRs.Spec.TargetClusters, desiredNewRsClusters)
	promotionNeeded := c.needsPromotion(c.newRs, desiredNewRsClusters)
	needsNewRsUpdate := clustersChanged || promotionNeeded

	if promotionNeeded {
		c.log.Infof("Promotion needed: State=%s, has Prod clusters=%v", c.newRs.Spec.State, promotionNeeded)
	}

	// Check if any clusters need to be removed from other RSs
	// Only check RSs that might have clusters moving to newRs
	type rsUpdate struct {
		rs              *v1beta1.ManifestWorkRevisionSet
		currentClusters []v1beta1.GwCluster
		newClusters     []v1beta1.GwCluster
	}
	rsUpdates := []rsUpdate{}

	// Check inProgress RSs for clusters that need to move
	for _, rs := range c.inProgressRSs {
		if rs != nil && rs.UID != c.newRs.UID {
			currentClusters := rs.Spec.TargetClusters
			newClusters := []v1beta1.GwCluster{}
			for _, cluster := range currentClusters {
				// Keep cluster if it's NOT moving to newRs
				if !desiredNewRsClusterSet[cluster.Name] {
					newClusters = append(newClusters, cluster)
				}
			}
			if len(newClusters) != len(currentClusters) {
				rsUpdates = append(rsUpdates, rsUpdate{
					rs:              rs,
					currentClusters: currentClusters,
					newClusters:     newClusters,
				})
			}
		}
	}

	// Check stableRS for clusters that need to move
	// CRITICAL: Don't try to remove clusters from newRs!
	if c.stableRS != nil && c.stableRS.UID != c.newRs.UID {
		currentClusters := c.stableRS.Spec.TargetClusters
		newClusters := []v1beta1.GwCluster{}
		for _, cluster := range currentClusters {
			// Keep cluster if it's NOT moving to newRs
			if !desiredNewRsClusterSet[cluster.Name] {
				newClusters = append(newClusters, cluster)
			}
		}
		if len(newClusters) != len(currentClusters) {
			rsUpdates = append(rsUpdates, rsUpdate{
				rs:              c.stableRS,
				currentClusters: currentClusters,
				newClusters:     newClusters,
			})
		}
	}

	// Check old RSs for cleanup (should be empty)
	for _, rs := range c.otherRSs {
		if rs != nil && len(rs.Spec.TargetClusters) > 0 {
			// DEFENSIVE: Never try to remove clusters from newRs (shouldn't happen, but be safe)
			if rs.UID == c.newRs.UID {
				c.log.Warnf("BUG: newRs %s found in otherRSs, skipping cluster removal", rs.Name)
				continue
			}
			rsUpdates = append(rsUpdates, rsUpdate{
				rs:              rs,
				currentClusters: rs.Spec.TargetClusters,
				newClusters:     []v1beta1.GwCluster{},
			})
		}
	}

	if !needsNewRsUpdate && len(rsUpdates) == 0 {
		c.log.Info("All revision sets are already at desired cluster counts")
		return false, nil
	}

	// CRITICAL DEBUG: Log what we're about to do
	c.log.Infof("Phase 1 Summary: needsNewRsUpdate=%v (clustersChanged=%v, promotionNeeded=%v), rsUpdates=%d",
		needsNewRsUpdate, clustersChanged, promotionNeeded, len(rsUpdates))

	if len(rsUpdates) > 0 {
		for i, update := range rsUpdates {
			c.log.Infof("  rsUpdate[%d]: RS=%s, updating clusters: %v -> %v",
				i, update.rs.Name,
				c.clusterNamesFromClusters(update.currentClusters),
				c.clusterNamesFromClusters(update.newClusters))
		}
	}

	// PHASE 2: Apply all updates sequentially
	c.log.Info("Phase 2: Applying cluster distribution updates")
	scalingOccurred := false

	// Update 1: Remove clusters from source RSs first (free them up)
	if len(rsUpdates) > 0 {
		c.log.Infof("Step 1: Removing clusters from %d source revision sets", len(rsUpdates))
		for _, update := range rsUpdates {
			currentNames := c.clusterNamesFromClusters(update.currentClusters)
			newNames := c.clusterNamesFromClusters(update.newClusters)
			c.log.Infof("Updating RS %s: removing clusters %v (keeping %v)",
				update.rs.Name,
				c.diffClusters(currentNames, newNames),
				newNames)

			rsCopy := update.rs.DeepCopy()
			// Sort clusters to ensure deterministic order
			sort.Slice(update.newClusters, func(i, j int) bool {
				return update.newClusters[i].Name < update.newClusters[j].Name
			})
			rsCopy.Spec.TargetClusters = update.newClusters

			if err := c.Client.Update(ctx, rsCopy); err != nil {
				if errors.IsConflict(err) {
					c.log.Warnf("Conflict updating RS %s (resourceVersion changed), will retry next reconcile", update.rs.Name)
					// Return error to trigger requeue, but don't fail the entire reconcile
					return scalingOccurred, fmt.Errorf("conflict updating RS (will retry): %w", err)
				}
				c.log.Errorf("Failed to update RS %s: %v", update.rs.Name, err)
				return scalingOccurred, err
			}
			c.log.Infof("Successfully updated RS %s", update.rs.Name)
			scalingOccurred = true
		}
	}

	// Update 2: Update newRs last (assign new clusters)
	if needsNewRsUpdate {
		c.log.Infof("Step 2: Updating newRs clusters from %v to %v", currentNewRsClusterNames, desiredNewRsClusterNames)
		newRsCopy := c.newRs.DeepCopy()
		// Sort clusters by name to ensure deterministic order and prevent unnecessary updates
		sort.Slice(desiredNewRsClusters, func(i, j int) bool {
			return desiredNewRsClusters[i].Name < desiredNewRsClusters[j].Name
		})
		newRsCopy.Spec.TargetClusters = desiredNewRsClusters

		// Check if we're adding Prod clusters and need to promote from Beta to Prod
		if c.needsPromotion(newRsCopy, desiredNewRsClusters) {
			c.log.Info("Promoting RevisionSet from Beta to Prod (Prod clusters detected)")
			if err := c.promoteRevisionSetToProd(ctx, newRsCopy); err != nil {
				c.log.Errorf("Failed to promote RevisionSet to Prod: %v", err)
				return scalingOccurred, err
			}
			scalingOccurred = true
		} else {
			// Just update clusters without promotion
			if err := c.Client.Update(ctx, newRsCopy); err != nil {
				c.log.Errorf("Failed to update newRs: %v", err)
				return scalingOccurred, err
			}
		}
		c.log.Info("Successfully updated newRs cluster assignment")
		scalingOccurred = true
	}

	c.log.Info("Phase 2 complete: All revision sets updated successfully")
	return scalingOccurred, nil
}

// calculateDesiredClusterCount calculates how many clusters should be in newRs based on current step
func (c *rolloutContext) calculateDesiredClusterCount() int {
	currentStep, currentStepIndex := revisionsetutil.GetCurrentStep(c.rollout)

	// If no steps defined or end of steps reached, default to all clusters
	if len(c.rollout.Spec.Strategy.Steps) == 0 || *currentStepIndex >= int32(len(c.rollout.Spec.Strategy.Steps)-1) {
		return len(c.rollout.Spec.Clusters)
	}

	// If we have a current step with SetClusterCount, use it
	if currentStep != nil && currentStep.SetClusterCount != nil {
		return int(*currentStep.SetClusterCount)
	}

	// Current step is a Pause or doesn't have SetClusterCount
	// Find the most recent SetClusterCount from previous steps
	if currentStepIndex != nil {
		for i := int(*currentStepIndex) - 1; i >= 0; i-- {
			previousStep := c.rollout.Spec.Strategy.Steps[i]
			if previousStep.SetClusterCount != nil {
				c.log.Infof("Using cluster count %d from previous step %d (current step %d is pause)",
					*previousStep.SetClusterCount, i, *currentStepIndex)
				return int(*previousStep.SetClusterCount)
			}
		}
	}

	// No SetClusterCount found in any previous step, default to 0 (or 1 for initial)
	// This handles the case where the first step(s) are all pauses
	c.log.Warn("No SetClusterCount found in current or previous steps, defaulting to 0")
	return 0
}

// getClusterNamesFromRS extracts cluster names from a revision set
func (c *rolloutContext) getClusterNamesFromRS(rs *v1beta1.ManifestWorkRevisionSet) []string {
	if rs == nil || rs.Spec.TargetClusters == nil {
		return []string{}
	}
	clusterNames := make([]string, len(rs.Spec.TargetClusters))
	for i, cluster := range rs.Spec.TargetClusters {
		clusterNames[i] = cluster.Name
	}
	return clusterNames
}

// buildDesiredClusterList builds the desired cluster list for newRs
// Priority: Beta clusters first, then keep existing, then from inProgress RSs, then from stable RS
func (c *rolloutContext) buildDesiredClusterList(
	desiredCount int,
	allClusters []v1beta1.GwCluster,
	currentNewRsClusters []string,
	currentStableClusters []string,
) []v1beta1.GwCluster {
	if desiredCount <= 0 {
		return []v1beta1.GwCluster{}
	}

	if desiredCount >= len(allClusters) {
		// All clusters should be in newRs
		return allClusters
	}

	// Use a set to track added clusters (map for O(1) lookups)
	addedSet := make(map[string]bool)
	desiredClusters := []v1beta1.GwCluster{}
	clusterMap := make(map[string]v1beta1.GwCluster)
	for _, cluster := range allClusters {
		clusterMap[cluster.Name] = cluster
	}

	// Helper function to add cluster if not already added
	// Returns true if cluster was added, false if already present
	addCluster := func(cluster v1beta1.GwCluster) bool {
		if !addedSet[cluster.Name] {
			desiredClusters = append(desiredClusters, cluster)
			addedSet[cluster.Name] = true
			return true // Cluster was added
		}
		return false // Already present
	}

	// Helper function to check if desired count is met
	isDesiredCountMet := func() bool {
		return len(desiredClusters) >= desiredCount
	}

	// Step 1: Add Beta clusters first (highest priority)
	for _, cluster := range allClusters {
		if cluster.Type == v1beta1.BetaCluster {
			addCluster(cluster)
			if isDesiredCountMet() {
				return desiredClusters
			}
		}
	}

	// Step 2: Keep clusters already in newRs (minimize churn)
	for _, clusterName := range currentNewRsClusters {
		if cluster, exists := clusterMap[clusterName]; exists {
			addCluster(cluster)
			if isDesiredCountMet() {
				return desiredClusters
			}
		}
	}

	// Step 3: Add from inProgress RSs (prefer non-stable clusters)
	for _, rs := range c.inProgressRSs {
		if rs != nil && rs.UID != c.newRs.UID && (c.stableRS == nil || rs.UID != c.stableRS.UID) {
			for _, cluster := range rs.Spec.TargetClusters {
				addCluster(cluster)
				if isDesiredCountMet() {
					return desiredClusters
				}
			}
		}
	}

	// Step 4: Add from stable RS
	for _, clusterName := range currentStableClusters {
		if cluster, exists := clusterMap[clusterName]; exists {
			addCluster(cluster)
			if isDesiredCountMet() {
				return desiredClusters
			}
		}
	}

	// Step 5: Add any remaining clusters if we still haven't reached desired count
	for _, cluster := range allClusters {
		addCluster(cluster)
		if isDesiredCountMet() {
			return desiredClusters
		}
	}

	return desiredClusters
}

// needsPromotion checks if a RevisionSet needs to be promoted from Beta to Prod
// Promotion is needed when:
// 1. Current state is Beta
// 2. At least one Prod cluster is being added
func (c *rolloutContext) needsPromotion(rs *v1beta1.ManifestWorkRevisionSet, clusters []v1beta1.GwCluster) bool {
	// Only promote if currently in Beta state
	if rs.Spec.State != v1beta1.RevisionSetStateBeta {
		return false
	}

	// Check if any Prod clusters are being added
	for _, cluster := range clusters {
		if cluster.Type == v1beta1.ProdCluster {
			return true
		}
	}

	return false
}

// promoteRevisionSetToProd promotes a RevisionSet from Beta to Prod state
// This includes:
// 1. Updating state to Prod
// 2. Setting prod-revision annotation to maxProdRevision + 1
// 3. Keeping beta-revision unchanged
// 4. Updating TargetClusters (already set in rs parameter)
func (c *rolloutContext) promoteRevisionSetToProd(ctx context.Context, rs *v1beta1.ManifestWorkRevisionSet) error {
	// Calculate next prod revision number (max + 1)
	maxProdRev := revisionsetutil.MaxProdRevision(c.allRSs)
	nextProdRev := maxProdRev + 1

	c.log.Infof("Promoting RevisionSet %s: State Beta → Prod, prod-revision: %d, clusters: %v",
		rs.Name, nextProdRev, c.clusterNamesFromClusters(rs.Spec.TargetClusters))

	// Update state to Prod
	rs.Spec.State = v1beta1.RevisionSetStateProd

	// Add prod-revision annotation
	if rs.Annotations == nil {
		rs.Annotations = make(map[string]string)
	}
	rs.Annotations[v1beta1.ProdRevisionAnnotation] = fmt.Sprintf("%d", nextProdRev)

	// Add prod-revision label with prefix in value
	if rs.Labels == nil {
		rs.Labels = make(map[string]string)
	}
	rs.Labels["rollouts.open-cluster-management.io/prod-revision"] = fmt.Sprintf("prod-%d", nextProdRev)

	// Update the RevisionSet (both State, annotation, AND clusters)
	if err := c.Client.Update(ctx, rs); err != nil {
		if errors.IsConflict(err) {
			c.log.Warnf("Resource version conflict during promotion, will retry on next reconcile")
			return fmt.Errorf("conflict during promotion (will retry): %w", err)
		}
		return fmt.Errorf("failed to promote RevisionSet to Prod: %w", err)
	}

	c.log.Infof("Successfully promoted RevisionSet %s to Prod (revision: %d)", rs.Name, nextProdRev)
	return nil
}

// clusterObjectsEqual checks if two cluster slices are equal (order-insensitive)
// Compares both name AND type to prevent unnecessary updates that increment generation
func (c *rolloutContext) clusterObjectsEqual(list1, list2 []v1beta1.GwCluster) bool {
	if len(list1) != len(list2) {
		return false
	}
	// Build map of cluster name -> type for list1
	map1 := make(map[string]v1beta1.GwClusterType)
	for _, cluster := range list1 {
		map1[cluster.Name] = cluster.Type
	}
	// Check if all clusters in list2 exist in list1 with same type
	for _, cluster := range list2 {
		if clusterType, exists := map1[cluster.Name]; !exists || clusterType != cluster.Type {
			return false
		}
	}
	return true
}

// clusterListsEqual checks if two cluster name lists are equal (ignoring order)
func (c *rolloutContext) clusterListsEqual(list1, list2 []string) bool {
	if len(list1) != len(list2) {
		return false
	}
	map1 := make(map[string]bool)
	for _, name := range list1 {
		map1[name] = true
	}
	for _, name := range list2 {
		if !map1[name] {
			return false
		}
	}
	return true
}

// clusterNamesFromList extracts cluster names from a list of GwCluster
func (c *rolloutContext) clusterNamesFromList(clusters []v1beta1.GwCluster) []string {
	names := make([]string, len(clusters))
	for i, cluster := range clusters {
		names[i] = cluster.Name
	}
	return names
}

// clusterNamesFromClusters is an alias for clusterNamesFromList for consistency
func (c *rolloutContext) clusterNamesFromClusters(clusters []v1beta1.GwCluster) []string {
	return c.clusterNamesFromList(clusters)
}

// diffClusters returns elements in list1 that are not in list2
func (c *rolloutContext) diffClusters(list1, list2 []string) []string {
	set2 := make(map[string]bool)
	for _, name := range list2 {
		set2[name] = true
	}

	diff := []string{}
	for _, name := range list1 {
		if !set2[name] {
			diff = append(diff, name)
		}
	}
	return diff
}

// getRemainingClusters returns clusters that are not in the given list
func (c *rolloutContext) getRemainingClusters(allClusters []v1beta1.GwCluster, assignedClusterNames []v1beta1.GwCluster) []v1beta1.GwCluster {
	assignedMap := make(map[string]bool)
	for _, cluster := range assignedClusterNames {
		assignedMap[cluster.Name] = true
	}

	remaining := []v1beta1.GwCluster{}
	for _, cluster := range allClusters {
		if !assignedMap[cluster.Name] {
			remaining = append(remaining, cluster)
		}
	}
	return remaining
}

func (c *rolloutContext) reconcileOtherRevisionSets() (bool, error) {
	return false, nil
}

func (c *rolloutContext) reconcileNewRevisionSet() (bool, error) {
	return false, nil
}

func (c *rolloutContext) reconcileStableRevisionSet() (bool, error) {
	return false, nil
}

// reconcileRevisionHistoryLimit is responsible for cleaning up a rollout ie. retains all but the latest N old replica sets
// where N=r.Spec.RevisionHistoryLimit. Old replica sets are older versions of the podtemplate of a rollout kept
// around by default 1) for historical reasons.
func (c *rolloutContext) reconcileRevisionHistoryLimit(oldRSs []*v1beta1.ManifestWorkRevisionSet) error {
	ctx := context.TODO()
	betaRevHistoryLimit := defaults.GetRevisionHistoryLimitOrDefault(c.rollout, v1beta1.RevisionSetStateBeta)
	prodRevHistoryLimit := defaults.GetRevisionHistoryLimitOrDefault(c.rollout, v1beta1.RevisionSetStateProd)

	cleanableProdRSes := revisionsetutil.FilterRevisionSets(oldRSs, v1beta1.RevisionSetStateProd)
	cleanableBetaRSes := revisionsetutil.FilterRevisionSets(oldRSs, v1beta1.RevisionSetStateBeta)

	prodDiff := int32(len(cleanableProdRSes)) - prodRevHistoryLimit
	betaDiff := int32(len(cleanableBetaRSes)) - betaRevHistoryLimit
	if prodDiff <= 0 && betaDiff <= 0 {
		return nil
	}
	c.log.Infof("Cleaning up %d old replicasets from revision history limit %d", len(cleanableBetaRSes), betaRevHistoryLimit)

	sort.Sort(revisionsetutil.RevisionSetsByCreationTimestamp(cleanableBetaRSes))
	c.log.Info("Looking to cleanup old replica sets")
	for i := int32(0); i < betaDiff; i++ {
		rs := cleanableBetaRSes[i]
		// Avoid delete replica set with non-zero cluster counts, or not fully reconciled
		hasTargetClusters := rs.Spec.TargetClusters != nil && len(rs.Spec.TargetClusters) > 0
		notReconciled := rs.Generation > rs.Status.ObservedGeneration
		beingDeleted := rs.DeletionTimestamp != nil

		if hasTargetClusters || notReconciled || beingDeleted {
			c.log.Infof("Skipping cleanup of Beta RS %q: hasTargetClusters=%v, notReconciled=%v (gen=%d, observed=%d), beingDeleted=%v",
				rs.Name, hasTargetClusters, notReconciled, rs.Generation, rs.Status.ObservedGeneration, beingDeleted)
			continue
		}
		c.log.Infof("Trying to cleanup Beta replica set %q", rs.Name)
		if err := c.Client.Delete(ctx, rs); err != nil && !errors.IsNotFound(err) {
			// Return error instead of aggregating and continuing DELETEs on the theory
			// that we may be overloading the api server.
			return err
		}
	}

	c.log.Infof("Cleaning up %d old replicasets from revision history limit %d", len(cleanableProdRSes), prodRevHistoryLimit)
	sort.Sort(revisionsetutil.RevisionSetsByCreationTimestamp(cleanableProdRSes))
	c.log.Info("Looking to cleanup old replica sets")
	for i := int32(0); i < prodDiff; i++ {
		rs := cleanableProdRSes[i]
		// Avoid delete replica set with non-zero cluster counts, or not fully reconciled
		hasTargetClusters := rs.Spec.TargetClusters != nil && len(rs.Spec.TargetClusters) > 0
		notReconciled := rs.Generation > rs.Status.ObservedGeneration
		beingDeleted := rs.DeletionTimestamp != nil

		if hasTargetClusters || notReconciled || beingDeleted {
			c.log.Infof("Skipping cleanup of Prod RS %q: hasTargetClusters=%v, notReconciled=%v (gen=%d, observed=%d), beingDeleted=%v",
				rs.Name, hasTargetClusters, notReconciled, rs.Generation, rs.Status.ObservedGeneration, beingDeleted)
			continue
		}
		c.log.Infof("Trying to cleanup Prod replica set %q", rs.Name)
		if err := c.Client.Delete(ctx, rs); err != nil && !errors.IsNotFound(err) {
			// Return error instead of aggregating and continuing DELETEs on the theory
			// that we may be overloading the api server.
			return err
		}
	}

	return nil
}

// calculateRolloutConditions calculates the status conditions for ManifestWork-based rollouts
// This is simplified compared to pod-based rollouts since we don't track replica health
func (c *rolloutContext) calculateRolloutConditions(newStatus v1beta1.ManifestWorkRolloutStatus) v1beta1.ManifestWorkRolloutStatus {
	isPaused := len(newStatus.PauseConditions) > 0 || c.rollout.Spec.Paused
	totalSteps := len(c.rollout.Spec.Strategy.Steps)

	// 1. Handle Paused condition
	if isPaused {
		var pauseReason string
		var pauseMessage string

		if c.rollout.Spec.Paused {
			pauseReason = "ManuallyPaused"
			pauseMessage = "Rollout is manually paused"
		} else if len(newStatus.PauseConditions) > 0 {
			// Use the first pause condition for the message
			firstPause := newStatus.PauseConditions[0]
			pauseReason = string(firstPause.Reason)
			pauseMessage = "Rollout is paused: " + string(firstPause.Reason)
		}

		pausedCond := conditions.NewRolloutCondition(
			v1beta1.RolloutPaused,
			metav1.ConditionTrue,
			pauseReason,
			pauseMessage,
		)
		conditions.SetRolloutCondition(&newStatus, *pausedCond)
	} else {
		// Not paused, remove the paused condition if it exists
		conditions.RemoveRolloutCondition(&newStatus, v1beta1.RolloutPaused)
	}

	// 2. Handle Progressing condition
	// Rollout is progressing if:
	// - It's not completed (current step < total steps OR new RS != stable RS)
	// - It has steps to execute
	// - It's not paused (paused rollouts don't progress)
	isCompleted := c.isRolloutComplete(newStatus)

	if !isCompleted && !isPaused {
		var progressMsg string
		if newStatus.CurrentStepIndex != nil && totalSteps > 0 {
			progressMsg = "Rollout is progressing through steps (" +
				"step " + fmt.Sprintf("%d", *newStatus.CurrentStepIndex+1) +
				"/" + fmt.Sprintf("%d", totalSteps) + ")"
		} else {
			progressMsg = "Rollout is progressing"
		}

		rsName := ""
		if c.newRs != nil {
			rsName = c.newRs.Name
			progressMsg = "Updating to RevisionSet: " + rsName
		}

		progressingCond := conditions.NewRolloutCondition(
			v1beta1.RolloutProgressing,
			metav1.ConditionTrue,
			"Progressing",
			progressMsg,
		)
		conditions.SetRolloutCondition(&newStatus, *progressingCond)
	} else if isPaused {
		// Paused rollouts are not progressing
		progressingCond := conditions.NewRolloutCondition(
			v1beta1.RolloutProgressing,
			metav1.ConditionFalse,
			"RolloutPaused",
			"Rollout is paused and not progressing",
		)
		conditions.SetRolloutCondition(&newStatus, *progressingCond)
	}

	// 3. Handle Completed condition
	if isCompleted {
		completedMsg := "Rollout has completed successfully"
		if c.stableRS != nil {
			completedMsg = "All clusters updated to stable RevisionSet: " + c.stableRS.Name
		}

		completedCond := conditions.NewRolloutCondition(
			v1beta1.RolloutCompleted,
			metav1.ConditionTrue,
			"RolloutCompleted",
			completedMsg,
		)
		conditions.SetRolloutCondition(&newStatus, *completedCond)
	} else {
		// Not completed yet
		completedCond := conditions.NewRolloutCondition(
			v1beta1.RolloutCompleted,
			metav1.ConditionFalse,
			"RolloutInProgress",
			"Rollout is still in progress",
		)
		conditions.SetRolloutCondition(&newStatus, *completedCond)
	}

	return newStatus
}

// isRolloutComplete determines if the rollout has completed all steps
func (c *rolloutContext) isRolloutComplete(newStatus v1beta1.ManifestWorkRolloutStatus) bool {
	totalSteps := len(c.rollout.Spec.Strategy.Steps)

	// If there are no steps, the rollout is complete when newRs equals stableRS
	if totalSteps == 0 {
		return c.newRs != nil && c.stableRS != nil && c.newRs.Name == c.stableRS.Name
	}

	// If we have steps, check if we've completed all of them
	if newStatus.CurrentStepIndex != nil {
		// CurrentStepIndex is 0-based, so we're complete when it equals or exceeds totalSteps
		return int(*newStatus.CurrentStepIndex) >= totalSteps
	}

	// No current step index set, not complete
	return false
}
