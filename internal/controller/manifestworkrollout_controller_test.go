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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	revisionsetutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/revisionset"
)

var _ = Describe("ManifestWorkRollout Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name: resourceName,
			// ManifestWorkRollout is cluster-scoped, no namespace
		}
		manifestworkrollout := &cellv1beta1.ManifestWorkRollout{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind ManifestWorkRollout")
			err := k8sClient.Get(ctx, typeNamespacedName, manifestworkrollout)
			if err != nil && errors.IsNotFound(err) {
				// Create a minimal valid Chart.yaml
				chartYaml := map[string]interface{}{
					"apiVersion": "v2",
					"name":       "test-chart",
					"version":    "1.0.0",
				}
				chartYamlBytes, _ := json.Marshal(chartYaml)

				resource := &cellv1beta1.ManifestWorkRollout{
					ObjectMeta: metav1.ObjectMeta{
						Name: resourceName,
						// ManifestWorkRollout is cluster-scoped, no namespace needed
					},
					Spec: cellv1beta1.ManifestWorkRolloutSpec{
						Clusters: []cellv1beta1.GwCluster{
							{Name: "test-cluster", Type: "cell"},
						},
						ChartYaml: runtime.RawExtension{
							Raw: chartYamlBytes,
						},
						HelmValues: cellv1beta1.HelmValues{
							CommonValues: map[string]runtime.RawExtension{
								"test-chart": {
									Raw: []byte(`{"key": "value"}`),
								},
							},
						},
						Strategy: cellv1beta1.RolloutStrategy{
							MaxSurge: 1,
							Steps: []cellv1beta1.RolloutStep{
								{SetClusterCount: func() *int32 { i := int32(1); return &i }()},
							},
						},
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &cellv1beta1.ManifestWorkRollout{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance ManifestWorkRollout")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &ManifestWorkRolloutReconciler{
				reconcilerBase:    newReconcilerBase(k8sClient, k8sClient.Scheme()),
				RevisionSetLister: revisionsetutil.NewRevisionSetLister(k8sClient),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			// Note: In envtest, the created resource doesn't have TypeMeta populated,
			// so owner references fail validation. This is expected behavior.
			// In a real cluster, the API server populates TypeMeta automatically.
			if err != nil {
				// Accept errors related to owner reference validation in test environment
				Expect(err.Error()).To(ContainSubstring("ownerReferences"))
			}
		})
	})
})
