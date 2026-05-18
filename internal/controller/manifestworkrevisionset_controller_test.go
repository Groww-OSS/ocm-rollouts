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
)

var _ = Describe("parseIgnoreFieldYAML", func() {
	Context("When parsing ignoreField data", func() {
		It("should parse YAML format correctly", func() {
			yamlData := `
- kind: Deployment
  group: apps
  jsonPointers:
    - /spec/replicas
- kind: Service
  group: ""
  name: my-service
  jqPathExpressions:
    - .spec.ports
`
			result, err := parseIgnoreFieldYAML(yamlData)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveLen(2))

			// Verify first entry
			Expect(result[0].Kind).To(Equal("Deployment"))
			Expect(result[0].Group).To(Equal("apps"))
			Expect(result[0].JSONPointers).To(Equal([]string{"/spec/replicas"}))

			// Verify second entry
			Expect(result[1].Kind).To(Equal("Service"))
			Expect(result[1].Group).To(Equal(""))
			Expect(result[1].Name).To(Equal("my-service"))
			Expect(result[1].JQPathExpressions).To(Equal([]string{".spec.ports"}))
		})

		It("should parse JSON format correctly (backwards compatibility)", func() {
			jsonData := `[{"kind":"Deployment","group":"apps","jsonPointers":["/spec/replicas"]},{"kind":"Service","name":"my-service"}]`
			result, err := parseIgnoreFieldYAML(jsonData)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveLen(2))

			Expect(result[0].Kind).To(Equal("Deployment"))
			Expect(result[0].Group).To(Equal("apps"))
			Expect(result[1].Kind).To(Equal("Service"))
			Expect(result[1].Name).To(Equal("my-service"))
		})

		It("should return nil for empty string", func() {
			result, err := parseIgnoreFieldYAML("")
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(BeNil())
		})

		It("should return error for invalid YAML", func() {
			invalidYAML := `
- kind: Deployment
  group: apps
  jsonPointers: [invalid yaml structure
`
			_, err := parseIgnoreFieldYAML(invalidYAML)
			Expect(err).To(HaveOccurred())
		})
	})
})

var _ = Describe("ManifestWorkRevisionSet Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name: resourceName,
			// Namespace is empty because ManifestWorkRevisionSet is cluster-scoped
		}
		manifestworkrevisionset := &cellv1beta1.ManifestWorkRevisionSet{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind ManifestWorkRevisionSet")
			err := k8sClient.Get(ctx, typeNamespacedName, manifestworkrevisionset)
			if err != nil && errors.IsNotFound(err) {
				// Create a minimal valid Chart.yaml
				chartYaml := map[string]interface{}{
					"apiVersion": "v2",
					"name":       "test-chart",
					"version":    "1.0.0",
				}
				chartYamlBytes, _ := json.Marshal(chartYaml)

				resource := &cellv1beta1.ManifestWorkRevisionSet{
					ObjectMeta: metav1.ObjectMeta{
						Name: resourceName,
						// No Namespace field - ManifestWorkRevisionSet is cluster-scoped
					},
					Spec: cellv1beta1.ManifestWorkRevisionSetSpec{
						State: cellv1beta1.RevisionSetStateBeta,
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
						TargetClusters: []cellv1beta1.GwCluster{},
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &cellv1beta1.ManifestWorkRevisionSet{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance ManifestWorkRevisionSet")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &ManifestWorkRevisionSetReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.
		})
	})
})
