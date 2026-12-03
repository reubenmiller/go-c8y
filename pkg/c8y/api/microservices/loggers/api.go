// Package loggers manages the runtime log levels of a microservice via the
// Spring Boot actuator endpoints that Cumulocity proxies at
// /service/{name}/loggers. This only works for Spring Boot microservices based
// on the Cumulocity Java Microservice SDK.
package loggers

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	// apiLoggers lists the loggers of a microservice.
	apiLoggers = "/service/{name}/loggers"
	// apiLogger addresses a single logger (by qualified package/class name).
	apiLogger = "/service/{name}/loggers/{loggerName}"
)

const (
	paramName       = "name"
	paramLoggerName = "loggerName"

	// resultProperty is the field in the /loggers response that holds the
	// logger-name -> configuration map.
	resultProperty = "loggers"
)

// Service manages microservice log levels.
type Service struct{ svc httpcore.Service }

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common}
}

// ListOptions are the options to list a microservice logger. It has no fields yet.
type ListOptions struct{}

// List returns the configured loggers of a microservice. The server answers
// with {levels, loggers, groups}; the "loggers" map is plucked and rendered
// as-is (it is keyed by logger name, not an array).
func (s *Service) List(ctx context.Context, name string, opt ListOptions) op.Result[jsonmodels.MicroserviceLogger] {
	return httpcore.ExecuteCollection(ctx, s.listB(name), resultProperty, "", jsonmodels.NewMicroserviceLogger)
}

func (s *Service) listB(name string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramName, name).
		SetURL(apiLoggers)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get a microservice logger. It has no fields yet.
type GetOptions struct{}

// Get returns the configured/effective log level of a single logger (a
// qualified package or class name).
func (s *Service) Get(ctx context.Context, name string, loggerName string, opt GetOptions) op.Result[jsonmodels.MicroserviceLogger] {
	return httpcore.Execute(ctx, s.getB(name, loggerName), jsonmodels.NewMicroserviceLogger)
}

func (s *Service) getB(name string, loggerName string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramName, name).
		SetPathParam(paramLoggerName, loggerName).
		SetURL(apiLogger)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// SetOptions are the options of [Service.Set].
type SetOptions struct {
	// Body is the request body, sent as it is: a map, a json.RawMessage or any
	// value which marshals to a JSON object, for example
	// {"configuredLevel": "DEBUG"}.
	Body any `url:"-"`
}

// Set configures the log level of a logger by POSTing the given body (opt.Body, e.g.
// {"configuredLevel":"DEBUG"}). Passing {"configuredLevel":null} resets the
// logger to its default level (the CLI delete command). The endpoint returns no
// body on success.
func (s *Service) Set(ctx context.Context, name string, loggerName string, opt SetOptions) op.Result[jsonmodels.MicroserviceLogger] {
	return httpcore.Execute(ctx, s.setB(name, loggerName, opt.Body), jsonmodels.NewMicroserviceLogger)
}

func (s *Service) setB(name string, loggerName string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramName, name).
		SetPathParam(paramLoggerName, loggerName).
		SetURL(apiLogger)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
