package resourcemanager

import (
	"fmt"
	"sort"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
)

var (
	supportedAPIGroups = map[string]struct{}{
		"alloydb.cnrm.cloud.google.com": {},
		"iam.cnrm.cloud.google.com":     {},
		"redis.cnrm.cloud.google.com":   {},
		"sql.cnrm.cloud.google.com":     {},
		"storage.cnrm.cloud.google.com": {},
		"rds.services.k8s.aws":          {},
		"elasticache.services.k8s.aws":  {},
		"dynamodb.services.k8s.aws":     {},
	}
)

type PreferredResources interface {
	ServerPreferredResources() ([]*metav1.APIResourceList, error)
	ServerResourcesForGroupVersion(groupVersion string) (*metav1.APIResourceList, error)
}

func NewResourceManager(client PreferredResources) (*ResourceManager, error) {
	manager := &ResourceManager{client: client}
	if _, err := manager.Resources(); err != nil {
		return nil, err
	}
	return manager, nil
}

type ResourceManager struct {
	client PreferredResources
}

func (r *ResourceManager) Validate(apiVersion, kind string) error {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return err
	}

	if _, ok := supportedAPIGroups[gv.Group]; !ok {
		supportedSuffixes := []string{"cnrm.cloud.google.com", "services.k8s.aws"}
		sort.Strings(supportedSuffixes)
		return fmt.Errorf("unsupported GroupVersion %s, group must have suffix in %v", gv, supportedSuffixes)
	}

	gvk := gv.WithKind(kind)
	unsupported := fmt.Errorf("unsupported resource: %s (the CRD may not be installed on the cluster)", gvk)

	list, err := r.client.ServerResourcesForGroupVersion(gv.String())
	if apierrors.IsNotFound(err) {
		return unsupported
	}
	if err != nil {
		return fmt.Errorf("discovering resources of %s: %w", gv, err)
	}
	if list == nil {
		return unsupported
	}
	for _, resource := range list.APIResources {
		if resource.Kind == kind {
			return nil
		}
	}
	return unsupported
}

func supportedResources(client PreferredResources) (map[schema.GroupVersionKind]struct{}, error) {
	preferredResources, err := client.ServerPreferredResources()
	if err != nil && (!discovery.IsGroupDiscoveryFailedError(err) || len(preferredResources) == 0) {
		return nil, err
	}
	output := make(map[schema.GroupVersionKind]struct{})
	for _, resourceList := range preferredResources {
		gv, err := schema.ParseGroupVersion(resourceList.GroupVersion)
		if err != nil {
			return nil, err
		}
		if _, ok := supportedAPIGroups[gv.Group]; !ok {
			continue
		}
		for _, r := range resourceList.APIResources {
			output[schema.GroupVersionKind{
				Group:   gv.Group,
				Version: gv.Version,
				Kind:    r.Kind,
			}] = struct{}{}
		}
	}
	return output, nil
}

func (r *ResourceManager) Resources() ([]schema.GroupVersionKind, error) {
	resources, err := supportedResources(r.client)
	if err != nil {
		return nil, err
	}
	output := make([]schema.GroupVersionKind, 0, len(resources))
	for gvk := range resources {
		output = append(output, gvk)
	}
	return output, nil
}
