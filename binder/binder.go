package binder

import (
	"context"

	v1 "k8s.io/api/core/v1"
)

// Binder 把 Pod 绑定到指定节点。
type Binder interface {
	Bind(ctx context.Context, pod *v1.Pod, nodeName string) error
}

// Noop 是骨架用的占位实现。
type Noop struct{}

func (Noop) Bind(context.Context, *v1.Pod, string) error { return nil }
