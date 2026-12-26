package scheduler

import (
	"testing"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"nimble-scheduler/binder"
	"nimble-scheduler/cache"
)

func testNode(name, cpu, mem string) *v1.Node {
	return &v1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: v1.NodeStatus{
			Allocatable: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse(cpu),
				v1.ResourceMemory: resource.MustParse(mem),
			},
		},
	}
}

func testPod(name, node, cpu, mem string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: v1.PodSpec{
			NodeName: node,
			Containers: []v1.Container{{
				Name: "app",
				Resources: v1.ResourceRequirements{
					Requests: v1.ResourceList{
						v1.ResourceCPU:    resource.MustParse(cpu),
						v1.ResourceMemory: resource.MustParse(mem),
					},
				},
			}},
		},
	}
}

func nodeNames(nodes []*v1.Node) []string {
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return names
}

func TestFilterKeepsNodeWhenFreeResourcesCoverRequests(t *testing.T) {
	c := cache.New()
	c.AddNode(testNode("n1", "2", "4Gi"))
	s := New(c, binder.Noop{})

	got := s.filter(testPod("p", "", "500m", "1Gi"), c.ListNodes())
	if len(got) != 1 || got[0].Name != "n1" {
		t.Fatalf("filter() = %v, want [n1]", nodeNames(got))
	}
}

func TestFilterRejectsNodeWhenAllocatableMinusUsedIsLessThanRequests(t *testing.T) {
	c := cache.New()
	c.AddNode(testNode("n1", "1", "2Gi"))
	used := testPod("used", "n1", "700m", "1Gi")
	used.Status.Phase = v1.PodRunning
	c.AddPod(used)
	s := New(c, binder.Noop{})

	got := s.filter(testPod("p", "", "500m", "1Gi"), c.ListNodes())
	if len(got) != 0 {
		t.Fatalf("filter() = %v, want no feasible node", nodeNames(got))
	}
}

func TestFilterIgnoresTerminalPodsAndUnschedulableNodes(t *testing.T) {
	c := cache.New()
	unschedulable := testNode("n1", "1", "1Gi")
	unschedulable.Spec.Unschedulable = true
	c.AddNode(unschedulable)
	c.AddNode(testNode("n2", "1", "1Gi"))

	done := testPod("done", "n2", "1", "1Gi")
	done.Status.Phase = v1.PodSucceeded
	c.AddPod(done)
	s := New(c, binder.Noop{})

	got := s.filter(testPod("p", "", "1", "1Gi"), c.ListNodes())
	if len(got) != 1 || got[0].Name != "n2" {
		t.Fatalf("filter() = %v, want [n2]", nodeNames(got))
	}
}

func TestFilterUsesLargerInitContainerRequest(t *testing.T) {
	c := cache.New()
	c.AddNode(testNode("n1", "1", "2Gi"))
	s := New(c, binder.Noop{})

	pod := testPod("p", "", "100m", "100Mi")
	pod.Spec.InitContainers = []v1.Container{{
		Name: "init",
		Resources: v1.ResourceRequirements{
			Requests: v1.ResourceList{v1.ResourceCPU: resource.MustParse("2")},
		},
	}}

	if got := s.filter(pod, c.ListNodes()); len(got) != 0 {
		t.Fatalf("filter() = %v, want no feasible node (init asks 2 CPU)", nodeNames(got))
	}
}

func TestFilterHonorsNodeSelector(t *testing.T) {
	c := cache.New()
	n1 := testNode("n1", "2", "4Gi")
	n1.Labels = map[string]string{"kubernetes.io/hostname": "cpu17.ceai.cn"}
	n2 := testNode("n2", "2", "4Gi")
	n2.Labels = map[string]string{"kubernetes.io/hostname": "cpu16.ceai.cn"}
	c.AddNode(n1)
	c.AddNode(n2)
	s := New(c, binder.Noop{})

	pod := testPod("p", "", "100m", "64Mi")
	pod.Spec.NodeSelector = map[string]string{"kubernetes.io/hostname": "cpu16.ceai.cn"}

	got := s.filter(pod, c.ListNodes())
	if len(got) != 1 || got[0].Name != "n2" {
		t.Fatalf("filter() = %v, want [n2]", nodeNames(got))
	}
}

func TestEnqueueIgnoresOtherSchedulersAndBoundPods(t *testing.T) {
	s := New(cache.New(), binder.Noop{})

	other := testPod("other", "", "100m", "64Mi")
	s.Enqueue(other)
	bound := testPod("bound", "n1", "100m", "64Mi")
	bound.Spec.SchedulerName = SchedulerName
	s.Enqueue(bound)
	if s.queue.Len() != 0 {
		t.Fatalf("queue.Len() = %d, want 0", s.queue.Len())
	}

	mine := testPod("mine", "", "100m", "64Mi")
	mine.Spec.SchedulerName = SchedulerName
	s.Enqueue(mine)
	if s.queue.Len() != 1 {
		t.Fatalf("queue.Len() = %d, want 1", s.queue.Len())
	}
}
