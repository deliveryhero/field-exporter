package resourcefieldexport

import (
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive
	. "github.com/onsi/gomega"    //nolint:revive
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	gdpv1alpha1 "github.com/deliveryhero/field-exporter/api/v1alpha1"
)

func init() {
	utilruntime.Must(apiextensionsv1.AddToScheme(scheme.Scheme))
	watchSyncInterval = 500 * time.Millisecond
}

var _ = Describe("Source CRD installed after the controller started", func() {
	const namespace = "default"

	It("reconciles the export when the source becomes ready", func() {
		time.Sleep(2 * time.Second) // let the startup sync finish, so the CRD below is installed after it
		crd := &apiextensionsv1.CustomResourceDefinition{
			ObjectMeta: metav1.ObjectMeta{Name: "latewatchwidgets.rds.services.k8s.aws"},
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{
				Group: "rds.services.k8s.aws",
				Names: apiextensionsv1.CustomResourceDefinitionNames{
					Kind:     "LateWatchWidget",
					ListKind: "LateWatchWidgetList",
					Plural:   "latewatchwidgets",
					Singular: "latewatchwidget",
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
					Subresources: &apiextensionsv1.CustomResourceSubresources{
						Status: &apiextensionsv1.CustomResourceSubresourceStatus{},
					},
				}},
			},
		}
		Expect(k8sClient.Create(ctx, crd)).Should(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, crd)).Should(Succeed()) })

		widget := &unstructured.Unstructured{}
		widget.SetAPIVersion("rds.services.k8s.aws/v1alpha1")
		widget.SetKind("LateWatchWidget")
		widget.SetName("widget")
		widget.SetNamespace(namespace)
		Eventually(func() error { return k8sClient.Create(ctx, widget) }, 30*time.Second, 500*time.Millisecond).Should(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, widget)).Should(Succeed()) })

		output := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "late-watch-out", Namespace: namespace}}
		Expect(k8sClient.Create(ctx, output)).Should(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, output)).Should(Succeed()) })

		export := &gdpv1alpha1.ResourceFieldExport{
			ObjectMeta: metav1.ObjectMeta{Name: "late-watch-export", Namespace: namespace},
			Spec: gdpv1alpha1.ResourceFieldExportSpec{
				From: gdpv1alpha1.ResourceRef{
					APIVersion: "rds.services.k8s.aws/v1alpha1",
					Kind:       "LateWatchWidget",
					Name:       "widget",
				},
				To: gdpv1alpha1.DestinationRef{Type: gdpv1alpha1.Secret, Name: output.Name},
				RequiredFields: &gdpv1alpha1.RequiredFields{StatusConditions: []gdpv1alpha1.StatusCondition{
					{Type: "Ready", Status: "True"},
				}},
				Outputs: []gdpv1alpha1.Output{{Key: "host", Path: ".status.endpoint"}},
			},
		}
		Expect(k8sClient.Create(ctx, export)).Should(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, export)).Should(Succeed()) })

		Eventually(func() bool {
			current := &gdpv1alpha1.ResourceFieldExport{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(export), current); err != nil {
				return false
			}
			for _, condition := range current.Status.Conditions {
				if condition.Type == readyCondition && condition.Status == corev1.ConditionFalse {
					return true
				}
			}
			return false
		}, 30*time.Second, 200*time.Millisecond).Should(BeTrue(), "export should wait for the source to be ready")

		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(widget), widget)).Should(Succeed())
		Expect(unstructured.SetNestedField(widget.Object, "redis.example.internal", "status", "endpoint")).Should(Succeed())
		Expect(unstructured.SetNestedSlice(widget.Object, []interface{}{
			map[string]interface{}{"type": "Ready", "status": "True"},
		}, "status", "conditions")).Should(Succeed())
		Expect(k8sClient.Status().Update(ctx, widget)).Should(Succeed())

		Eventually(func() string {
			current := &corev1.Secret{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(output), current); err != nil {
				return ""
			}
			return string(current.Data["host"])
		}, 30*time.Second, 200*time.Millisecond).Should(Equal("redis.example.internal"))
	})
})
