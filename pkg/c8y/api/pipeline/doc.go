// Package pipeline provides composable helpers for streams of items, which are
// iter.Seq2[T, error] values like the iterators returned by ListAll: filter,
// batch, merge, throttle, and run a function for every item with bounded
// concurrency and error reporting.
//
// Use it with the iterators of the services.
//
// ForEach and Collect return nil only when every item succeeded, a
// *AbortError when MaxErrors or ErrorThreshold stopped the run, and a
// *PipelineError when the run completed and some items failed. When the
// context ended first, the error is errors.Join(ctx.Err(), pipelineErr), so
// errors.Is(err, context.Canceled) and errors.As(err, &pe) both work. After the
// context ends, no new function call starts and no new item is read; items
// already running finish and are reported, and items read but not started go to
// Options.OnSkipped and Stats.Skipped. Set Options.ReportUnread to read the rest
// of a cheap source (a slice) and report those items as skipped too.
//
// Example, with a client and ctx in scope:
//
//	items := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{}).Items()
//	named := pipeline.Filter(items, func(mo jsonmodels.ManagedObject) bool {
//		return mo.Name() != ""
//	})
//	for batch, err := range pipeline.Batch(named, 10) {
//		if err != nil {
//			break
//		}
//		fmt.Println("batch of", len(batch))
//	}
package pipeline
