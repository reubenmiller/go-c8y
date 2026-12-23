package api_test

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"

func eventsListFor(source string) events.ListOptions { return events.ListOptions{Source: source} }
