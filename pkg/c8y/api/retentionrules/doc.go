// Package retentionrules covers retention rules: how long the platform keeps
// alarms, events, measurements and operations.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.RetentionRules.
//
// Example, with a client and ctx in scope:
//
//	for rule, err := range client.RetentionRules.ListAll(ctx, retentionrules.ListOptions{}).Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(rule.Get("dataType").String(), rule.Get("maximumAge").Int())
//	}
package retentionrules
