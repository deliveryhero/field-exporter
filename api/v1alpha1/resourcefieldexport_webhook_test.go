package v1alpha1

import (
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive
	. "github.com/onsi/gomega"    //nolint:revive
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

var _ = Describe("ResourceFieldExport Webhook", func() {
	_ = Context("on create", func() {
		var rfe *ResourceFieldExport
		BeforeEach(func() {
			rfe = &ResourceFieldExport{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "invalid-source",
					Namespace: "default",
				},
				Spec: ResourceFieldExportSpec{
					From: ResourceRef{
						APIVersion: "redis.cnrm.cloud.google.com/v1beta1",
						Kind:       "RedisInstance",
						Name:       "sensitive-secret",
					},
					To: DestinationRef{
						Type: ConfigMap,
						Name: "compromised",
					},
					RequiredFields: &RequiredFields{StatusConditions: []StatusCondition{
						{
							Type:   "Ready",
							Status: "True",
						},
					}},
					Outputs: []Output{
						{
							Key:  "ip",
							Path: ".status.ip",
						},
					},
				},
			}
		})

		_ = When("source resource is valid", func() {
			It("succeeds", func() {
				Expect(k8sClient.Create(ctx, rfe)).Should(Succeed())
			})
		})

		_ = When("source resource is invalid", func() {
			It("fails", func() {
				rfe.Spec.From = ResourceRef{
					APIVersion: "v1",
					Kind:       "Secret",
					Name:       "super-sensitive",
				}
				Expect(k8sClient.Create(ctx, rfe)).Should(MatchError(ContainSubstring("unsupported GroupVersion v1")))
			})
		})

		_ = When("source resource is unknown", func() {
			It("fails", func() {
				rfe.Spec.From.Kind = "RedisCluster"
				Expect(k8sClient.Create(ctx, rfe)).Should(MatchError(ContainSubstring("unsupported resource: redis.cnrm.cloud.google.com/v1beta1, Kind=RedisCluster")))
			})
		})

		_ = When("source CRD is installed after the webhook started", func() {
			It("succeeds without restarting", func() {
				crd := &apiextensionsv1.CustomResourceDefinition{
					ObjectMeta: metav1.ObjectMeta{Name: "lateinstalledwidgets.rds.services.k8s.aws"},
					Spec: apiextensionsv1.CustomResourceDefinitionSpec{
						Group: "rds.services.k8s.aws",
						Names: apiextensionsv1.CustomResourceDefinitionNames{
							Kind:     "LateInstalledWidget",
							ListKind: "LateInstalledWidgetList",
							Plural:   "lateinstalledwidgets",
							Singular: "lateinstalledwidget",
						},
						Scope: apiextensionsv1.NamespaceScoped,
						Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
							Name:    "v1alpha1",
							Served:  true,
							Storage: true,
							Schema: &apiextensionsv1.CustomResourceValidation{
								OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
									Type:                   "object",
									XPreserveUnknownFields: ptr.To(true),
								},
							},
						}},
					},
				}
				Expect(k8sClient.Create(ctx, crd)).Should(Succeed())
				DeferCleanup(func() { Expect(k8sClient.Delete(ctx, crd)).Should(Succeed()) })

				rfe.Name = "late-installed-source"
				rfe.Spec.From = ResourceRef{
					APIVersion: "rds.services.k8s.aws/v1alpha1",
					Kind:       "LateInstalledWidget",
					Name:       "widget",
				}
				Eventually(func() error { return k8sClient.Create(ctx, rfe) }, 30*time.Second, 500*time.Millisecond).Should(Succeed())
			})
		})

		_ = When("output path is invalid", func() {
			It("fails", func() {
				rfe.Spec.Outputs[0].Key = "**&&&&"
				Expect(k8sClient.Create(ctx, rfe)).Should(MatchError(ContainSubstring(`output key **&&&& is invalid: unexpected token "*"`)))
			})
		})
	})
})
