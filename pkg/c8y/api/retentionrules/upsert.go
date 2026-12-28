package retentionrules

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// anyValue is the value of a property of a rule which applies to everything.
const anyValue = "*"

// keyFields say what a rule applies to.
var keyFields = []string{"dataType", "fragmentType", "type", "source"}

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Body holds the wanted rule: dataType (required), fragmentType, type and
	// source say which rule it is, and maximumAge and editable are its values.
	Body any `url:"-"`

	// CreateFragments are only sent when the rule is created, e.g. a default
	// maximumAge which an update must not reset.
	CreateFragments []model.Fragment `url:"-"`

	// KeepExisting returns a rule which exists as it is, and only creates a
	// missing one.
	KeepExisting bool `url:"-"`
}

// Upsert updates the retention rule with the dataType, fragmentType, type and
// source of the body, and creates it when there is none. A fragmentType, type or
// source which is not given is "*". Calling it again with the same options
// changes nothing.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the rule has the values already, or KeepExisting is set),
// and Meta["found"] is a bool (false when the rule was created).
//
// The rules of the tenant are read to find it, and more than one rule with the
// same properties is an error ([core.ErrAmbiguous]). An update sends the
// current rule with the given values, so that what it applies to stays the same.
//
// The lookup is sent also in a dry run, the create and the update are not.
func (s *Service) Upsert(ctx context.Context, opt UpsertOptions) op.Result[jsonmodels.RetentionRule] {
	fail := func(err error) op.Result[jsonmodels.RetentionRule] {
		return op.Failed[jsonmodels.RetentionRule](fmt.Errorf("upsert retention rule: %w", err), false)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	key, err := ruleKey(values)
	if err != nil {
		return fail(err)
	}
	wanted := upsert.Without(values, keyFields...)
	name := strings.Join([]string{key["dataType"], key["fragmentType"], key["type"], key["source"]}, " ")
	return upsert.Keyed[jsonmodels.RetentionRule]{
		Resource:     "retention rule",
		Key:          name,
		KeepExisting: opt.KeepExisting,
		Wanted:       wanted,
		Scalars:      []string{"maximumAge", "editable"},
		UpdateBody: func(current map[string]any) (any, error) {
			body := upsert.Without(current)
			maps.Copy(body, wanted)
			return body, nil
		},
		Find: func(ctx context.Context) (op.Result[jsonmodels.RetentionRule], bool) {
			rules := s.ListAll(ctx, ListOptions{PaginationOptions: pagination.PaginationOptions{PageSize: 2000}})
			return upsert.Only("retention rule", name, rules.Items(), func(rule jsonmodels.RetentionRule) bool {
				for _, field := range keyFields {
					got := rule.Get(field).String()
					if got == "" {
						got = anyValue
					}
					// the data types are a fixed list, written in upper case
					if field == "dataType" {
						got = strings.ToUpper(got)
					}
					if got != key[field] {
						return false
					}
				}
				return true
			})
		},
		Create: func(ctx context.Context) op.Result[jsonmodels.RetentionRule] {
			of := map[string]any{}
			for field, value := range key {
				of[field] = value
			}
			body, err := upsert.CreateValues(values, opt.CreateFragments, of)
			if err != nil {
				return op.Failed[jsonmodels.RetentionRule](err, false)
			}
			return s.Create(ctx, CreateOptions{Body: body})
		},
		Update: func(ctx context.Context, current jsonmodels.RetentionRule, body any) op.Result[jsonmodels.RetentionRule] {
			return s.Update(ctx, current.ID(), UpdateOptions{Body: body})
		},
	}.Run(ctx)
}

// ruleKey returns the properties which say what the rule of the values applies
// to. A given property cannot be empty, e.g. from an unset variable, as the rule
// would apply to more than was meant.
func ruleKey(values map[string]any) (map[string]string, error) {
	if _, ok := values["dataType"]; !ok {
		return nil, errors.New("dataType is required")
	}
	key := map[string]string{}
	for _, field := range keyFields {
		value, ok := values[field]
		if !ok {
			key[field] = anyValue
			continue
		}
		text, ok := upsert.ScalarText(value)
		if !ok || strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("%s is empty or not a text (use %q for all)", field, anyValue)
		}
		key[field] = text
	}
	key["dataType"] = strings.ToUpper(key["dataType"])
	return key, nil
}
