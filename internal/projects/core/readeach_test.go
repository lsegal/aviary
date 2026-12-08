package core

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadEachReadsEveryIndexWithinItsLimit(t *testing.T) {
	const n = readConcurrency * 5
	var running, most atomic.Int32
	read := make([]int, n)
	require.NoError(t, ReadEach(n, func(i int) error {
		now := running.Add(1)
		defer running.Add(-1)
		for seen := most.Load(); now > seen && !most.CompareAndSwap(seen, now); seen = most.Load() {
		}
		read[i]++
		return nil
	}))
	for i, times := range read {
		assert.Equal(t, 1, times, "index %d", i)
	}
	assert.LessOrEqual(t, most.Load(), int32(readConcurrency))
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
