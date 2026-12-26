package scheduler

import (
	"context"
	"fmt"
	"log"

	v1 "k8s.io/api/core/v1"
	"k8s.io/client-go/util/workqueue"

	"nimble-scheduler/binder"
	"nimble-scheduler/cache"
)

const SchedulerName = "nimble-scheduler"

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

// Enqueue 只接收交给本调度器且尚未绑定的 Pod。
func (s *Scheduler) Enqueue(pod *v1.Pod) {
	if pod.Spec.SchedulerName != SchedulerName || pod.Spec.NodeName != "" {
		return
	}
	s.queue.Add(pod)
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

func matchSelector(pod *v1.Pod, node *v1.Node) bool {
	for k, v := range pod.Spec.NodeSelector {
		if node.Labels[k] != v {
			return false
		}
	}
	return true
}

func (s *Scheduler) Run(ctx context.Context) {
	go func() {
		<-ctx.Done()
		s.queue.ShutDown()
	}()
	defer s.queue.ShutDown()

	for s.processNextPod(ctx) {
	}
}

func (s *Scheduler) processNextPod(ctx context.Context) bool {
	item, shutdown := s.queue.Get()
	if shutdown {
		return false
	}
	defer s.queue.Done(item)

	pod, ok := item.(*v1.Pod)
	if !ok {
		s.queue.Forget(item)
		return true
	}
	if err := s.scheduleOne(ctx, pod); err != nil {
		log.Printf("schedule %s/%s: %v", pod.Namespace, pod.Name, err)
		s.queue.AddRateLimited(item)
		return true
	}
	s.queue.Forget(item)
	return true
}

func (s *Scheduler) scheduleOne(ctx context.Context, pod *v1.Pod) error {
	if pod.Spec.SchedulerName != SchedulerName {
		return nil
	}
	nodes := s.cache.ListNodes()
	feasible := s.filter(pod, nodes)
	if len(feasible) == 0 {
		return fmt.Errorf("no feasible node")
	}
	chosen := s.score(pod, feasible)
	return s.binder.Bind(ctx, pod, chosen.Name)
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
		if !matchSelector(pod, node) {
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
