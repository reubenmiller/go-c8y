// Package auditrecords covers audit records: read and create the entries of
// the tenant audit log.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.AuditRecords.
//
// Example, with a client and ctx in scope:
//
//	result := client.AuditRecords.List(ctx, auditrecords.ListOptions{})
//	for record, err := range result.Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(record.Get("type").String(), record.Get("text").String())
//	}
package auditrecords
