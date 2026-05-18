package log

import (
	"flag"
	"strconv"
	"strings"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	"github.com/bombsimon/logrusr/v4"
	log "github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

const (
	// RolloutKey defines the key for the rollout field
	RolloutKey = "rollout"
	// ExperimentKey defines the key for the experiment field
	ExperimentKey = "experiment"
	// AnalysisRunKey defines the key for the analysisrun field
	AnalysisRunKey = "analysisrun"
	// ServiceKey defines the key for the service field
	ServiceKey = "service"
	// IngressKey defines the key for the ingress field
	IngressKey = "ingress"
	// NamespaceKey defines the key for the namespace field
	NamespaceKey = "namespace"
)

// SetKLogLogger set the klog logger for the k8s go-client
func SetKLogLogger(logger *log.Logger) {
	klog.SetLogger(logrusr.New(logger))
}

// SetKLogLevel set the klog level for the k8s go-client
func SetKLogLevel(klogLevel int) {
	klog.InitFlags(nil)
	_ = flag.Set("logtostderr", "true")
	_ = flag.Set("v", strconv.Itoa(klogLevel))
}

// WithObject returns a logging context for an object which includes <kind>=<name> and namespace=<namespace>
func WithObject(obj runtime.Object) *log.Entry {
	logCtx := log.NewEntry(log.StandardLogger())
	gvk := obj.GetObjectKind().GroupVersionKind()
	kind := gvk.Kind
	if kind == "" {
		// it's possible for kind can be empty
		switch obj.(type) {
		case *cellv1beta1.ManifestWorkRollout:
			kind = "rollout"
		}
	}
	objectMeta, err := meta.Accessor(obj)
	if err == nil {
		logCtx = logCtx.WithField("namespace", objectMeta.GetNamespace())
		logCtx = logCtx.WithField(strings.ToLower(kind), objectMeta.GetName())
	}
	return logCtx
}

// KindNamespaceName is a helper to get kind, namespace, name from a logging context
// This is an optimization that callers can use to avoid inferring this again from a runtime.Object
func KindNamespaceName(logCtx *log.Entry) (string, string, string) {
	var kind string
	var nameIf any
	var ok bool
	if nameIf, ok = logCtx.Data["rollout"]; ok {
		kind = "Rollout"
	}
	name, _ := nameIf.(string)
	namespace, _ := logCtx.Data["namespace"].(string)
	return kind, namespace, name
}

// WithRollout returns a logging context for Rollouts
func WithRollout(rollout *cellv1beta1.ManifestWorkRollout) *log.Entry {
	return log.WithField(RolloutKey, rollout.Name).WithField(NamespaceKey, rollout.Namespace)
}

// WithRedactor returns a log entry with the inputted secret values redacted
func WithRedactor(entry log.Entry, secrets []string) *log.Entry {
	// Create a new logger instance to avoid mutating the shared logger
	newLogger := &log.Logger{
		Out:          entry.Logger.Out,
		Hooks:        entry.Logger.Hooks,
		Level:        entry.Logger.Level,
		ExitFunc:     entry.Logger.ExitFunc,
		ReportCaller: entry.Logger.ReportCaller,
		Formatter: &RedactorFormatter{
			formatter: entry.Logger.Formatter,
			secrets:   secrets,
		},
	}

	// Create a new entry with the new logger
	newEntry := &log.Entry{
		Logger:  newLogger,
		Data:    entry.Data,
		Time:    entry.Time,
		Level:   entry.Level,
		Caller:  entry.Caller,
		Message: entry.Message,
	}

	return newEntry
}

func WithVersionFields(entry *log.Entry, r *cellv1beta1.ManifestWorkRollout) *log.Entry {
	return entry.WithFields(map[string]any{
		"resourceVersion": r.ResourceVersion,
		"generation":      r.Generation,
	})
}
