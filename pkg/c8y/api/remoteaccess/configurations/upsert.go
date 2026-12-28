package configurations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// secretFields are returned encrypted, so they cannot be compared or sent back.
var secretFields = []string{"password", "privateKey"}

// UpsertOptions are the options of [Service.Upsert].
type UpsertOptions struct {
	// Body holds the wanted values, with the keys of [Service.Create]. It needs
	// the protocol.
	Body any

	// CreateFragments are only sent when the configuration is created, e.g. a
	// default hostname or port which an update must not reset.
	CreateFragments []model.Fragment

	// KeepExisting returns a configuration which exists as it is, and only
	// creates a missing one.
	KeepExisting bool
}

// Upsert updates the configuration of a device with the name and the protocol of
// the body, and creates it when there is none. Calling it again with the same
// options changes nothing. device is the id of the device, or a resolver form
// (name:, ext:, query:); name is the name or a "name:<name>" reference.
//
// The result has Status [op.StatusCreated], [op.StatusUpdated] or
// [op.StatusSkipped] (the configuration has the values already, or KeepExisting
// is set), and Meta["found"] is a bool (false when it was created).
//
// The name must match exactly, a "*" is an error, and more than one match is an
// error ([core.ErrAmbiguous]). An update sends the current configuration with
// the given values. The platform returns password and privateKey encrypted, so
// they are sent each time they are given. It does not accept an update without
// the secret of the credentials type, so a change of such a configuration
// without it is an error, and nothing is sent.
//
// The lookups are sent also in a dry run, the create and the update are not. A
// create which fails with a conflict looks the configuration up once more.
func (s *Service) Upsert(ctx context.Context, device, name string, opt UpsertOptions) op.Result[jsonmodels.RemoteAccessConfiguration] {
	fail := func(err error) op.Result[jsonmodels.RemoteAccessConfiguration] {
		return op.Failed[jsonmodels.RemoteAccessConfiguration](fmt.Errorf("upsert remote access configuration %q: %w", name, err), false)
	}
	if strings.TrimSpace(device) == "" {
		return fail(errors.New("a device is required"))
	}
	if deviceName, ok := strings.CutPrefix(device, "name:"); ok {
		if err := upsert.CheckName("device name", deviceName); err != nil {
			return fail(err)
		}
	}
	if strings.HasPrefix(name, "id:") {
		return fail(errors.New("an id cannot be used, as a new configuration would not have it"))
	}
	configName := strings.TrimPrefix(name, "name:")
	if err := upsert.CheckName("configuration name", configName); err != nil {
		return fail(err)
	}
	values, err := upsert.Values(opt.Body)
	if err != nil {
		return fail(err)
	}
	values = flatCredentials(values)
	if err := upsert.CheckGiven(values, "name", configName); err != nil {
		return fail(err)
	}
	protocol, _ := values["protocol"].(string)
	if err := upsert.CheckName("protocol", protocol); err != nil {
		return fail(err)
	}
	wanted := upsert.Without(values, "name", "protocol")

	return upsert.Defer(ctx, func(ctx context.Context) op.Result[jsonmodels.RemoteAccessConfiguration] {
		id, err := s.resolveDevice(ctx, device)
		if err != nil {
			return fail(err)
		}
		return upsert.Keyed[jsonmodels.RemoteAccessConfiguration]{
			Resource:     "remote access configuration",
			Key:          configName,
			KeepExisting: opt.KeepExisting,
			Wanted:       wanted,
			Always:       hasSecret(wanted),
			Scalars:      []string{"port"},
			Normalize:    flatCredentials,
			UpdateBody: func(current map[string]any) (any, error) {
				body := upsert.Without(current, secretFields...)
				maps.Copy(body, wanted)
				if needsSecret(body) && !hasSecret(body) {
					return nil, errors.New("the configuration has a password or private key, and the platform does not accept a change without it: set it again")
				}
				return body, nil
			},
			Find: func(ctx context.Context) (op.Result[jsonmodels.RemoteAccessConfiguration], bool) {
				list := s.List(ctx, id, ListOptions{})
				if list.Err != nil {
					return list, false
				}
				res, found := upsert.Only("remote access configuration", configName, list.Items(), func(c jsonmodels.RemoteAccessConfiguration) bool {
					return c.Name() == configName && strings.EqualFold(c.Protocol(), protocol)
				})
				if !found {
					return res, false
				}
				current := s.Get(ctx, id, res.Data.ID(), GetOptions{})
				return current, current.Err == nil
			},
			Create: func(ctx context.Context) op.Result[jsonmodels.RemoteAccessConfiguration] {
				body, err := upsert.CreateValues(values, opt.CreateFragments, map[string]any{"name": configName, "protocol": protocol})
				if err != nil {
					return op.Failed[jsonmodels.RemoteAccessConfiguration](err, false)
				}
				return s.Create(ctx, id, CreateOptions{Body: body})
			},
			Update: func(ctx context.Context, current jsonmodels.RemoteAccessConfiguration, body any) op.Result[jsonmodels.RemoteAccessConfiguration] {
				return s.Update(ctx, id, current.ID(), UpdateOptions{Body: body})
			},
		}.Exec(ctx)
	})
}

// needsSecret reports whether the credentials of a configuration have a secret.
func needsSecret(values map[string]any) bool {
	typ, _ := values["credentialsType"].(string)
	switch types.RemoteAccessCredentialsType(strings.ToUpper(typ)) {
	case types.RemoteAccessCredentialsTypeUserPassword, types.RemoteAccessCredentialsTypePassword, types.RemoteAccessCredentialsTypeKeyPair:
		return true
	}
	return false
}

// flatCredentials returns the configuration with its credentials as a request
// has them: the platform returns {"credentials":{"type":"NONE"}} for
// {"credentialsType":"NONE"}.
func flatCredentials(values map[string]any) map[string]any {
	credentials, ok := values["credentials"].(map[string]any)
	if !ok {
		return values
	}
	flat := maps.Clone(values)
	delete(flat, "credentials")
	for key, value := range credentials {
		if key == "type" {
			key = "credentialsType"
		}
		if _, given := flat[key]; !given && value != nil {
			flat[key] = value
		}
	}
	return flat
}

// hasSecret reports whether the values hold a secret.
func hasSecret(values map[string]any) bool {
	for _, key := range secretFields {
		if value := values[key]; value != nil && value != "" {
			return true
		}
	}
	return false
}
