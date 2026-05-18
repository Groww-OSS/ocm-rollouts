package hash

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
)

// ComputeStepHash returns a hash value calculated from the Rollout's steps.
func ComputeStepHash(rollout *cellv1beta1.ManifestWorkRollout) string {
	rolloutStepHasher := fnv.New32a()
	stepsBytes, err := json.Marshal(rollout.Spec.Strategy.Steps)
	if err != nil {
		panic(err)
	}
	clusterListBytes, err := json.Marshal(rollout.Spec.Clusters)
	if err != nil {
		panic(err)
	}
	_, err = rolloutStepHasher.Write(stepsBytes)
	if err != nil {
		panic(err)
	}
	_, err = rolloutStepHasher.Write(clusterListBytes)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", rolloutStepHasher.Sum32())
}

// ComputeHelmConfigsHash returns a hash value calculated from chartYaml, helmValues, releaseConfig, and configMapChecksum.
// This includes the chart configuration, values, release config, and ConfigMap checksum to ensure any change triggers a new revision.
func ComputeHelmConfigsHash(chartYaml []byte, helmValues *cellv1beta1.HelmValues, releaseConfig *cellv1beta1.ReleaseConfig, configMapChecksum string, collisionCount *int32) string {
	hasher := fnv.New32a()

	// Hash chartYaml
	if len(chartYaml) > 0 {
		// Write cannot fail for fnv hash, ignoring error
		_, _ = hasher.Write(chartYaml)
	}

	// Hash helm values
	helmValuesBytes, err := json.Marshal(helmValues)
	if err != nil {
		// This should never happen with valid HelmValues struct
		helmValuesBytes = []byte("{}")
	}
	_, _ = hasher.Write(helmValuesBytes)

	// Hash release config if present
	if releaseConfig != nil {
		releaseConfigBytes, err := json.Marshal(releaseConfig)
		if err != nil {
			releaseConfigBytes = []byte("{}")
		}
		_, _ = hasher.Write(releaseConfigBytes)
	}

	// Hash configMapChecksum if present
	// This ensures changes to the multi-cluster-config ConfigMap (e.g., ignoreField)
	// will trigger a new RevisionSet creation
	if configMapChecksum != "" {
		_, _ = hasher.Write([]byte(configMapChecksum))
	}

	// Add collision count if present
	if collisionCount != nil {
		collisionCountBytes := make([]byte, 8)
		binary.LittleEndian.PutUint32(collisionCountBytes, uint32(*collisionCount))
		_, _ = hasher.Write(collisionCountBytes)
	}
	return fmt.Sprint(hasher.Sum32())
}
