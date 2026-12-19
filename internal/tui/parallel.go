package tui

import (
	"runtime"
	"sync"
	"sync/atomic"
)

const maxRenderWorkers = 8

func renderWorkers() int { return min(runtime.GOMAXPROCS(0), maxRenderWorkers) }

// inParallel calls work for every index below n and waits for all calls. A
// panic is rethrown on the caller, where the program restores the terminal.
func inParallel(n int, work func(int)) {
	workers := min(n, renderWorkers())
	if workers <= 1 {
		for i := range n {
			work(i)
		}
		return
	}
	var next atomic.Int64
	var failure atomic.Pointer[any]
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			defer func() {
				if reason := recover(); reason != nil {
					failure.CompareAndSwap(nil, &reason)
				}
			}()
			for i := int(next.Add(1)) - 1; i < n && failure.Load() == nil; i = int(next.Add(1)) - 1 {
				work(i)
			}
		})
	}
	group.Wait()
	if reason := failure.Load(); reason != nil {
		panic(*reason)
	}
}
