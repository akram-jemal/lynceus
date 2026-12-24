package diagnose

import (
	"context"
	"sync"
)

const parallelSites = 6

// Scan diagnoses several sites at once and returns results in input order.
// Callbacks may be nil and are called from several goroutines.
func (e *Engine) Scan(ctx context.Context, targets []Target, onStep func(int, Step), onResult func(int, Result)) []Result {
	results := make([]Result, len(targets))
	slots := make(chan struct{}, parallelSites)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = e.Diagnose(ctx, t, func(s Step) {
				if onStep != nil {
					onStep(i, s)
				}
			})
			if onResult != nil && ctx.Err() == nil {
				onResult(i, results[i])
			}
		})
	}
	wg.Wait()
	return results
}
