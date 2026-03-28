package client

import (
	"context"
	"reflect"
	"testing"

	mf "github.com/manifestival/manifestival"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const owner = "manifestival"

var deploymentGVK = schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}

func TestCreateOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  []mf.ApplyOption
		expected []client.CreateOption
	}{{
		name:     "Manager w/DryRun",
		options:  []mf.ApplyOption{mf.DryRunAll, mf.FieldManager(owner)},
		expected: []client.CreateOption{client.DryRunAll, client.FieldOwner(owner)},
	}, {
		name:     "Manager",
		options:  []mf.ApplyOption{mf.FieldManager(owner)},
		expected: []client.CreateOption{client.FieldOwner(owner)},
	}}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := createWith(test.options)
			if !reflect.DeepEqual(actual, test.expected) {
				t.Errorf("wanted %v, got %v", test.expected, actual)
			}
		})
	}
}

func TestControllerRuntimeClientCreateUpdateAndGet(t *testing.T) {
	adapter := newTestAdapterClient(t)

	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"metadata": map[string]interface{}{
			"name":      "demo",
			"namespace": "default",
		},
		"spec": map[string]interface{}{
			"replicas": int64(1),
		},
	}}
	obj.SetGroupVersionKind(deploymentGVK)

	if err := adapter.Create(t.Context(), obj); err != nil {
		t.Fatalf("create failed: %v", err)
	}

	retrieved, err := adapter.Get(t.Context(), obj)
	if err != nil {
		t.Fatalf("get after create failed: %v", err)
	}
	if retrieved.GroupVersionKind() != deploymentGVK {
		t.Fatalf("unexpected gvk: wanted %v, got %v", deploymentGVK, retrieved.GroupVersionKind())
	}
	if replicas, found, _ := unstructured.NestedInt64(retrieved.Object, "spec", "replicas"); !found || replicas != 1 {
		t.Fatalf("unexpected replicas after create: found=%v value=%d", found, replicas)
	}

	if err := unstructured.SetNestedField(obj.Object, int64(2), "spec", "replicas"); err != nil {
		t.Fatalf("set nested field failed: %v", err)
	}
	if err := adapter.Update(t.Context(), obj); err != nil {
		t.Fatalf("update failed: %v", err)
	}

	updated, err := adapter.Get(t.Context(), obj)
	if err != nil {
		t.Fatalf("get after update failed: %v", err)
	}
	if replicas, found, _ := unstructured.NestedInt64(updated.Object, "spec", "replicas"); !found || replicas != 2 {
		t.Fatalf("unexpected replicas after update: found=%v value=%d", found, replicas)
	}
}

func TestControllerRuntimeClientDeleteIgnoreNotFound(t *testing.T) {
	base := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).Build()
	intercepted := interceptor.NewClient(base, interceptor.Funcs{
		Delete: func(ctx context.Context, _ client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			return apierrors.NewNotFound(schema.GroupResource{Group: deploymentGVK.Group, Resource: "deployments"}, obj.GetName())
		},
	})
	adapter, ok := NewClient(intercepted).(*controllerRuntimeClient)
	if !ok {
		t.Fatalf("unexpected client type returned from NewClient")
	}

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(deploymentGVK)
	obj.SetNamespace("default")
	obj.SetName("missing")

	err := adapter.Delete(t.Context(), obj, mf.IgnoreNotFound(false))
	if !apierrors.IsNotFound(err) {
		t.Fatalf("expected not found error, got: %v", err)
	}

	err = adapter.Delete(t.Context(), obj, mf.IgnoreNotFound(true))
	if err != nil {
		t.Fatalf("expected nil error with IgnoreNotFound, got: %v", err)
	}
}

func TestUpdateOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  []mf.ApplyOption
		expected []client.UpdateOption
	}{{
		name:     "Manager w/DryRun",
		options:  []mf.ApplyOption{mf.DryRunAll, mf.FieldManager(owner)},
		expected: []client.UpdateOption{client.DryRunAll, client.FieldOwner(owner)},
	}, {
		name:     "Manager",
		options:  []mf.ApplyOption{mf.FieldManager(owner)},
		expected: []client.UpdateOption{client.FieldOwner(owner)},
	}}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := updateWith(test.options)
			if !reflect.DeepEqual(actual, test.expected) {
				t.Errorf("wanted %v, got %v", test.expected, actual)
			}
		})
	}
}

func TestDeleteOptions(t *testing.T) {
	uid := types.UID("test")
	tests := []struct {
		name     string
		options  []mf.DeleteOption
		expected []client.DeleteOption
	}{{
		name:     "GracePeriodSeconds",
		options:  []mf.DeleteOption{mf.DryRunAll, mf.GracePeriodSeconds(5), mf.IgnoreNotFound(false)},
		expected: []client.DeleteOption{client.DryRunAll, client.GracePeriodSeconds(5)},
	}, {
		name:     "Preconditions",
		options:  []mf.DeleteOption{mf.Preconditions(metav1.Preconditions{UID: &uid})},
		expected: []client.DeleteOption{client.Preconditions(metav1.Preconditions{UID: &uid})},
	}, {
		name:     "PropagationPolicy",
		options:  []mf.DeleteOption{mf.PropagationPolicy(metav1.DeletePropagationOrphan)},
		expected: []client.DeleteOption{client.PropagationPolicy(metav1.DeletePropagationOrphan)},
	}}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := deleteWith(test.options)
			if !reflect.DeepEqual(actual, test.expected) {
				t.Errorf("wanted %v, got %v", test.expected, actual)
			}
		})
	}
}

func newTestAdapterClient(t *testing.T) *controllerRuntimeClient {
	scheme := runtime.NewScheme()
	adapter, ok := NewClient(fake.NewClientBuilder().WithScheme(scheme).Build()).(*controllerRuntimeClient)
	if !ok {
		t.Fatalf("unexpected client type returned from NewClient")
	}

	return adapter
}
