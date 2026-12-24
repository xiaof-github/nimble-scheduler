package scheduler

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"k8s.io/client-go/util/workqueue"

	"nimble-scheduler/binder"
	"nimble-scheduler/cache"
)

type Scheduler struct {
	queue  workqueue.RateLimitingInterface
	cache  *cache.Cache
	binder binder.Binder
}

func New(c *cache.Cache, b binder.Binder) *Scheduler {
	return &Scheduler{
		queue:  workqueue.NewRateLimitingQueue(workqueue.DefaultControllerRateLimiter()),
		cache:  c,
		binder: b,
	}
}

// resources 以毫核和字节记录请求，避免 Quantity 拷贝带来的别名问题。
type resources struct {
	cpuMilli int64
	memBytes int64
}

func requestsFrom(list v1.ResourceList) resources {
	var r resources
	if q, ok := list[v1.ResourceCPU]; ok {
		r.cpuMilli = q.MilliValue()
	}
	if q, ok := list[v1.ResourceMemory]; ok {
		r.memBytes = q.Value()
	}
	return r
}

func (r *resources) add(other resources) {
	r.cpuMilli += other.cpuMilli
	r.memBytes += other.memBytes
}

func podRequests(pod *v1.Pod) resources {
	var r resources
	for _, container := range pod.Spec.Containers {
		r.add(requestsFrom(container.Resources.Requests))
	}
	// init container 串行执行，生效请求取「普通容器之和」与「最大单个 init」的较大者。
	for _, container := range pod.Spec.InitContainers {
		init := requestsFrom(container.Resources.Requests)
		if init.cpuMilli > r.cpuMilli {
			r.cpuMilli = init.cpuMilli
		}
		if init.memBytes > r.memBytes {
			r.memBytes = init.memBytes
		}
	}
	return r
}

func (s *Scheduler) Run(ctx context.Context) {
	for s.queue.Len() > 0 {
		item, _ := s.queue.Get()
		s.scheduleOne(ctx, item.(*v1.Pod))
		s.queue.Done(item)
	}
}

func (s *Scheduler) scheduleOne(ctx context.Context, pod *v1.Pod) {
	if pod.Spec.SchedulerName != "nimble-scheduler" {
		return
	}
	nodes := s.cache.ListNodes()
	feasible := s.filter(pod, nodes)
	if len(feasible) == 0 {
		s.queue.AddRateLimited(pod) // 无可用节点，稍后重试
		return
	}
	chosen := s.score(pod, feasible)
	s.binder.Bind(ctx, pod, chosen.Name)
}

func (s *Scheduler) score(_ *v1.Pod, nodes []*v1.Node) *v1.Node {
	return nodes[0]
}

func (s *Scheduler) filter(pod *v1.Pod, nodes []*v1.Node) []*v1.Node {
	req := podRequests(pod)

	usedByNode := make(map[string]resources)
	for _, p := range s.cache.ListPods() {
		if p.Spec.NodeName == "" || p.Status.Phase == v1.PodSucceeded || p.Status.Phase == v1.PodFailed {
			continue
		}
		used := usedByNode[p.Spec.NodeName]
		used.add(podRequests(p))
		usedByNode[p.Spec.NodeName] = used
	}

	feasible := make([]*v1.Node, 0, len(nodes))
	for _, node := range nodes {
		if node.Spec.Unschedulable {
			continue
		}
		freeCPU := node.Status.Allocatable.Cpu().MilliValue() - usedByNode[node.Name].cpuMilli
		freeMem := node.Status.Allocatable.Memory().Value() - usedByNode[node.Name].memBytes
		if freeCPU >= req.cpuMilli && freeMem >= req.memBytes {
			feasible = append(feasible, node)
		}
	}
	return feasible
}
