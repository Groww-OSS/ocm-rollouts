package controller

import (
	"github.com/Groww-OSS/ocm-rollouts/internal/utils"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ManifestWorkHelper provides helper functions for creating ManifestWork resources
type ManifestWorkHelper struct {
	client client.Client
	mgr    *utils.ManifestWorkManager
}

// NewManifestWorkHelper creates a new ManifestWork helper
func NewManifestWorkHelper(client client.Client) *ManifestWorkHelper {
	return &ManifestWorkHelper{
		client: client,
		mgr:    utils.NewManifestWorkManager(client),
	}
}
