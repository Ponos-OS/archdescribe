package walk

import (
	"context"
	"runtime"
	"sync"
)

const windowPerWorker = 2

type result[R any] struct {
	index int
	value R
	err   error
}

// Each runs fn on every item with at most one goroutine per CPU and hands the
// results to sink one at a time, in the order of the items. A result waits
// only until every earlier one has been handed over, and no more than twice
// as many items as workers are started ahead of the last one handed over, so
// memory depends on the number of workers and the size of one result, not on
// how many items there are. The first error from fn or sink stops the rest.
func Each[T, R any](
	ctx context.Context,
	items []T,
	fn func(T) (R, error),
	sink func(R) error,
) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	workers := min(runtime.GOMAXPROCS(0), len(items))
	slots := make(chan struct{}, windowPerWorker*workers)
	jobs := make(chan int)
	results := make(chan result[R])

	var feeder, pool sync.WaitGroup

	feeder.Go(func() { feed(ctx, len(items), slots, jobs) })

	for range workers {
		pool.Go(func() {
			for index := range jobs {
				value, err := fn(items[index])

				select {
				case results <- result[R]{index: index, value: value, err: err}:
				case <-ctx.Done():
					return
				}
			}
		})
	}

	go func() {
		pool.Wait()
		close(results)
	}()

	collect(ctx, cancel, results, slots, sink)
	feeder.Wait()

	return context.Cause(ctx)
}

// collect hands the results to sink in order. It keeps reading after a
// failure so the workers can finish.
func collect[R any](
	ctx context.Context,
	cancel context.CancelCauseFunc,
	results <-chan result[R],
	slots <-chan struct{},
	sink func(R) error,
) {
	pending := map[int]R{}
	next := 0

	for r := range results {
		if r.err != nil {
			cancel(r.err)
		}

		if ctx.Err() != nil {
			continue
		}

		pending[r.index] = r.value

		for value, ok := pending[next]; ok; value, ok = pending[next] {
			delete(pending, next)

			next++

			<-slots

			if err := sink(value); err != nil {
				cancel(err)

				break
			}
		}
	}
}

// feed starts the items in order, waiting for a free slot before each.
func feed(
	ctx context.Context,
	count int,
	slots chan<- struct{},
	jobs chan<- int,
) {
	defer close(jobs)

	for index := range count {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}

		select {
		case jobs <- index:
		case <-ctx.Done():
			return
		}
	}
}
