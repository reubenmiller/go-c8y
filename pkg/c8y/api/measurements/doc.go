// Package measurements covers measurements: create, query, export and delete
// time series values, list the series of a device, and follow measurements in
// realtime with SubscribeStream.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Measurements.
//
// Example, with a client and ctx in scope:
//
//	created := client.Measurements.Create(ctx, measurements.CreateOptions{
//		Source: managedobjects.ByName("my-device"),
//		Type:   "c8y_TemperatureMeasurement",
//		Values: []model.MeasurementFragment{
//			model.MeasurementValue("c8y_Temperature", "T", 21.5, "C"),
//		},
//	})
//	fmt.Println(created.Err)
//
// Values takes a slice of fragments as it is. Use Fragments for other
// fragments, such as c8y_Position. When a value and a fragment have the same
// key, the value wins.
//
// model.MeasurementValue builds a fragment with one series. For several series
// use model.Series("c8y_Power").Value("L1", 1.2, "kW").Value("L2", 1.4, "kW").
//
// # Send a large input in chunks
//
// CreateMany sends one request, and the platform limits the size of a request.
// Split a large input with slices.Chunk, send each chunk with CreateMany, and
// compute the position of a failed item in the whole input as the start of its
// chunk plus BatchError.Index (Index is -1 when the error is about the whole
// chunk):
//
//	func sendAll(ctx context.Context, client *api.Client, all []measurements.CreateOptions) error {
//		start := 0
//		for chunk := range slices.Chunk(all, 500) {
//			result := client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Items: chunk})
//			var be *core.BatchError
//			if errors.As(result.Err, &be) {
//				return fmt.Errorf("item %d of the input (written: %s): %w", start+be.Index, be.Applied, result.Err)
//			}
//			if result.Err != nil {
//				return result.Err
//			}
//			start += len(chunk)
//		}
//		return nil
//	}
//
// With core.BatchAppliedNone, nothing of the chunk was written: fix the item and
// send the chunk again, and the chunks before it are done. With
// core.BatchAppliedUnknown, read the measurements of the failed chunk back
// before you send it again, or you may create duplicates. A stream that does
// this for you is on the roadmap (docs/ROADMAP_AFTER_V2.md, CreateManyStream).
package measurements
