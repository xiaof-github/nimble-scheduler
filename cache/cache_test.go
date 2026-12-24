package cache

import (
	"testing"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestListNodesAndPodsReturnStoredObjects(t *testing.T) {
	c := New()
	c.AddNode(&v1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n1"}})
	c.AddPod(&v1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p1", Namespace: "default"}})

	if got := c.ListNodes(); len(got) != 1 || got[0].Name != "n1" {
		t.Fatalf("ListNodes() = %v, want [n1]", got)
	}
	if got := c.ListPods(); len(got) != 1 || got[0].Name != "p1" {
		t.Fatalf("ListPods() = %v, want [p1]", got)
	}
}
