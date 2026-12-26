package binder

import (
	"context"
	"fmt"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Binder 把 Pod 绑定到指定节点。
type Binder interface {
	Bind(ctx context.Context, pod *v1.Pod, nodeName string) error
}

// Kubernetes 通过创建 pods/binding 子资源完成绑定。
type Kubernetes struct {
	client kubernetes.Interface
}

func NewKubernetes(client kubernetes.Interface) *Kubernetes {
	return &Kubernetes{client: client}
}

func (b *Kubernetes) Bind(ctx context.Context, pod *v1.Pod, nodeName string) error {
	binding := &v1.Binding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pod.Name,
			Namespace: pod.Namespace,
			UID:       pod.UID,
		},
		Target: v1.ObjectReference{
			Kind: "Node",
			Name: nodeName,
		},
	}
	if err := b.client.CoreV1().Pods(pod.Namespace).Bind(ctx, binding, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("bind pod %s/%s to %s: %w", pod.Namespace, pod.Name, nodeName, err)
	}
	return nil
}

// Noop 是骨架/测试用的占位实现。
type Noop struct{}

func (Noop) Bind(context.Context, *v1.Pod, string) error { return nil }
