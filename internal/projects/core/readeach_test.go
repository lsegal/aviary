package core

import (
	"errors"
	"runtime"
	"sync"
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

func TestReadEachReturnsTheLowestFailure(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	failed := make(chan struct{})
	err := ReadEach(1000, func(i int) error {
		switch i {
		case 0:
			<-failed
			return first
		case 1:
			defer close(failed)
			return second
		}
		return nil
	})
	assert.Equal(t, first, err, "the lowest index that failed is reported")
}

func TestReadEachStopsAfterAFailure(t *testing.T) {
	// One read at a time, so the failure is recorded before the next read
	// could be taken. With several workers, reads already released when the
	// failing read returns can legitimately start before it is recorded.
	failure := errors.New("failure")
	var reads []int
	err := readEach(1000, 1, func(i int) error {
		reads = append(reads, i)
		if i == 2 {
			return failure
		}
		return nil
	})
	assert.Equal(t, failure, err)
	assert.Equal(t, []int{0, 1, 2}, reads, "no read starts after a failure")
}
