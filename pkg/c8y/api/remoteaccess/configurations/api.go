package configurations

import (
	"context"
	"errors"
	"fmt"
	"strings"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/matcher"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiConfigurations = "/service/remoteaccess/devices/{managedObjectID}/configurations"
var apiConfiguration = "/service/remoteaccess/devices/{managedObjectID}/configurations/{id}"

var paramID = "id"
var paramManagedObjectID = "managedObjectID"

// Service provides api to managed Cloud Remote Access configurations
//
// Every device parameter (and the device of Detect) accepts the resolver forms of the Source
// fields of the other services, besides a plain id:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
	s := &Service{svc: *common}
	if moService != nil {
		s.deviceResolver = managedobjects.NewDeviceResolver(moService)
	}
	return s
}

// resolveDevice resolves the ManagedObjectID of an options struct. An id and
// an empty value pass through without a lookup.
func (s *Service) resolveDevice(ctx context.Context, ref string) (string, error) {
	if ref == "" || s.deviceResolver == nil {
		return ref, nil
	}
	return s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, nil)
}

// ListOptions are the options to list the configurations of a device. It has
// no fields yet.
type ListOptions struct{}

// List remote access configurations. device is the id of the device, or a
// resolver form (name:, ext:, query:).
func (s *Service) List(ctx context.Context, device string, opt ListOptions) op.Result[jsonmodels.RemoteAccessConfiguration] {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RemoteAccessConfiguration](err)
	}
	return httpcore.ExecuteCollection(ctx, s.listB(id), "", "", jsonmodels.NewRemoteAccessConfiguration)
}

func (s *Service) listB(managedObjectID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramManagedObjectID, managedObjectID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConfigurations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetOptions are the options to get a remote access configuration. It has no
// fields yet.
type GetOptions struct{}

// Get remote access configuration. device is the id of the device, or a
// resolver form (name:, ext:, query:); configurationID is the id of the
// configuration.
func (s *Service) Get(ctx context.Context, device, configurationID string, opt GetOptions) op.Result[jsonmodels.RemoteAccessConfiguration] {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RemoteAccessConfiguration](err)
	}
	return httpcore.Execute(ctx, s.getB(id, configurationID), jsonmodels.NewRemoteAccessConfiguration)
}

func (s *Service) getB(managedObjectID, configurationID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramManagedObjectID, managedObjectID).
		SetPathParam(paramID, configurationID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConfiguration)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ResolveID resolves a configuration reference to its id, scoped to a device.
// A plain id (or an empty reference) passes through unchanged with no lookup; a
// "name:<name>" reference must match the name of one of the device's
// configurations exactly (the first match wins), so that a delete never takes a
// configuration with a similar name. [Service.Detect] is less strict. The
// managedObjectID must already be a concrete id. meta, when not nil, receives
// the "id", "name" and "source" of a lookup by name.
func (s *Service) ResolveID(ctx context.Context, managedObjectID, ref string, meta map[string]any) (string, error) {
	id, err := s.resolveID(ctx, managedObjectID, ref, meta)
	return id, core.WrapLookup("remote access configuration", ref, err)
}

func (s *Service) resolveID(ctx context.Context, managedObjectID, ref string, meta map[string]any) (string, error) {
	if id, ok := strings.CutPrefix(ref, "id:"); ok {
		if strings.TrimSpace(id) == "" {
			return "", core.EmptyReference("remote access configuration reference")
		}
		return id, nil
	}
	name, isName := strings.CutPrefix(ref, "name:")
	if !isName {
		return ref, nil
	}
	if strings.TrimSpace(name) == "" {
		return "", core.EmptyReference("remote access configuration reference")
	}
	managedObjectID, err := s.resolveDevice(ctx, managedObjectID)
	if err != nil {
		return "", err
	}
	res := s.List(ctx, managedObjectID, ListOptions{})
	if res.Err != nil {
		return "", res.Err
	}
	for cfg, err := range res.Items() {
		if err != nil {
			return "", err
		}
		if cfg.Name() == name {
			if meta != nil {
				meta["id"] = cfg.ID()
				meta["name"] = cfg.Name()
				meta["source"] = "name"
			}
			return cfg.ID(), nil
		}
	}
	return "", &ConfigurationNotFoundError{Name: name}
}

// ErrConfigurationNotFound is matched (errors.Is) by the error [Service.ResolveID]
// returns when no configuration of the device has the requested name. The
// error is a [*ConfigurationNotFoundError], and also matches
// [core.ErrNameNotFound].
var ErrConfigurationNotFound = errors.New("remote access configuration not found")

// ConfigurationNotFoundError is the error of [Service.ResolveID] for a name
// which no configuration of the device has. Its text is
// "remote access configuration not found: name=<name>".
type ConfigurationNotFoundError struct {
	// Name is the name which matched nothing.
	Name string
}

// Error returns the message of ErrConfigurationNotFound and the name which was
// looked up.
func (e *ConfigurationNotFoundError) Error() string {
	return fmt.Sprintf("%s: name=%s", ErrConfigurationNotFound.Error(), e.Name)
}

// Is reports whether target is [ErrConfigurationNotFound] or [core.ErrNameNotFound].
func (e *ConfigurationNotFoundError) Is(target error) bool {
	return target == ErrConfigurationNotFound || target == core.ErrNameNotFound
}

// NotFoundName returns the resource and the name, see [core.NameNotFound].
func (e *ConfigurationNotFoundError) NotFoundName() (resource, name string) {
	return "remote access configuration", e.Name
}

var (
	// ErrPassthroughNotFound is matched (errors.Is) by the error [Service.Detect]
	// returns when no passthrough configuration has the requested id, name or
	// name pattern.
	ErrPassthroughNotFound = errors.New("remote access passthrough configuration not found")

	// ErrNoPassthrough is matched (errors.Is) by the error [Service.Detect]
	// returns when it was not given a name and the device has no passthrough
	// configuration.
	ErrNoPassthrough = errors.New("device has no remote access passthrough configuration")
)

// DetectOptions selects the passthrough configuration of a device for a
// remote access connection (see [Service.Detect]).
type DetectOptions struct {
	// Name is a configuration id, a name (case-insensitive) or a name pattern
	// with * wildcards. Leave it empty to select a configuration automatically.
	Name string
}

// Detect returns the passthrough configuration of a device to connect to, as
// the local proxy and the ssh client need one.
//
// With a Name, it returns the configuration with that id, else the first
// passthrough configuration with that name, else the first whose name matches
// the Name as a wildcard pattern. Without a Name, it returns the only
// passthrough configuration, else the first on port 22, else the first with
// "ssh" in its name, else the first one. The device is an id or a resolver form
// (name:, ext:, query:).
func (s *Service) Detect(ctx context.Context, device string, opt DetectOptions) (jsonmodels.RemoteAccessConfiguration, error) {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return jsonmodels.RemoteAccessConfiguration{}, err
	}
	if source.IsID(opt.Name) {
		res := s.Get(ctx, id, opt.Name, GetOptions{})
		if res.Err == nil {
			return res.Data, nil
		}
		// A name can look like an id, so match it by name below
	}

	res := s.List(ctx, id, ListOptions{})
	if res.Err != nil {
		return jsonmodels.RemoteAccessConfiguration{}, res.Err
	}
	passthrough := make([]jsonmodels.RemoteAccessConfiguration, 0)
	for cfg, err := range res.Items() {
		if err != nil {
			return jsonmodels.RemoteAccessConfiguration{}, err
		}
		if strings.EqualFold(cfg.Protocol(), string(types.RemoteAccessProtocolPassthrough)) {
			passthrough = append(passthrough, cfg)
		}
	}

	if opt.Name != "" {
		for _, cfg := range passthrough {
			if strings.EqualFold(cfg.Name(), opt.Name) {
				return cfg, nil
			}
		}
		for _, cfg := range passthrough {
			if ok, _ := matcher.MatchWithWildcards(cfg.Name(), opt.Name); ok {
				return cfg, nil
			}
		}
		return jsonmodels.RemoteAccessConfiguration{}, fmt.Errorf("%w: name=%s", ErrPassthroughNotFound, opt.Name)
	}

	switch len(passthrough) {
	case 0:
		return jsonmodels.RemoteAccessConfiguration{}, fmt.Errorf("%w: id=%s", ErrNoPassthrough, id)
	case 1:
		return passthrough[0], nil
	}
	for _, cfg := range passthrough {
		if cfg.Port() == 22 {
			return cfg, nil
		}
	}
	for _, cfg := range passthrough {
		if strings.Contains(strings.ToLower(cfg.Name()), "ssh") {
			return cfg, nil
		}
	}
	return passthrough[0], nil
}

// CreateOptions are the options to create a remote access configuration.
type CreateOptions struct {
	// Body is the request body, sent as it is (name, hostname, port, protocol, ...).
	Body any
}

// Create remote access configuration. device is the id of the device, or a
// resolver form (name:, ext:, query:).
func (s *Service) Create(ctx context.Context, device string, opt CreateOptions) op.Result[jsonmodels.RemoteAccessConfiguration] {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RemoteAccessConfiguration](err)
	}
	return httpcore.Execute(ctx, s.createB(id, opt.Body), jsonmodels.NewRemoteAccessConfiguration)
}

func (s *Service) createB(managedObjectID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(paramManagedObjectID, managedObjectID).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiConfigurations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a remote access configuration.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any
}

// Update remote access configuration. device is the id of the device, or a
// resolver form (name:, ext:, query:); configurationID is the id of the
// configuration. The body of the request is opt.Body.
func (s *Service) Update(ctx context.Context, device, configurationID string, opt UpdateOptions) op.Result[jsonmodels.RemoteAccessConfiguration] {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RemoteAccessConfiguration](err)
	}
	return httpcore.Execute(ctx, s.updateB(id, configurationID, opt), jsonmodels.NewRemoteAccessConfiguration)
}

func (s *Service) updateB(managedObjectID, configurationID string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramManagedObjectID, managedObjectID).
		SetPathParam(paramID, configurationID).
		SetBody(opt.Body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConfiguration)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a remote access configuration. It
// has no fields yet.
type DeleteOptions struct{}

// Delete remote access configuration. device is the id of the device, or a
// resolver form (name:, ext:, query:); configurationID is the id of the
// configuration.
func (s *Service) Delete(ctx context.Context, device, configurationID string, opt DeleteOptions) op.Result[core.NoContent] {
	id, err := s.resolveDevice(ctx, device)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, configurationID))
}

func (s *Service) deleteB(managedObjectID, configurationID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramManagedObjectID, managedObjectID).
		SetPathParam(paramID, configurationID).
		SetURL(apiConfiguration)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register1(newService) }
