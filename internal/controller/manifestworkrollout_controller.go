/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	logutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/log"
	revisionsetutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/revisionset"
	timeutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/time"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// ManifestWorkRolloutReconciler reconciles a ManifestWorkRollout object
type ManifestWorkRolloutReconciler struct {
	reconcilerBase
	RevisionSetLister *revisionsetutil.RevisionSetLister
}

// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrollouts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrollouts/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrollouts/finalizers,verbs=update
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrevisionsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrevisionsets/status,verbs=get;update;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// the ManifestWorkRollout object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/reconcile
func (reconciler *ManifestWorkRolloutReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	startTime := timeutil.Now()

	// Fetch the ManifestWorkRollout instance
	rollout := &cellv1beta1.ManifestWorkRollout{}
	err := reconciler.Client.Get(ctx, req.NamespacedName, rollout)
	if err != nil {
		if errors.IsNotFound(err) {
			// Rollout was deleted, nothing to do
			log.Info("ManifestWorkRollout resource not found. Ignoring since object must be deleted")
			return ctrl.Result{}, nil
		}
		// Error reading the object - requeue the request
		log.Error(err, "Failed to get ManifestWorkRollout")
		return ctrl.Result{}, err
	}

	// Remarshal the rollout to normalize all fields so that when we calculate hashes against the
	// rollout spec and pod template spec, the hash will be consistent. See issue #70 in argo-rollouts repo
	// This also returns a copy of the rollout to prevent mutation of the informer cache.
	r, err := remarshalRollout(rollout)
	if err != nil {
		logCtx := logutil.WithRollout(rollout)
		logCtx.Errorf("failed to remarshal rollout: %v", err)
		return ctrl.Result{}, err
	}
	logCtx := logutil.WithRollout(r)
	logCtx = logutil.WithVersionFields(logCtx, r)
	logCtx.Info("Started syncing rollout")

	defer func() {
		duration := time.Since(startTime)
		// TODO : Implement metrics server
		// reconciler.metricsServer.IncRolloutReconcile(r, duration)
		logCtx.WithField("time_ms", duration.Seconds()*1e3).Info("Reconciliation completed")
	}()

	roCtx, err := reconciler.newRolloutContext(r)

	// Handle errors first
	if err != nil {
		if _, ok := err.(*field.Error); ok {
			// For validation errors, create log context if roCtx is available
			if roCtx != nil {
				logCtx = logutil.WithRollout(roCtx.rollout)
			}
			logCtx.Info("rollout enqueue due to validation error")
			// We want to frequently requeue rollouts with InvalidSpec errors, because the error
			// condition might be timing related (e.g. the Rollout was applied before the Service).
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		logCtx.Errorf("newRolloutContext err %v", err)
		// Return error so reconciliation retries and metrics see it
		return ctrl.Result{}, err
	}

	// After handling err, check if roCtx is nil (which shouldn't happen if err is nil)
	if roCtx == nil {
		logCtx.Error("newRolloutContext returned nil context without error - this is a bug")
		return ctrl.Result{}, fmt.Errorf("newRolloutContext returned nil context without error")
	}

	result, err := roCtx.reconcile()
	if err != nil {
		logCtx.Errorf("roCtx.reconcile err %v", err)
		// return an err here so that we do not update the informer cache with a "bad" rollout object, for the case when
		// we get an error during reconciliation but c.newRollout still gets updated this can happen in syncReplicaSetRevision
		// https://github.com/argoproj/argo-rollouts/issues/2522#issuecomment-1492181154 I also believe there are other cases
		// that newRollout can get updated while we get an error during reconciliation
		return ctrl.Result{}, err
	}
	// TODO : Implement writeBackToInformer
	// if roCtx.newRollout != nil {
	// 	 reconciler.writeBackToInformer(roCtx.newRollout)
	// }
	return result, nil
}

func remarshalRollout(r *cellv1beta1.ManifestWorkRollout) (*cellv1beta1.ManifestWorkRollout, error) {
	rolloutBytes, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal rollout: %w", err)
	}
	var remarshalled cellv1beta1.ManifestWorkRollout
	err = json.Unmarshal(rolloutBytes, &remarshalled)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal rollout: %w", err)
	}
	return &remarshalled, nil
}

func (r *ManifestWorkRolloutReconciler) newRolloutContext(rollout *cellv1beta1.ManifestWorkRollout) (*rolloutContext, error) {

	rsList, err := r.getRevisionSetsForRollout(rollout)
	if err != nil {
		return nil, err
	}

	newRS := revisionsetutil.FindNewRevisionSet(rollout, rsList)
	inProgressRSs := revisionsetutil.FindInProgressRevisionSets(rollout, newRS, rsList)
	// Last Revision Set which was fully deployed
	stableRS := revisionsetutil.GetStableRevisionSet(rollout, newRS, rsList)
	inactiveOldRSs := revisionsetutil.GetInactiveOldRevisionSets(rollout, newRS, inProgressRSs, stableRS, rsList)

	logCtx := logutil.WithRollout(rollout)
	roCtx := rolloutContext{
		reconcilerBase: r.reconcilerBase,
		rollout:        rollout,
		log:            logCtx,
		newRs:          newRS,
		inProgressRSs:  inProgressRSs,
		stableRS:       stableRS,
		allRSs:         rsList,
		otherRSs:       inactiveOldRSs,
		newStatus: cellv1beta1.ManifestWorkRolloutStatus{
			CurrentHelmValuesHash: rollout.Status.CurrentHelmValuesHash,
			StableRevisionSet:     rollout.Status.StableRevisionSet,
		},
		pauseContext: &pauseContext{
			rollout: rollout,
			log:     logCtx,
		},
	}

	// TODO: Get Rollout Validation errors
	// err = roCtx.getRolloutValidationErrors()
	// if err != nil {
	// 	if vErr, ok := err.(*field.Error); ok {
	// 		err := roCtx.createInvalidRolloutCondition(vErr, roCtx.rollout)
	// 		if err != nil {
	// 			return nil, err
	// 		}
	// 		return nil, vErr
	// 	}
	// 	return nil, err
	// }

	if roCtx.newRs == nil {
		roCtx.newRs, err = roCtx.createDesiredRevisionSet()
		if err != nil {
			return nil, err
		}
		roCtx.inProgressRSs = revisionsetutil.FindInProgressRevisionSets(roCtx.rollout, roCtx.newRs, rsList)
		roCtx.stableRS = revisionsetutil.GetStableRevisionSet(roCtx.rollout, roCtx.newRs, rsList)
		roCtx.allRSs = append(rsList, roCtx.newRs)
	}

	// if rolloututil.IsFullyPromoted(rollout) && roCtx.pauseContext.IsAborted() {
	// 	logCtx.Warnf("Removing abort condition from fully promoted rollout")
	// 	roCtx.pauseContext.RemoveAbort()
	// }

	return &roCtx, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ManifestWorkRolloutReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// Initialize the reconcilerBase if not already set
	if r.Client == nil {
		r.reconcilerBase = newReconcilerBase(mgr.GetClient(), mgr.GetScheme())
	}

	// Initialize the RevisionSetLister if not already set
	if r.RevisionSetLister == nil {
		r.RevisionSetLister = revisionsetutil.NewRevisionSetLister(mgr.GetClient())
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&cellv1beta1.ManifestWorkRollout{}).
		Owns(&cellv1beta1.ManifestWorkRevisionSet{}).
		Named("manifestworkrollout").
		Complete(r)
}

func (c *ManifestWorkRolloutReconciler) getRevisionSetsForRollout(r *cellv1beta1.ManifestWorkRollout) ([]*cellv1beta1.ManifestWorkRevisionSet, error) {
	ctx := context.TODO()
	// List all ReplicaSets to find those we own but that no longer match our
	// selector. They will be orphaned by ClaimReplicaSets().
	rsList, err := c.RevisionSetLister.GetRevisionSetsForRollout(ctx, r)
	if err != nil {
		return nil, err
	}
	return rsList, nil
}
