package notification2

import "strings"

// DescriptionSource returns the API and the source id of the Description of a
// message, the second header line. The platform writes it as
// "/<tenant>/<api>/<sourceId>", for example /t12345/alarms/391020227 (checked
// live: the API is alarms, events, measurements or managedobjects, and the id
// is the id of the managed object the item belongs to). ok is false for any
// other text.
//
// The live check recorded the description for a subscription on a device. For
// alarmsWithChildren and eventsWithChildren on a group it was not checked
// whether the id is the group or the item's source; the payload's source.id of
// a CREATE or UPDATE is the item's source.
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
