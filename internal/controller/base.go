package controller

import (
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// reconcilerBase contains common fields and methods shared across reconcilers and contexts
type reconcilerBase struct {
	Client client.Client
	Scheme *runtime.Scheme
}

// newReconcilerBase creates a new reconcilerBase instance
func newReconcilerBase(c client.Client, s *runtime.Scheme) reconcilerBase {
	return reconcilerBase{
		Client: c,
		Scheme: s,
	}
}
