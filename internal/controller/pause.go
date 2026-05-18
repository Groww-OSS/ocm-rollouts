package controller

import (
	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	timeutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/time"
	log "github.com/sirupsen/logrus"

	// metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"time"
)

type pauseContext struct {
	rollout *v1beta1.ManifestWorkRollout
	log     *log.Entry

	addPauseReasons      []v1beta1.PauseReason
	removePauseReasons   []v1beta1.PauseReason
	clearPauseConditions bool
}

func (pCtx *pauseContext) HasAddPause() bool {
	return len(pCtx.addPauseReasons) > 0
}

func (pCtx *pauseContext) AddPauseCondition(reason v1beta1.PauseReason) {
	pCtx.addPauseReasons = append(pCtx.addPauseReasons, reason)
}

func (pCtx *pauseContext) RemovePauseCondition(reason v1beta1.PauseReason) {
	pCtx.removePauseReasons = append(pCtx.removePauseReasons, reason)
}
func (pCtx *pauseContext) ClearPauseConditions() {
	pCtx.clearPauseConditions = true
}

func (pCtx *pauseContext) CalculatePauseStatus(newStatus *v1beta1.ManifestWorkRolloutStatus) {
	if pCtx.clearPauseConditions {
		return
	}
	pCtx.CalculatePauseConditions(newStatus)
}

func (pCtx *pauseContext) CalculatePauseConditions(newStatus *v1beta1.ManifestWorkRolloutStatus) {
	now := timeutil.MetaNow()
	controllerPause := pCtx.rollout.Status.ControllerPause
	statusToRemove := map[v1beta1.PauseReason]bool{}
	for i := range pCtx.removePauseReasons {
		statusToRemove[pCtx.removePauseReasons[i]] = true
	}

	pauseAlreadyExists := map[v1beta1.PauseReason]bool{}
	newPauseConditions := []v1beta1.PauseCondition{}
	for _, cond := range pCtx.rollout.Status.PauseConditions {
		if remove := statusToRemove[cond.Reason]; !remove {
			newPauseConditions = append(newPauseConditions, cond)
		}
		pauseAlreadyExists[cond.Reason] = true
	}

	for _, reason := range pCtx.addPauseReasons {
		if exists := pauseAlreadyExists[reason]; !exists {
			pCtx.log.Infof("Adding pause reason %s with start time %s", reason, now.UTC().Format(time.RFC3339))
			cond := v1beta1.PauseCondition{
				Reason:    reason,
				StartTime: now,
			}
			newPauseConditions = append(newPauseConditions, cond)
			controllerPause = true
		}
	}

	if len(newPauseConditions) == 0 {
		return
	}
	newStatus.ControllerPause = controllerPause
	newStatus.PauseConditions = newPauseConditions
}

func getPauseCondition(rollout *v1beta1.ManifestWorkRollout, reason v1beta1.PauseReason) *v1beta1.PauseCondition {
	for i := range rollout.Status.PauseConditions {
		if rollout.Status.PauseConditions[i].Reason == reason {
			return &rollout.Status.PauseConditions[i]
		}
	}
	return nil
}

func (pCtx *pauseContext) CompletedPauseStep(pause v1beta1.PauseStep) bool {
	rollout := pCtx.rollout
	pauseCondition := getPauseCondition(rollout, v1beta1.PauseReasonPauseStep)

	if rollout.Status.ControllerPause && pauseCondition == nil {
		pCtx.log.Info("Rollout has been unpaused")
		return true
	} else if pause.Duration != nil && pauseCondition != nil {
		expiredTime := pauseCondition.StartTime.Add(time.Duration(pause.DurationSeconds()) * time.Second)
		if timeutil.MetaNow().After(expiredTime) {
			pCtx.log.Info("Rollout has waited the duration of the pause step")
			return true
		}
	}
	return false
}

// // For longer wait times implement a 1 minute requeue logic , so that controller is free most of the time
// func (c *rolloutContext) checkEnqueueRolloutDuringWait(startTime metav1.Time, durationInSeconds int32) {
// 	now := timeutil.MetaNow()
// 	expiredTime := startTime.Add(time.Duration(durationInSeconds) * time.Second)
// 	nextResync := now.Add(c.resyncPeriod)
// 	if nextResync.After(expiredTime) && expiredTime.After(now.Time) {
// 		timeRemaining := expiredTime.Sub(now.Time)
// 		c.log.Infof("Enqueueing Rollout in %s seconds", timeRemaining.String())

// 		logCtx := logutil.WithRollout(c.rollout)
// 		logCtx.Info("rollout enqueue during wait")

// 		c.enqueueRolloutAfter(c.rollout, timeRemaining)
// 	}
// }
