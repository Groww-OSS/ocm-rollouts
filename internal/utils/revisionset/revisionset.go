package revisionset

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"strconv"

	"github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	hash "github.com/Groww-OSS/ocm-rollouts/internal/utils/hash"
	logutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/log"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
)

// RevisionSetsByCreationTimestamp sorts a list of RevisionSet by creation timestamp, using their names as a tie breaker.
type RevisionSetsByCreationTimestamp []*v1beta1.ManifestWorkRevisionSet

func (o RevisionSetsByCreationTimestamp) Len() int      { return len(o) }
func (o RevisionSetsByCreationTimestamp) Swap(i, j int) { o[i], o[j] = o[j], o[i] }
func (o RevisionSetsByCreationTimestamp) Less(i, j int) bool {
	if o[i].CreationTimestamp.Equal(&o[j].CreationTimestamp) {
		return o[i].Name < o[j].Name
	}
	return o[i].CreationTimestamp.Before(&o[j].CreationTimestamp)
}

// HelmValuesOrStepsChanged detects if there is a change in either the helm values, or steps
func HelmValuesOrStepsChanged(rollout *v1beta1.ManifestWorkRollout, newRS *v1beta1.ManifestWorkRevisionSet) bool {
	if checkStepHashChange(rollout) {
		return true
	}
	if CheckHelmValuesChange(rollout, newRS) {
		return true
	}
	return false
}

// checkStepHashChange indicates if the rollout's step for the strategy have changed. This causes the rollout to reset the
// currentStepIndex to zero. If there was no previously recorded step hash to compare to the function defaults to true
func checkStepHashChange(rollout *v1beta1.ManifestWorkRollout) bool {

	if rollout.Status.CurrentStepHash == "" {
		return true
	}
	stepsHash := hash.ComputeStepHash(rollout)
	if rollout.Status.CurrentStepHash != stepsHash {
		logCtx := logutil.WithRollout(rollout)
		logCtx.Infof("Canary steps change detected (new: %s, old: %s)", stepsHash, rollout.Status.CurrentStepHash)
		return true
	}
	return false
}

// checkHelmValuesChange indicates if the rollout spec has changed indicating that the rollout needs to reset the
// currentStepIndex to zero. If there is no previous helm config spec to compare to the function defaults to false
func CheckHelmValuesChange(rollout *v1beta1.ManifestWorkRollout, newRS *v1beta1.ManifestWorkRevisionSet) bool {
	if rollout.Status.CurrentHelmValuesHash == "" {
		return false
	}
	helmConfigHash := hash.ComputeHelmConfigsHash(rollout.Spec.ChartYaml.Raw, &rollout.Spec.HelmValues, rollout.Spec.ReleaseConfig, rollout.Spec.ConfigMapChecksum, rollout.Status.CollisionCount)
	if newRS != nil {
		helmConfigHash = GetHelmConfigHash(newRS)
	}
	if rollout.Status.CurrentHelmValuesHash != helmConfigHash {
		logCtx := logutil.WithRollout(rollout)
		logCtx.Infof("Helm config change detected (new: %s, old: %s)", helmConfigHash, rollout.Status.CurrentHelmValuesHash)
		return true
	}
	return false
}

func GetHelmConfigHash(rs *v1beta1.ManifestWorkRevisionSet) string {
	if rs == nil || rs.Labels == nil {
		return ""
	}
	return rs.Labels[v1beta1.DefaultRolloutUniqueLabelKey]
}

// FindNewRevisionSet returns the new RS this given rollout targets from the given list.
// Returns nil if the RevisionSet does not exist in the list.
func FindNewRevisionSet(rollout *v1beta1.ManifestWorkRollout, rsList []*v1beta1.ManifestWorkRevisionSet) *v1beta1.ManifestWorkRevisionSet {

	var newRSList []*v1beta1.ManifestWorkRevisionSet
	for _, rs := range rsList {
		if rs != nil {
			newRSList = append(newRSList, rs)
		}
	}
	rsList = newRSList
	sort.Sort(RevisionSetsByCreationTimestamp(rsList))
	// First, attempt to find the replicaset using our own hashing
	helmConfigHash := hash.ComputeHelmConfigsHash(rollout.Spec.ChartYaml.Raw, &rollout.Spec.HelmValues, rollout.Spec.ReleaseConfig, rollout.Spec.ConfigMapChecksum, rollout.Status.CollisionCount)
	if rs := searchRsByHash(rsList, helmConfigHash); rs != nil {
		return rs
	}

	// Iterate the ReplicaSet list again, this time doing a deep equal against the template specs.
	// This covers the corner case in which the reason we did not find the replicaset, was because
	// of a change in the controller.ComputeHash function (e.g. due to an update of k8s libraries).
	// When this (rare) situation arises, we do not want to return nil, since nil is considered a
	// PodTemplate change, which in turn would triggers an unexpected redeploy of the replicaset.
	for _, rs := range rsList {
		// Remove injected canary/stable metadata from spec.template.metadata before comparing
		rsCopy := rs.DeepCopy()

		if HelmConfigsEqualIgnoreHash(rsCopy, rollout.Spec.ChartYaml, rollout.Spec.HelmValues, rollout.Spec.ReleaseConfig, rollout.Spec.ConfigMapChecksum) {
			logCtx := logutil.WithRollout(rollout)
			logCtx.Infof("Helm configs hash changed (expected: %s, actual: %s)", helmConfigHash, rs.Labels[v1beta1.DefaultRolloutUniqueLabelKey])
			return rs
		}
	}
	// new ReplicaSet does not exist.

	return nil
}

func FindInProgressRevisionSets(rollout *v1beta1.ManifestWorkRollout,
	newRs *v1beta1.ManifestWorkRevisionSet,
	rsList []*v1beta1.ManifestWorkRevisionSet) []*v1beta1.ManifestWorkRevisionSet {
	var inProgressRSList []*v1beta1.ManifestWorkRevisionSet
	for _, rs := range rsList {
		if newRs != nil && newRs.UID == rs.UID {
			continue
		}
		if rs != nil && rs.Spec.TargetClusters != nil && len(rs.Spec.TargetClusters) > 0 {
			inProgressRSList = append(inProgressRSList, rs)
		}
	}
	return inProgressRSList
}

func GetStableRevisionSet(rollout *v1beta1.ManifestWorkRollout,
	newRS *v1beta1.ManifestWorkRevisionSet,
	rsList []*v1beta1.ManifestWorkRevisionSet) *v1beta1.ManifestWorkRevisionSet {
	if rollout.Status.StableRevisionSet == "" {
		return nil
	}
	if newRS != nil && newRS.Labels != nil && newRS.Labels[v1beta1.DefaultRolloutUniqueLabelKey] == rollout.Status.StableRevisionSet {
		return newRS
	}
	for i := range rsList {
		rs := rsList[i]
		if rs != nil {
			if rs.Labels[v1beta1.DefaultRolloutUniqueLabelKey] == rollout.Status.StableRevisionSet {
				return rs
			}
		}
	}
	return nil
}

// HelmConfigsEqualIgnoreHash returns true if the chartYaml, HelmValues, ReleaseConfig, and ConfigMapChecksum
// in the RevisionSet are equal to the desired ones, ignoring the diff in the hash label value.
// We ignore the helm-configs-hash because:
//  1. The hash result would be different upon API changes
//  2. The rollout template won't have hash labels
//
// NOTE: This is similar to Argo Rollouts' PodTemplateEqualIgnoreHash, but adapted for HelmConfigs comparison.
func HelmConfigsEqualIgnoreHash(liveRS *v1beta1.ManifestWorkRevisionSet, desiredChartYaml runtime.RawExtension, desiredHelmValues v1beta1.HelmValues, desiredReleaseConfig *v1beta1.ReleaseConfig, desiredConfigMapChecksum string) bool {
	if liveRS == nil {
		return false
	}

	// Compare ChartYaml
	if !rawExtensionEqual(&liveRS.Spec.ChartYaml, &desiredChartYaml) {
		return false
	}

	// Compare CommonValues (map)
	if !commonValuesMapEqual(liveRS.Spec.HelmValues.CommonValues, desiredHelmValues.CommonValues) {
		return false
	}

	// Compare ClusterOverrides (nested map)
	if !clusterOverridesMapEqual(liveRS.Spec.HelmValues.ClusterOverrides, desiredHelmValues.ClusterOverrides) {
		return false
	}

	// Compare ReleaseConfig
	if !releaseConfigEqual(liveRS.Spec.ReleaseConfig, desiredReleaseConfig) {
		return false
	}

	// Compare ConfigMapChecksum
	if liveRS.Spec.ConfigMapChecksum != desiredConfigMapChecksum {
		return false
	}

	return true
}

// releaseConfigEqual compares two ReleaseConfig pointers for equality
func releaseConfigEqual(a, b *v1beta1.ReleaseConfig) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.ReleaseName == b.ReleaseName && a.ReleaseNamespace == b.ReleaseNamespace
}

// rawExtensionEqual compares two runtime.RawExtension objects semantically
func rawExtensionEqual(a, b *runtime.RawExtension) bool {
	// Handle nil cases
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Handle empty Raw fields
	aEmpty := len(a.Raw) == 0
	bEmpty := len(b.Raw) == 0

	if aEmpty && bEmpty {
		return true
	}
	if aEmpty || bEmpty {
		return false
	}

	// First try byte comparison (fast path)
	if bytes.Equal(a.Raw, b.Raw) {
		return true
	}

	// If bytes don't match, try semantic comparison
	return semanticJSONEqual(a.Raw, b.Raw)
}

// semanticJSONEqual compares JSON semantically
func semanticJSONEqual(a, b []byte) bool {
	var aObj, bObj interface{}

	// Unmarshal first JSON
	if err := json.Unmarshal(a, &aObj); err != nil {
		// If unmarshal fails, not valid JSON - fall back to byte comparison
		return false
	}

	// Unmarshal second JSON
	if err := json.Unmarshal(b, &bObj); err != nil {
		return false
	}

	// Deep equal comparison
	return reflect.DeepEqual(aObj, bObj)
}

// commonValuesMapEqual compares two commonValues maps for equality
func commonValuesMapEqual(a, b map[string]runtime.RawExtension) bool {
	if len(a) != len(b) {
		return false
	}

	for key, aVal := range a {
		bVal, exists := b[key]
		if !exists {
			return false
		}
		if !rawExtensionEqual(&aVal, &bVal) {
			return false
		}
	}

	return true
}

// clusterOverridesMapEqual compares two cluster override nested maps for equality
func clusterOverridesMapEqual(a, b map[string]map[string]runtime.RawExtension) bool {
	if len(a) != len(b) {
		return false
	}

	for clusterKey, aChartMap := range a {
		bChartMap, exists := b[clusterKey]
		if !exists {
			return false
		}
		if !commonValuesMapEqual(aChartMap, bChartMap) {
			return false
		}
	}

	return true
}

func searchRsByHash(rsList []*v1beta1.ManifestWorkRevisionSet, hash string) *v1beta1.ManifestWorkRevisionSet {
	for _, rs := range rsList {
		if rs.Labels[v1beta1.DefaultRolloutUniqueLabelKey] == hash {
			return rs
		}
	}
	return nil
}

// IsStableRevisionSet checks if a RevisionSet is marked as stable
func IsStableRevisionSet(rs *v1beta1.ManifestWorkRevisionSet) bool {
	if rs == nil || rs.Labels == nil {
		return false
	}
	return rs.Labels[v1beta1.StableRevisionSetLabel] == "true"
}

// FindStableRevisionSet returns the RevisionSet marked as stable
func FindStableRevisionSet(allRSs []*v1beta1.ManifestWorkRevisionSet) *v1beta1.ManifestWorkRevisionSet {
	for _, rs := range allRSs {
		if IsStableRevisionSet(rs) {
			return rs
		}
	}
	return nil
}

// MaxRevision returns the max beta revision number among all the given RevisionSets
// Reads from annotations following Kubernetes ReplicaSet pattern
func MaxRevision(allRSs []*v1beta1.ManifestWorkRevisionSet) int64 {
	max := int64(0)
	for _, rs := range allRSs {
		if rs != nil && rs.Annotations != nil {
			if rev, err := strconv.ParseInt(rs.Annotations[v1beta1.RevisionAnnotation], 10, 64); err == nil && rev > max {
				max = rev
			}
		}
	}
	return max
}

// MaxProdRevision returns the max prod revision number among all the given RevisionSets
// Reads from annotations following Kubernetes ReplicaSet pattern
func MaxProdRevision(allRSs []*v1beta1.ManifestWorkRevisionSet) int64 {
	max := int64(0)
	for _, rs := range allRSs {
		if rs != nil && rs.Annotations != nil {
			if prodRev, err := strconv.ParseInt(rs.Annotations[v1beta1.ProdRevisionAnnotation], 10, 64); err == nil && prodRev > max {
				max = prodRev
			}
		}
	}
	return max
}

// ComputeNextRevision computes the next revision number based on the RevisionSet state
// For Beta state, it increments the beta revision (prodRev = 0)
// For Prod state, it increments the prod revision
func ComputeNextRevision(allRSs []*v1beta1.ManifestWorkRevisionSet, state v1beta1.RevisionSetState) (rev int64, prodRev int64) {
	switch state {
	case v1beta1.RevisionSetStateBeta:
		// New beta revision
		rev = MaxRevision(allRSs) + 1
		prodRev = 0
	case v1beta1.RevisionSetStateProd:
		// Promotion to production
		rev = MaxRevision(allRSs)
		prodRev = MaxProdRevision(allRSs) + 1
	default:
		// Default to beta
		rev = MaxRevision(allRSs) + 1
		prodRev = 0
	}
	return rev, prodRev
}

func FilterRevisionSets(allRSs []*v1beta1.ManifestWorkRevisionSet, state v1beta1.RevisionSetState) []*v1beta1.ManifestWorkRevisionSet {
	var rsList []*v1beta1.ManifestWorkRevisionSet
	for _, rs := range allRSs {
		if rs != nil && rs.Spec.State == state {
			rsList = append(rsList, rs)
		}
	}
	return rsList
}

func IsActive(rs *v1beta1.ManifestWorkRevisionSet) bool {
	// TODO : Decide should we use annotations to decide if revision set was stable once .
	// Argo Rollouts only rolls back to an old replica set with full steps at once when the replica set had some active replicas
	return true
}

// GetInactiveOldRevisionSets returns old RevisionSets that are neither stable nor in progress
// These are candidates for cleanup based on revision history limits
func GetInactiveOldRevisionSets(
	rollout *v1beta1.ManifestWorkRollout,
	newRS *v1beta1.ManifestWorkRevisionSet,
	inProgressRSs []*v1beta1.ManifestWorkRevisionSet,
	stableRS *v1beta1.ManifestWorkRevisionSet,
	allRSs []*v1beta1.ManifestWorkRevisionSet,
) []*v1beta1.ManifestWorkRevisionSet {
	var inactiveRSs []*v1beta1.ManifestWorkRevisionSet

	// Build a set of UIDs to exclude
	excludeUIDs := make(map[string]bool)

	// Exclude new/current RevisionSet
	if newRS != nil {
		excludeUIDs[string(newRS.UID)] = true
	}

	// Exclude stable RevisionSet
	if stableRS != nil {
		excludeUIDs[string(stableRS.UID)] = true
	}

	// Exclude in-progress RevisionSets
	for _, rs := range inProgressRSs {
		if rs != nil {
			excludeUIDs[string(rs.UID)] = true
		}
	}

	// Filter out excluded RevisionSets
	for _, rs := range allRSs {
		if rs != nil {
			if _, excluded := excludeUIDs[string(rs.UID)]; !excluded {
				inactiveRSs = append(inactiveRSs, rs)
			}
		}
	}

	return inactiveRSs
}

func ResetCurrentStepIndex(rollout *v1beta1.ManifestWorkRollout) *int32 {
	if len(rollout.Spec.Strategy.Steps) > 0 {
		return ptr.To[int32](0)
	}
	return nil
}

func AtDesiredClusterCountsForNewRevision(rollout *v1beta1.ManifestWorkRollout,
	newRS *v1beta1.ManifestWorkRevisionSet,
	stableRS *v1beta1.ManifestWorkRevisionSet,
	inProgressRSs []*v1beta1.ManifestWorkRevisionSet) bool {
	return true
}
