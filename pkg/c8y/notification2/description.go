package notification2

import "strings"

// DescriptionSource returns the API and the source id of the Description of a
// message, the second header line. The platform writes it as
// "/<tenant>/<api>/<sourceId>", for example "/t12345/alarms/391020227" (checked
// live: the API is the lower case name of the subscription filter, such as
// alarms, events, measurements or managedobjects, and the id is the id of the
// managed object the item belongs to). ok is false for any other text.
//
// The source is the one of the item, not the one of the subscription: with
// alarmsWithChildren the id of a device below the group is returned.
func DescriptionSource(description string) (api, sourceID string, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(description), "/")
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[1], parts[2], true
}
