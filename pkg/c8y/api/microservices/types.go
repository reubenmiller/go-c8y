package microservices

import (
	"encoding/json"
	"io"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// Application Bootstrap User Environment variables
const (
	EnvironmentBootstrapTenant   = "C8Y_BOOTSTRAP_TENANT"
	EnvironmentBootstrapUsername = "C8Y_BOOTSTRAP_USER"
	EnvironmentBootstrapPassword = "C8Y_BOOTSTRAP_PASSWORD"
)

// Application Environment variables
const (
	EnvironmentApplicationName = "APPLICATION_NAME"
	EnvironmentBaseURL         = "C8Y_BASEURL"
	EnvironmentTenant          = "C8Y_TENANT"
	EnvironmentUsername        = "C8Y_USER"
	EnvironmentPassword        = "C8Y_PASSWORD"
)

// EnvironmentMicroserviceIsolation is the name of the environment variable in
// which the platform tells a microservice its isolation level (per tenant or
// multi tenant).
const EnvironmentMicroserviceIsolation = "C8Y_MICROSERVICE_ISOLATION"

// GetBootstrapUserFromEnvironment returns the tenant, username and password set in environment variables (used by the microservice)
func GetBootstrapUserFromEnvironment() (tenant, username, password string) {
	return os.Getenv(EnvironmentBootstrapTenant), os.Getenv(EnvironmentBootstrapUsername), os.Getenv(EnvironmentBootstrapPassword)
}

// GetBootstrapBaseURLFromEnvironment returns the Cumulocity base URL from the
// C8Y_BASEURL environment variable, which is the standard variable injected by
// the Cumulocity platform into every microservice container.
func GetBootstrapBaseURLFromEnvironment() string {
	return os.Getenv(EnvironmentBaseURL)
}

// GetServiceUserFromEnvironment returns the service user information (tenant, username and password) from environment variables.
func GetServiceUserFromEnvironment() (tenant, username, password string) {
	return os.Getenv(EnvironmentTenant), os.Getenv(EnvironmentUsername), os.Getenv(EnvironmentPassword)
}

// ManifestFile is the name of the microservice manifest file.
var ManifestFile = "cumulocity.json"

// Manifest is the microservice manifest (cumulocity.json).
type Manifest struct {
	// Document type format discriminator. The accepted values are positive integer numbers proceeded by an optional "v", such as "v2" and "2". Values which do not conform to this convention are considered "v2"
	APIVersion types.APIVersion `json:"apiVersion,omitempty"`

	// Application name. The accepted letters are lowercase characters (a-z), digits (0-9), or hyphens (-). The maximum length for the name is 23 characters.
	Name string `json:"name,omitempty"`

	// Microservice contextPath is used to define extension points. The accepted letters are lowercase (a-z) and uppercase (A-Z) characters, digits, hyphens (-), dots (.), underscores (_), or tildes (~).
	// Default: Microservice name
	ContextPath string `json:"contextPath,omitempty"`

	// Application version. Must be a correct SemVer value but the "+" sign is disallowed.
	Version string `json:"version,omitempty"`

	// Application provider information. Simple name allowed for predefined providers, for example, c8y. Detailed object for external provider
	Provider Provider `json:"provider,omitempty"`

	// Deployment isolation. In case of PER_TENANT, there is a separate instance for each tenant; otherwise, there is one single instance for all subscribed tenants. Should be overridable on subscription and should affect billing.
	Isolation types.Isolation `json:"isolation,omitempty"`

	// In case of RESOURCES, the number of resources used is exposed for billing calculation per usage. In case of SUBSCRIPTION, all resources usage is counted for the microservice owner and the subtenant is charged for subscription.
	BillingMode types.BillingMode `json:"billingMode,omitempty"`

	// Enables scaling policy
	Scale types.Scale `json:"scale,omitempty"`

	// Defines the number of microservice instances. For auto-scaled microservices, the value represents the minimum number of microservices instances
	Replicas int `json:"replicas,omitempty,omitzero"`

	// Configuration for resources limits
	// Different default values may be configured by the system administrator.
	Resources *Resources `json:"resources,omitempty"`

	// Intended configuration for minimal required resources.
	// The values may be over-written based on system settings.
	RequestedResources *RequestedResources `json:"requestedResources,omitempty"`

	// List of permissions required by a microservice to work
	RequiredRoles []string `json:"requiredRoles"`

	// Roles provided by the microservice
	Roles []string `json:"roles,omitempty"`

	// Set of tenant options available to define the configuration of a microservice
	Settings []Option `json:"settings,omitempty"`

	// Allows to specify custom category for microservice settings. By default contextPath is used
	SettingsCategory string `json:"settingsCategory,omitempty"`

	// Defines a set of extensions that should be enabled for a microservice
	Extensions []map[string]any `json:"extensions,omitempty"`

	// Defines the strategy used to verify if a microservice is alive or requires a restart. If no probe is specified, the microservice is assumed to be always healthy. We recommend that you implement liveness probes for production microservices.
	LivenessProbe *Probe `json:"livenessProbe,omitempty"`

	// Defines the strategy used to verify if a microservice is ready to accept traffic. If no probe is specified, the microservice is assumed to be always able to accept traffic immediately after it was started. Omitting the readinessProbe in production microservices will lead to clients of the microservice being exposed to startup errors
	ReadinessProbe *Probe `json:"readinessProbe,omitempty"`
}

// NewManifest returns in (or a new Manifest when in is nil) with the options
// applied. It returns the first error of an option.
func NewManifest(in *Manifest, opts ...ManifestOption) (*Manifest, error) {
	if in == nil {
		in = &Manifest{}
	}
	for _, opt := range opts {
		if err := opt(in); err != nil {
			return nil, err
		}
	}
	return in, nil
}

// ManifestOption changes a Manifest, see [NewManifest] and [FromJSON].
type ManifestOption func(*Manifest) error

// FromJSON is a ManifestOption which reads the manifest from r, where it is
// JSON.
func FromJSON(r io.Reader) ManifestOption {
	return func(m *Manifest) error {
		dec := json.NewDecoder(r)
		err := dec.Decode(m)
		return err
	}
}

// FromFile is a ManifestOption which reads the manifest from the JSON file at
// path.
func FromFile(path string) ManifestOption {
	return func(m *Manifest) error {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		return FromJSON(file)(m)
	}
}

// Probe describes how the platform checks that a microservice is alive (the
// liveness probe) or ready (the readiness probe): the action to run and how
// often, how long and how many times to try it.
type Probe struct {
	// Commands to be executed on a container to probe the service
	Exec *ExecAction `json:"exec,omitempty"`

	// TCP socket connection attempt as a probe
	TCPSocket *TCPSocketAction `json:"tcpSocket,omitempty"`

	// TCP socket connection attempt as a probe
	HTTPGet *HTTPGetAction `json:"httpGet,omitempty"`

	// Tells the platform for how long it should wait before performing
	// the first probe
	InitialDelaySeconds int `json:"initialDelaySeconds,omitempty,omitzero"`

	// Defines in which interval the probe should be executed
	PeriodSeconds int `json:"periodSeconds,omitempty,omitzero"`

	// Minimum consecutive successes for the probe to be considered
	// successful after having failed
	SuccessThreshold int `json:"successThreshold,omitempty,omitzero"`

	// Number of seconds after which the probe times out
	TimeoutSeconds int `json:"timeoutSeconds,omitempty,omitzero"`

	// Number of failed probes after which an action should be taken
	FailureThreshold int `json:"failureThreshold,omitempty,omitzero"`
}

// ExecAction is a probe which runs a command in the container of the
// microservice.
type ExecAction struct {
	// Commands to be executed on a container to probe the service
	Command []string `json:"command,omitempty"`
}

// TCPSocketAction is a probe which tries to open a TCP connection to a host and
// port.
type TCPSocketAction struct {
	// Host to verify
	Host string `json:"host,omitempty"`
	// Port to verify
	Port int `json:"port,omitempty"`
}

// HTTPGetAction is a probe which sends an HTTP GET request to a host, port and
// path, and succeeds on a successful status.
type HTTPGetAction struct {
	// Host name to connect to
	Host string `json:"host,omitempty"`

	// Path to access on the HTTP server
	Path string `json:"path,omitempty"`

	// Port to verify
	Port int `json:"port,omitempty"`

	// Scheme to use for connecting to the host (HTTP or HTTPS)
	Scheme string `json:"scheme,omitempty"`

	// HTTP headers to be added to a request
	Headers []HTTPHeader `json:"headers,omitempty"`
}

// HTTPHeader is one header which an HTTPGetAction adds to its request.
type HTTPHeader struct {
	// Header name
	Name string `json:"name,omitempty"`
	// Header value
	Value string `json:"value,omitempty"`
}

// Resources are the upper limits of the CPU and memory which a microservice may
// use.
type Resources struct {
	// Limit for number of CPUs or CPU time
	// A different default value may be configured by the system administrator.
	CPU string `json:"cpu,omitempty"`

	// Limit for microservice memory usage
	// Possible units are: E, P, T, G, M, K, Ei, Pi, Ti, Gi, Mi, Ki
	// A different default value may be configured by the system administrator
	Memory string `json:"memory,omitempty"`
}

// RequestedResources are the CPU and memory which a microservice asks the
// platform to reserve for it.
type RequestedResources struct {
	// Intended minimal requirements for number of CPUs or CPU time
	// The value may be over-written based on system settings
	CPU string `json:"cpu,omitempty"`

	// Intended minimal requirements for microservice memory usage
	// The value may be over-written based on system settings.
	// Possible units are: E, P, T, G, M, K, Ei, Pi, Ti, Gi, Mi, Ki
	// A different default value may be configured by the system administrator
	Memory string `json:"memory,omitempty"`
}

// Option is a setting of a microservice.
type Option struct {
	// Key of the option
	Key string `json:"key,omitempty"`

	// Default value
	DefaultValue string `json:"defaultValue,omitempty"`

	// Defines if the option can be changed by a subscribed tenant on runtime
	// Default: false
	Editable *bool `json:"editable,omitempty"`

	// Defines if an editable option is reset upon microservice update
	// Default: true
	OverwriteOnUpdate *bool `json:"overwriteOnUpdate,omitempty"`

	// Specifies if an option should be inherited from the owner
	// Default: true
	InheritFromOwner *bool `json:"inheritFromOwner,omitempty"`
}

// NewOption returns in (or a new Option when in is nil) with the option
// functions applied.
func NewOption(in *Option, opts ...OptionFunc) *Option {
	if in == nil {
		in = &Option{}
	}
	for _, opt := range opts {
		opt(in)
	}
	return in
}

// OptionFunc changes an Option, see [NewOption] and [WithOverwriteOnUpdate].
type OptionFunc func(*Option)

// WithOverwriteOnUpdate set the overwrite on update value
func WithOverwriteOnUpdate(v bool) OptionFunc {
	return func(in *Option) {
		in.OverwriteOnUpdate = &v
	}
}

// WithInheritFromOwner set the inherit from owner value
func WithInheritFromOwner(v bool) OptionFunc {
	return func(in *Option) {
		in.InheritFromOwner = &v
	}
}

// Provider is the company which provides a microservice.
type Provider struct {
	// Company name of the provider
	Name string `json:"name,omitempty"`

	// Website of the provider
	Domain string `json:"domain,omitempty"`

	// Email of the support person
	Support string `json:"support,omitempty"`
}
