package resourcefieldexport

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/source"

	"github.com/deliveryhero/field-exporter/internal/resourcemanager"
)

type fakeDiscovery struct {
	mu   sync.Mutex
	gvks []schema.GroupVersionKind
}

func (f *fakeDiscovery) register(gvk schema.GroupVersionKind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gvks = append(f.gvks, gvk)
}

func (f *fakeDiscovery) ServerPreferredResources() ([]*metav1.APIResourceList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	lists := make([]*metav1.APIResourceList, 0, len(f.gvks))
	for _, gvk := range f.gvks {
		lists = append(lists, &metav1.APIResourceList{
			GroupVersion: gvk.GroupVersion().String(),
			APIResources: []metav1.APIResource{{Kind: gvk.Kind}},
		})
	}
	return lists, nil
}

func (f *fakeDiscovery) ServerResourcesForGroupVersion(string) (*metav1.APIResourceList, error) {
	return nil, nil
}

type fakeController struct {
	controller.Controller
	watches int
}

func (f *fakeController) Watch(source.Source) error {
	f.watches++
	return nil
}

func TestWatchNewResourcesWatchesEachResourceOnce(t *testing.T) {
	rdsGVK := schema.GroupVersionKind{Group: "rds.services.k8s.aws", Version: "v1alpha1", Kind: "DBCluster"}
	cacheGVK := schema.GroupVersionKind{Group: "elasticache.services.k8s.aws", Version: "v1alpha1", Kind: "ReplicationGroup"}
	discovery := &fakeDiscovery{gvks: []schema.GroupVersionKind{rdsGVK}}
	resources, err := resourcemanager.NewResourceManager(discovery)
	require.NoError(t, err)
	reconciler := &Reconciler{Manager: resources}
	controller := &fakeController{}
	watched := make(map[schema.GroupVersionKind]struct{})

	reconciler.watchNewResources(context.Background(), controller, nil, watched)
	require.Equal(t, 1, controller.watches)

	reconciler.watchNewResources(context.Background(), controller, nil, watched)
	require.Equal(t, 1, controller.watches)

	discovery.register(cacheGVK)
	reconciler.watchNewResources(context.Background(), controller, nil, watched)
	require.Equal(t, 2, controller.watches)
	require.Contains(t, watched, cacheGVK)
}
