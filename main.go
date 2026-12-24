package main

import (
	"context"

	"nimble-scheduler/binder"
	"nimble-scheduler/cache"
	"nimble-scheduler/scheduler"
)

func main() {
	s := scheduler.New(cache.New(), binder.Noop{})
	s.Run(context.Background())
}
