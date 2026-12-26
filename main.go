package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	v1 "k8s.io/api/core/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"

	"nimble-scheduler/binder"
	scache "nimble-scheduler/cache"
	"nimble-scheduler/scheduler"
)

func buildConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	return clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
}

func main() {
	var kubeconfig string
	flag.StringVar(&kubeconfig, "kubeconfig", os.Getenv("KUBECONFIG"), "path to kubeconfig file")
	flag.Parse()

	cfg, err := buildConfig(kubeconfig)
	if err != nil {
		log.Fatalf("build kubeconfig: %v", err)
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Fatalf("create clientset: %v", err)
	}

	c := scache.New()
	s := scheduler.New(c, binder.NewKubernetes(client))

	factory := informers.NewSharedInformerFactory(client, 0)
	nodeInformer := factory.Core().V1().Nodes().Informer()
	podInformer := factory.Core().V1().Pods().Informer()

	nodeInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			if n, ok := obj.(*v1.Node); ok {
				c.AddNode(n)
			}
		},
		UpdateFunc: func(_, obj interface{}) {
			if n, ok := obj.(*v1.Node); ok {
				c.AddNode(n)
			}
		},
		DeleteFunc: func(obj interface{}) {
			if n, ok := obj.(*v1.Node); ok {
				c.DeleteNode(n.Name)
			}
		},
	})
	podInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			if p, ok := obj.(*v1.Pod); ok {
				c.AddPod(p)
				s.Enqueue(p)
			}
		},
		UpdateFunc: func(_, obj interface{}) {
			if p, ok := obj.(*v1.Pod); ok {
				c.AddPod(p)
				if p.Spec.NodeName == "" {
					s.Enqueue(p)
				}
			}
		},
		DeleteFunc: func(obj interface{}) {
			if p, ok := obj.(*v1.Pod); ok {
				c.DeletePod(p.Namespace, p.Name)
			}
		},
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), nodeInformer.HasSynced, podInformer.HasSynced) {
		log.Fatal("failed to sync informer caches")
	}
	log.Println("nimble-scheduler started")
	s.Run(ctx)
}
