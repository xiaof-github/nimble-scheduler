package cache

import (
	"sync"

	v1 "k8s.io/api/core/v1"
)

type Cache struct {
	mu    sync.RWMutex
	nodes map[string]*v1.Node
	pods  map[string]*v1.Pod
}

func New() *Cache {
	return &Cache{
		nodes: make(map[string]*v1.Node),
		pods:  make(map[string]*v1.Pod),
	}
}

func (c *Cache) ListNodes() []*v1.Node {
	c.mu.RLock()
	defer c.mu.RUnlock()

	nodes := make([]*v1.Node, 0, len(c.nodes))
	for _, node := range c.nodes {
		nodes = append(nodes, node)
	}
	return nodes
}

func (c *Cache) ListPods() []*v1.Pod {
	c.mu.RLock()
	defer c.mu.RUnlock()

	pods := make([]*v1.Pod, 0, len(c.pods))
	for _, pod := range c.pods {
		pods = append(pods, pod)
	}
	return pods
}

func (c *Cache) AddNode(node *v1.Node) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.nodes[node.Name] = node
}

func (c *Cache) DeleteNode(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.nodes, name)
}

func (c *Cache) AddPod(pod *v1.Pod) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.pods[pod.Namespace+"/"+pod.Name] = pod
}

func (c *Cache) DeletePod(namespace, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.pods, namespace+"/"+name)
}
