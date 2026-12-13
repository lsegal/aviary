package core

import "sync"

// readConcurrency is how many issues ReadEach reads at once. Each read can be
// several gh processes, one after another, so it is kept modest.
const readConcurrency = 8

// ReadEach calls read for each index below n, several at a time, and returns
// the error of the lowest index that failed. No further read starts after one
// fails. Listing a project's issues reads each of them from GitHub, which one
// at a time took over a second per issue (issue #2569).
func ReadEach(n int, read func(i int) error) error {
	return readEach(n, readConcurrency, read)
}

// readEach is ReadEach with at most limit reads at once.
func readEach(n, limit int, read func(i int) error) error {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		next   int
		failed = n
		first  error
	)
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		if first != nil || next >= n {
			return 0, false
		}
		next++
		return next - 1, true
	}
	for range min(n, limit) {
		wg.Go(func() {
			for i, ok := take(); ok; i, ok = take() {
				if err := read(i); err != nil {
					mu.Lock()
					if i < failed {
						failed, first = i, err
					}
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return first
}
