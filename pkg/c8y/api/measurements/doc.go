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
//		Fragments: []model.Fragment{
//			model.MeasurementValue("c8y_Temperature", "T", 21.5, "C"),
//		},
//	})
//	fmt.Println(created.Err)
//
// model.MeasurementValue builds a fragment with one series. For several series
// use model.Series("c8y_Power").Value("L1", 1.2, "kW").Value("L2", 1.4, "kW").
package measurements
