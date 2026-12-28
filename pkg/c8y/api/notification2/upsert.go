package notification2

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// ErrSubscriptionDiffers is matched (errors.Is) by the error of
// [Service.Upsert] for a subscription which exists with other values, when
// Replace is not set.
var ErrSubscriptionDiffers = errors.New("the subscription exists with other values")

// restoreTimeout limits the create of the old subscription after a failed replace.
const restoreTimeout = 30 * time.Second

// The values of a subscription which Upsert compares, by their path.
const (
	pathFragments     = "fragmentsToCopy"
	pathNonPersistent = "nonPersistent"
	pathAPIs          = "subscriptionFilter.apis"
	pathTypeFilter    = "subscriptionFilter.typeFilter"
)

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// CreateOptions describe the subscription. Its context, subscription and
	// source say which one it is.
	CreateOptions

	// KeepExisting returns a subscription which exists as it is, and only
	// creates a missing one.
	KeepExisting bool `json:"-"`

	// Replace deletes a subscription which has other values, and creates it
	// again. See [Service.Upsert] for what that does to its consumers.
	Replace bool `json:"-"`
}

// Upsert creates the subscription with the name, context and source of opt,
// unless there is one. The platform cannot update a subscription. One which
// exists with the given values is returned as it is. The subscriptionFilter
// (apis, typeFilter), fragmentsToCopy and nonPersistent are compared, each only
// when it is given. The order of a list does not matter. With other values the
// error is [ErrSubscriptionDiffers] and names them, and nothing is sent.
//
// With Replace such a subscription is deleted and created again, with its
// values and the given ones over them. The new one has another id. A consumer
// which is connected gets nothing more after the delete and is not told (see
// docs/OBSERVABILITY.md), and the messages which wait are lost. When the create
// fails, the old subscription is created again once, and the error says whether
// it is back or gone.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] (replaced) or
// [op.StatusSkipped], and Meta["found"] is a bool (false when the subscription
// did not exist).
//
// The lookups are sent also in a dry run, the delete and the create are not. A
// create which fails with a conflict looks the subscription up once more.
func (s *Service) Upsert(ctx context.Context, opt UpsertOptions) op.Result[jsonmodels.Notification2Subscription] {
	// the source is looked up when the operation runs
	return upsert.Defer(ctx, func(ctx context.Context) op.Result[jsonmodels.Notification2Subscription] {
		return s.upsert(ctx, opt)
	})
}

func (s *Service) upsert(ctx context.Context, opt UpsertOptions) op.Result[jsonmodels.Notification2Subscription] {
	fail := func(err error) op.Result[jsonmodels.Notification2Subscription] {
		return op.Failed[jsonmodels.Notification2Subscription](fmt.Errorf("upsert subscription %q: %w", opt.Subscription, err), false)
	}
	if opt.KeepExisting && opt.Replace {
		return fail(errors.New("KeepExisting and Replace exclude each other"))
	}
	values, err := s.wantedValues(ctx, opt.CreateOptions)
	if err != nil {
		return fail(err)
	}
	subscriptionContext, name, source, err := subscriptionKey(values)
	if err != nil {
		return fail(err)
	}
	opt.Subscription = name
	wanted, err := comparedValues(values)
	if err != nil {
		return fail(err)
	}
	key := subscriptionContext + "/" + name
	if source != "" {
		key += "/" + source
	}
	return upsert.Keyed[jsonmodels.Notification2Subscription]{
		Resource:     "subscription",
		Key:          key,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Normalize: func(current map[string]any) map[string]any {
			// the values as they are compared, a missing one is empty
			out := map[string]any{pathFragments: []any{}, pathNonPersistent: false, pathAPIs: []any{}, pathTypeFilter: ""}
			existing, err := comparedValues(current)
			if err == nil {
				maps.Copy(out, existing)
			}
			return out
		},
		UpdateBody: func(current map[string]any) (any, error) {
			if opt.Replace {
				return nil, nil
			}
			differs := []string{}
			for path, value := range wanted {
				if upsert.Changes(map[string]any{path: value}, current) {
					differs = append(differs, path)
				}
			}
			slices.Sort(differs)
			return nil, fmt.Errorf("%w (%s). It cannot be updated, only replaced, which disconnects its consumers and drops the waiting messages",
				ErrSubscriptionDiffers, strings.Join(differs, ", "))
		},
		Find: func(ctx context.Context) (op.Result[jsonmodels.Notification2Subscription], bool) {
			list := s.ListAll(ctx, ListOptions{Context: subscriptionContext, Subscription: name, Source: source,
				PaginationOptions: pagination.PaginationOptions{PageSize: 2000}})
			return upsert.Only("subscription", key, list.Items(), func(item jsonmodels.Notification2Subscription) bool {
				return item.Context() == subscriptionContext && item.Subscription() == name && item.SourceID() == source
			})
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.Notification2Subscription] {
			return s.Create(ctx, CreateOptions{Body: values})
		},
		Update: func(ctx context.Context, current jsonmodels.Notification2Subscription, _ any) op.Result[jsonmodels.Notification2Subscription] {
			return s.replace(ctx, current, values)
		},
	}.Exec(ctx)
}

// wantedValues returns the body which Create would send for opt, with the
// source as an id.
func (s *Service) wantedValues(ctx context.Context, opt CreateOptions) (map[string]any, error) {
	given, err := upsert.Values(opt.Body)
	if err != nil {
		return nil, err
	}
	for property, key := range map[string]string{"context": opt.Context, "subscription": opt.Subscription} {
		if key == "" {
			continue
		}
		if err := upsert.CheckGiven(given, property, key); err != nil {
			return nil, err
		}
	}
	body, err := s.createBody(ctx, opt)
	if err != nil {
		return nil, err
	}
	values, err := upsert.Values(body)
	if err != nil {
		return nil, err
	}
	// the source of the body must not be another one than opt.Source
	if _, ok := given["source"]; ok && opt.Source != "" {
		resolved, err := s.createBody(ctx, CreateOptions{Body: map[string]any{"source": given["source"]}})
		if err != nil {
			return nil, err
		}
		other, err := upsert.Values(resolved)
		if err != nil {
			return nil, err
		}
		if a, b := sourceID(other), sourceID(values); a != b {
			return nil, fmt.Errorf("the body has another source (%q) than %q", a, b)
		}
	}
	return values, nil
}

func sourceID(values map[string]any) string {
	source, _ := values["source"].(map[string]any)
	id, _ := upsert.ScalarText(source["id"])
	return id
}

// subscriptionKey returns what says which subscription the values describe.
func subscriptionKey(values map[string]any) (subscriptionContext, name, source string, err error) {
	subscriptionContext, _ = values["context"].(string)
	if err := upsert.CheckName("subscription context", subscriptionContext); err != nil {
		return "", "", "", err
	}
	name, _ = values["subscription"].(string)
	if err := upsert.CheckName("subscription name", name); err != nil {
		return "", "", "", err
	}
	// a source which is given but empty must not select a subscription without one
	if _, ok := values["source"]; ok {
		if source = sourceID(values); strings.TrimSpace(source) == "" {
			return "", "", "", errors.New("the source has no id")
		}
	}
	if subscriptionContext == "mo" && source == "" {
		return "", "", "", errors.New(`a subscription of the context "mo" needs a source`)
	}
	return subscriptionContext, name, source, nil
}

// comparedValues returns the values which are given, by their path. Lists are
// sorted and without duplicates. A value of another type is an error, so that
// nothing is deleted for a body which the platform would refuse.
func comparedValues(values map[string]any) (map[string]any, error) {
	out := map[string]any{}
	list := func(path string, value any) error {
		if value == nil {
			return nil
		}
		items, ok := value.([]any)
		texts := []string{}
		for _, item := range items {
			text, isText := item.(string)
			ok = ok && isText
			texts = append(texts, text)
		}
		if !ok {
			return fmt.Errorf("%s has to be a list of texts", path)
		}
		slices.Sort(texts)
		sorted := []any{}
		for _, text := range slices.Compact(texts) {
			sorted = append(sorted, text)
		}
		out[path] = sorted
		return nil
	}
	if err := list(pathFragments, values["fragmentsToCopy"]); err != nil {
		return nil, err
	}
	if value := values["nonPersistent"]; value != nil {
		if _, ok := value.(bool); !ok {
			return nil, errors.New("nonPersistent has to be true or false")
		}
		out[pathNonPersistent] = value
	}
	filter, ok := values["subscriptionFilter"].(map[string]any)
	if !ok && values["subscriptionFilter"] != nil {
		return nil, errors.New("subscriptionFilter has to be an object")
	}
	if err := list(pathAPIs, filter["apis"]); err != nil {
		return nil, err
	}
	if value := filter["typeFilter"]; value != nil {
		if _, ok := value.(string); !ok {
			return nil, errors.New("subscriptionFilter.typeFilter has to be a text")
		}
		out[pathTypeFilter] = value
	}
	return out, nil
}

// subscriptionBody returns the body which creates the subscription again, with
// the given values over its own. The keys of subscriptionFilter are merged.
func subscriptionBody(current, given map[string]any) map[string]any {
	body := upsert.Without(current)
	if id := sourceID(current); id != "" {
		body["source"] = map[string]any{"id": id}
	}
	filter, _ := body["subscriptionFilter"].(map[string]any)
	for key, value := range given {
		if value != nil {
			body[key] = value
		}
	}
	if wanted, ok := given["subscriptionFilter"].(map[string]any); ok {
		merged := maps.Clone(filter)
		if merged == nil {
			merged = map[string]any{}
		}
		for key, value := range wanted {
			if value != nil {
				merged[key] = value
			}
		}
		body["subscriptionFilter"] = merged
	}
	return body
}

// replace deletes the subscription and creates it with the new values. When the
// create fails the old one is created again.
func (s *Service) replace(ctx context.Context, current jsonmodels.Notification2Subscription, values map[string]any) op.Result[jsonmodels.Notification2Subscription] {
	failed := func(err error, status int) op.Result[jsonmodels.Notification2Subscription] {
		return op.FailedWithStatus[jsonmodels.Notification2Subscription](err, status, false)
	}
	existing, err := upsert.DecodeObject(current.Bytes())
	if err != nil {
		return failed(err, 0)
	}
	deleted := s.Delete(ctx, current.ID(), DeleteOptions{})
	if deleted.Err != nil {
		return failed(fmt.Errorf("delete the subscription %s to replace it (check that it still exists): %w", current.ID(), deleted.Err), deleted.HTTPStatus)
	}

	created := s.Create(ctx, CreateOptions{Body: subscriptionBody(existing, values)})
	if created.Err == nil {
		return created
	}

	// also when the context of the call has ended
	restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	restored := s.Create(restoreCtx, CreateOptions{Body: subscriptionBody(existing, nil)})
	if core.ErrHasStatus(restored.Err, http.StatusConflict) {
		return failed(fmt.Errorf("the subscription %s was deleted and the new one could not be created (%w). The old one was not created again, as another subscription with this name, context and source exists now: check it",
			current.ID(), created.Err), created.HTTPStatus)
	}
	if restored.Err != nil {
		return failed(fmt.Errorf("the subscription %s was deleted, the new one could not be created (%w) and the old one could not be created again (%w): check the subscriptions, it may be gone",
			current.ID(), created.Err, restored.Err), created.HTTPStatus)
	}
	return failed(fmt.Errorf("the new subscription could not be created, the old one was created again with the id %s: %w",
		restored.Data.ID(), created.Err), created.HTTPStatus)
}
