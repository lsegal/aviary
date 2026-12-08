package core

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadEachReadsEveryIndexWithinItsLimit(t *testing.T) {
	const n = readConcurrency * 5
	var mu sync.Mutex
	running, most := 0, 0
	read := make([]int, n)
	require.NoError(t, ReadEach(n, func(i int) error {
		mu.Lock()
		running++
		most = max(most, running)
		read[i]++
		mu.Unlock()
		runtime.Gosched()
		mu.Lock()
		running--
		mu.Unlock()
		return nil
	}))
	for i, times := range read {
		assert.Equal(t, 1, times, "index %d", i)
	}
	assert.LessOrEqual(t, most, readConcurrency)
	require.NoError(t, ReadEach(0, func(int) error { return errors.New("nothing to read") }))
}

func TestReadEachReturnsTheFirstFailureAndStops(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	failed := make(chan struct{})
	var reads atomic.Int32
	err := ReadEach(1000, func(i int) error {
		reads.Add(1)
		switch i {
		case 0:
			<-failed
			return first
		case 1:
			defer close(failed)
			return second
		}
		<-failed
		return nil
	})
	assert.Equal(t, first, err, "the lowest index that failed is reported")
	assert.Less(t, reads.Load(), int32(1000), "no read starts after a failure")
}
