package testutil

import "sync"

// RunConcurrently returns once all calls have finished.
func RunConcurrently(count int, run func(i int)) {
	var wg sync.WaitGroup
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run(i)
		}()
	}
	wg.Wait()
}
