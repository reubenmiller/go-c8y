package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/auditrecords"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/bulkoperations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/databroker"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/datahub"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dataprep"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deploymentmanager"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/dtm"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartresttemplates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/logintokens"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/applicationplugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser/totp"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"github.com/zalando/go-keyring"
	"golang.org/x/sync/singleflight"
	"resty.dev/v3"
)

// ErrNotFound matches any 404 error with errors.Is: a real 404 response, the
// "no result" error of the op package (op.ErrNotFound) and core.ErrNotFound.
var ErrNotFound = Error{Code: 404}

// ErrNoLoginMethodAvailable is returned by LoginWithOptions when a Preference
// list is given but no method in the list could be used (all were either missing
// the required credentials or skipped because the tenant has no external OAuth2
// provider configured).
var ErrNoLoginMethodAvailable = errors.New("login: no method available (all preferences exhausted)")

// AuthFunc computes the value of the Authorization header for one request. It
// returns an error to stop the request from being sent.
type AuthFunc func(r *http.Request) (string, error)

// A Client manages communication with the Cumulocity API.
type Client struct {
	clientMu   sync.Mutex       // clientMu protects the client during calls that modify the CheckRedirect func.
	logger     *slog.Logger     // ClientOptions.Logger; nil uses slog.Default()
	websocket  WebsocketOptions // ClientOptions.Websocket
	httpClient *resty.Client    // HTTP client used to communicate with the API.

	// Transport chain: dryRunTransport -> middleware -> baseTransport.
	dryRunTransport *DryRunTransport
	baseTransport   http.RoundTripper
	middleware      []Middleware

	// Show sensitive information
	showSensitive atomic.Bool

	// debugEnabled controls whether the debug response middleware produces output.
	debugEnabled atomic.Bool

	// stateMu protects baseURL and auth, which SetBaseURL, SetAuth, SetToken,
	// ResolveTenant and the login flows change while requests are in flight.
	// Read them with BaseURL and Auth.
	stateMu sync.RWMutex

	// baseURL is the base URL for API requests, always with a trailing slash.
	baseURL *url.URL

	// userAgent is sent as the User-Agent header (ClientOptions.UserAgent or
	// the default); it never changes after NewClient.
	userAgent string

	// retryDelay is the wait schedule between retries, see RetryOptions.
	retryDelay retryDelay

	// retryAfterMax is RetryOptions.RetryAfterMax with its default applied; a
	// negative value means no cap.
	retryAfterMax time.Duration

	// retryNonIdempotent is RetryOptions.RetryNonIdempotent.
	retryNonIdempotent bool

	// retryDial is true when RetryOptions.Count is above 0: only then a refused
	// connection or an unknown host is retried.
	retryDial bool

	// auth are the static credentials of the client.
	auth authentication.AuthOptions

	// tokenSource is the active bearer-token provider. It is set automatically
	// from Auth credentials in NewClient, or can be supplied via AuthOptions.TokenSource.
	tokenSource authentication.TokenSource

	// givenToken is the token which the caller gave (Auth.Token), empty once a
	// login of the client replaced it. Guarded by clientMu.
	givenToken string

	// contextTokenExchange controls whether per-request basic credentials
	// (WithAuth / WithServiceUser) are exchanged for OAI-Secure bearer tokens.
	// See SetContextTokenExchange.
	contextTokenExchange atomic.Bool

	// contextTokens caches per tenant/user token sources used by the context
	// token exchange (key: "{tenant}/{username}", value: *contextTokenEntry).
	contextTokens sync.Map

	// contextCertificateSource, see ClientOptions.ContextCertificateSource.
	contextCertificateSource func(tenant string) (tls.Certificate, error)

	// useKeyRing is ClientOptions.UseKeyRing; it never changes after NewClient.
	useKeyRing bool

	// realtime is created on the first Realtime call (see Close); realtimeMu
	// protects it.
	realtimeMu sync.Mutex
	realtime   *realtime.Client

	// closeOnce, closed: see Close. ownsTransport is true when NewClient built
	// baseTransport (no ClientOptions.Transport).
	closeOnce     sync.Once
	closed        atomic.Bool
	ownsTransport bool

	// tenantLookup shares the lazy tenant lookup of concurrent first requests.
	tenantLookup singleflight.Group

	common httpcore.Service // Reuse a single struct instead of allocating one for each service on the heap.

	// The services of the Cumulocity API, one field per API, grouped by area.
	// Related services are nested (for example Applications.Versions and
	// Users.Current).

	// Inventory and device management.

	// ManagedObjects is the inventory: managed objects, their child references
	// and their supported series.
	ManagedObjects *managedobjects.Service
	// Devices is the device view of the inventory: devices, device
	// registration, device credentials and enrollment.
	Devices *devices.Service
	// DeviceGroups is the device groups and their members.
	DeviceGroups *devicegroups.Service
	// SmartGroups is the smart groups: groups of devices which an inventory
	// query selects.
	SmartGroups *smartgroups.Service
	// DeviceProfiles is the device profiles: the firmware, software and
	// configuration a device should run.
	DeviceProfiles *deviceprofiles.Service
	// Agents is the agents: managed objects which are agents.
	Agents *agents.Service
	// Identity is the external identities, which map the id of a device in an
	// external system to a managed object.
	Identity *identity.Service
	// Repository is the software, firmware and configuration repository.
	Repository *repository.Service
	// SmartRestTemplates is the SmartREST 2.0 template collections.
	SmartRestTemplates *smartresttemplates.Service

	// Data: alarms, events, measurements and operations.

	// Alarms is the alarms.
	Alarms *alarms.Service
	// Events is the events.
	Events *events.Service
	// Measurements is the measurements.
	Measurements *measurements.Service
	// Operations is the device operations.
	Operations *operations.Service
	// BulkOperations is the bulk operations, which run an operation on a group
	// of devices.
	BulkOperations *bulkoperations.Service
	// Binaries is the binaries (files) of the inventory.
	Binaries *binaries.Service
	// AuditRecords is the audit records.
	AuditRecords *auditrecords.Service
	// RetentionRules is the retention rules: how long the platform keeps its
	// data.
	RetentionRules *retentionrules.Service

	// Tenants, users and login.

	// Tenants is the tenants, their options, statistics and login tokens.
	Tenants *tenants.Service
	// Users is the users and their roles and groups.
	Users *users.Service
	// UserGroups is the user groups and their members.
	UserGroups *usergroups.Service
	// UserRoles is the user roles and who has them.
	UserRoles *userroles.Service
	// LoginOptions is the login options of the tenant (basic, OAuth2, SSO).
	LoginOptions *loginoptions.Service
	// TrustedCertificates is the trusted certificates, the certificate
	// authority and the certificate revocation list.
	TrustedCertificates *trustedcertificates.Service
	// Features is the feature toggles of the platform.
	Features *features.Service

	// Applications and UI.

	// Applications is the applications and their versions.
	Applications *applications.Service
	// Microservices is the microservices: subscriptions, logs, the current
	// microservice and the bootstrap user.
	Microservices *microservices.Service
	// UIPlugins is the UI plugins (web application extensions).
	UIPlugins *plugins.Service
	// UIApplicationPlugins is the UI plugins installed in a hosted application.
	UIApplicationPlugins *applicationplugins.Service

	// Realtime, notifications and remote access.

	// Notification2 is Notification 2.0: subscriptions, tokens and the
	// websocket client.
	Notification2 *notification2.Service
	// RemoteAccess is Cloud Remote Access: the configurations of a device.
	RemoteAccess *remoteaccess.Service

	// Platform services.

	// DataBroker is the data broker connectors.
	DataBroker *databroker.Service
	// DataHub is Device Data Hub: SQL queries over the offloaded data.
	DataHub *datahub.Service
	// DataPreparation is the Data Preparation API.
	DataPreparation *dataprep.Service
	// DeploymentManager is the Deployment Manager: gated rollouts.
	DeploymentManager *deploymentmanager.Service
	// DigitalTwin is the Digital Twin Manager (DTM).
	DigitalTwin *dtm.Service
}

const (
	// defaultApplication is the X-Application header of every request.
	defaultApplication = "go-client"
)

var (
	// EnvVarLoggerHideSensitive environment variable name used to control whether sensitive session information is logged or not. When set to "true", then the tenant, username, password, base 64 passwords will be obfuscated from the log messages
	EnvVarLoggerHideSensitive = "C8Y_LOGGER_HIDE_SENSITIVE"
)

// FormatBaseURL formats the base url to ensure it is normalised for cases where the
// scheme can be missing, and the trailing slash (which affects the default path used in calls)
func FormatBaseURL(v string) string {
	// add a default scheme if missing
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}

	if strings.HasSuffix(v, "/") {
		return v
	}
	return v + "/"
}

// ClientOptions are the settings of a client, for [NewClient].
type ClientOptions struct {
	BaseURL string

	Auth authentication.AuthOptions

	// Show sensitive information in the logs (e.g. credentials in Authorization headers).
	// When true, sensitive headers are NOT redacted in debug output.
	// Has no effect unless Debug is also true.
	ShowSensitive bool

	// Debug logs every HTTP request and response of this client through the
	// Logger at slog.LevelDebug (the records "request" and "response", and
	// "retry" for each request which is sent again), including any calls made
	// during NewClient() itself (e.g. the initial token fetch via certificate
	// auth). The attributes are method, path, status, duration, attempt and
	// request_id, with the headers and the body. Sensitive headers are redacted
	// unless ShowSensitive is also set. The handler of the Logger decides
	// whether the records are printed: it must accept slog.LevelDebug. With
	// Debug and no Logger, the records go to standard error.
	Debug bool

	// Logger receives the messages of the HTTP layer and of the client: the
	// debug records of Debug at debug level, its warnings (e.g. credentials
	// sent over plain HTTP) at info level and its errors at error level.
	// Clients built on this one (e.g. remoteaccess) log to it too, see
	// Client.Logger. nil uses slog.Default(), and a text handler on standard
	// error at debug level for the debug records of Debug.
	Logger *slog.Logger

	// Enable Keyring for saving and retrieving a token
	UseKeyRing bool

	// InsecureSkipVerify skips the verification of the certificate of the
	// server, for the HTTP requests and the websocket connections. Not
	// recommended. Websockets can be set differently with Websocket.
	InsecureSkipVerify bool

	// Websocket sets the TLS, proxy, handshake timeout and dry-run behavior of
	// the websocket connections (realtime, notification2, remote access), which
	// by default follow the HTTP transport. See [WebsocketOptions].
	Websocket WebsocketOptions

	// UserAgent is the User-Agent header of every request and websocket
	// upgrade, sent exactly as given. Empty keeps the default,
	// "go-c8y/<module version> (<go version>; <os>/<arch>)", for example
	// "go-c8y/v2.0.0 (go1.27; linux/amd64)". The X-Application header is always
	// "go-client".
	UserAgent string

	// Transport is the base transport of every request. Empty (nil) builds a
	// default transport, which the client owns: it sets the TLS configuration
	// from InsecureSkipVerify and the client certificate, and Close closes its
	// idle connections. A transport which you give is used as the base: the
	// middleware of ClientOptions.Middleware wraps it, Close leaves its idle
	// connections open, and the client replaces the TLSClientConfig of an
	// *http.Transport with one which holds InsecureSkipVerify only. It does the
	// same through a SetTLSClientConfig(*tls.Config) error method, and for the
	// transport which a BaseTransport() http.RoundTripper method returns; any
	// other transport keeps its own TLS settings. It is the place for
	// a transport which caches, traces (for example otelhttp) or fakes the
	// platform in a test.
	Transport http.RoundTripper

	// Middleware wraps the transport for every request the client sends; the
	// first entry sees the request first. See Middleware. More can be added
	// later with Client.Use.
	Middleware []Middleware

	// Retry configures how failed requests are retried, see [RetryOptions]. nil
	// keeps the default: 3 retries, waiting between 2s and 30s, no circuit
	// breaker.
	Retry *RetryOptions

	// Timeout sets a global HTTP-level timeout for each attempt of every
	// request made by this client. There is no default: zero means a request
	// waits as long as the server and the network allow. Set a context
	// deadline for a limit of the whole call, retries and their waits
	// included: ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	Timeout time.Duration

	// MTLSPort is the port used for the mutual-TLS device-certificate token endpoint.
	// Defaults to "8443" when empty. This is the port on which Cumulocity listens for
	// mTLS connections (e.g. POST /devicecontrol/deviceAccessToken).
	MTLSPort string

	// NameLookup sets what a "name:" or "query:" reference of the inventory (a
	// managed object, a device, a device group, an agent, a software item, ...)
	// does when it matches more than one object. The zero value,
	// NameLookupStrict, fails with an error for which IsAmbiguous is true.
	// NameLookupFirstMatch takes the first match the platform returns. Use
	// WithNameLookup to set it for one call.
	NameLookup NameLookup

	// ContextTokenExchange enables exchanging per-request basic credentials
	// (api.WithAuth / api.WithServiceUser) for OAI-Secure bearer tokens, cached
	// per tenant/user. See Client.SetContextTokenExchange for details.
	ContextTokenExchange bool

	// ContextCertificateSource, when set, provides a client certificate per
	// tenant for ContextTokenExchange. When it returns a certificate (RSA key),
	// per-tenant tokens are obtained with the certificate exchange
	// (POST /tenant/oauth/certificate) instead of the password. Return an
	// empty tls.Certificate to use the password for that tenant.
	ContextCertificateSource func(tenant string) (tls.Certificate, error)
}

// RetryNone is the [RetryOptions.Count] which turns retries off: every request
// is sent once.
const RetryNone = -1

// defaultRetryAfterMax is the default of [RetryOptions.RetryAfterMax].
const defaultRetryAfterMax = 2 * time.Minute

// RetryOptions configures the retries of failed requests, see ClientOptions.Retry.
// The zero value of every field keeps its default, so RetryOptions{} retries
// like a nil RetryOptions; set Count to [RetryNone] to turn retries off.
//
// Which requests are retried depends on the method, because Cumulocity has no
// idempotency key and a POST which reached the server before a gateway error
// would otherwise create a second alarm, event or operation:
//
//   - GET, HEAD, OPTIONS, PUT and DELETE are retried on a network error (except
//     TLS certificate errors, too many redirects and an invalid URL scheme or
//     header), on 429 and on 5xx except 501. With the default Count, a refused
//     connection and an unknown host are not retried (see Count).
//   - POST and PATCH are retried only on 429 and on 503 with a Retry-After
//     header, which say that the server did not process the request. With
//     RetryNonIdempotent they follow the rule of GET.
//   - Bulk requests (managed object bulk create and update, trusted
//     certificates in bulk, measurements created as a list) follow the rule of
//     a POST, also the bulk update, which is a PUT. A request whose error
//     response names a batch item (see [core.BatchError]) is never retried,
//     because some items may be written. A bulk registration is a multipart
//     request, which the client cannot send again: it is sent once.
//   - 4xx responses other than 429 are never retried. A 401 renews an expired
//     or revoked token and sends GET, HEAD, OPTIONS, PUT and DELETE requests
//     again once; POST and PATCH are not sent again after a 401.
//     A token which the caller gave together with a password or certificate is
//     renewed after any 401. ClientOptions.Auth.DisableAutoLogin turns the
//     renewal with those credentials off.
//
// The defaults are 3 retries, waiting 2s to 30s between them (the Retry-After
// header of a 429 or 503 is used instead, up to RetryAfterMax of 2 minutes),
// no circuit breaker and no request timeout. [op.Result].Attempts reports how often a request was sent.
type RetryOptions struct {
	// Count is the maximum number of retries after the first attempt. 0 keeps
	// the default (3 retries). Use [RetryNone] (or any negative value) to send
	// every request once.
	//
	// The default does not retry a connection that is refused or a host name
	// that does not resolve: the call fails at once with the dial error, so a
	// program that talks to a host which is down does not wait for 14 s or more.
	// An explicit count above 0, also 3 (the default number), retries them like
	// any other network error, for example while a local platform starts.
	Count int

	// WaitMin is the time to wait before the first retry. 0 keeps the default (2s).
	WaitMin time.Duration

	// WaitMax is the maximum time to wait between two retries. 0 keeps the
	// default (30s).
	WaitMax time.Duration

	// RetryAfterMax is the longest wait for the Retry-After header of a 429 or
	// 503 response which the client accepts. A response which asks for a longer
	// wait is not retried: the call returns it at once, and
	// [core.Error.RetryAfter] tells the wait, so the caller can decide. 0 keeps
	// the default (2 minutes); a negative value waits for any Retry-After.
	RetryAfterMax time.Duration

	// Exponential waits WaitMin before the first retry, twice as long before the
	// second, and so on (4x, 8x, ...), but at most WaitMax, without jitter. This
	// is the schedule of hashicorp/go-retryablehttp. The default schedule (false)
	// starts at twice WaitMin, with jitter. In both cases the Retry-After header
	// of a 429 or 503 response is used instead.
	Exponential bool

	// RetryNonIdempotent retries POST and PATCH requests like GET: on network
	// errors, 429 and 5xx except 501. Set it only when a request which was sent
	// twice does no harm, or when the caller can tell. Bulk requests follow the
	// same rule, except that a response with a bulkRequest error is never
	// retried. A measurement collection retried on a plain 500 may write
	// duplicates.
	RetryNonIdempotent bool

	// CircuitBreaker configures the circuit breaker of the client. nil keeps it
	// off, see [CircuitBreakerOptions].
	CircuitBreaker *CircuitBreakerOptions
}

// CircuitBreakerOptions configures the circuit breaker which stops sending
// requests to a server that keeps failing: when FailureThreshold requests
// failed (HTTP 5xx or a network error) within the sliding window, further
// requests fail immediately without being sent, until ResetTimeout has passed.
// Then single probe requests are let through, and the breaker closes again
// after SuccessThreshold consecutive successes. The defaults are 10 failures,
// 5 successes and 15 seconds. A rejected request fails with [ErrCircuitOpen].
//
// The circuit breaker is off unless Enabled is true.
type CircuitBreakerOptions struct {
	// Enabled turns the circuit breaker on. The other fields are ignored when it
	// is false.
	Enabled bool

	// FailureThreshold is the number of failures which opens the breaker. 0
	// keeps the default (10).
	FailureThreshold int

	// SuccessThreshold is the number of consecutive successful probe requests
	// which closes the breaker again. 0 keeps the default (5).
	SuccessThreshold int

	// ResetTimeout is how long the breaker stays open before it lets probe
	// requests through. 0 keeps the default (15s).
	ResetTimeout time.Duration
}

const (
	defaultCircuitBreakerFailures  = 10
	defaultCircuitBreakerSuccesses = 5
	defaultCircuitBreakerReset     = 15 * time.Second
)

// Realtime returns the realtime (Bayeux) client of this API client. The client
// is created on the first call (and on the first SubscribeStream of a service),
// so a client which never uses realtime starts nothing. [Client.Close] stops it.
//
// The realtime client connects through the API client (see
// [Client.DialWebsocket]): it uses the client's TLS and proxy settings, reads
// the current authorization for every connect and reconnect (a token refreshed
// since the first call is used), applies request middleware and respects dry run
// ([WithDryRun]) and the other context options of [realtime.Client.ConnectContext].
//
// After [Client.Close] the returned client cannot connect: connecting fails
// with [ErrClientClosed].
func (c *Client) Realtime() *realtime.Client {
	c.realtimeMu.Lock()
	defer c.realtimeMu.Unlock()
	if c.realtime == nil {
		// realtime.NewClient only fails for an invalid host, which NewClient
		// has already checked.
		rc, err := realtime.NewClient(nil, realtime.ClientOptions{
			Host:      c.BaseURL().String(),
			Connector: c,
			Logger:    c.logger,
		})
		if err != nil {
			// Unreachable for a validated base URL; keep the failure visible
			// instead of returning a nil client.
			c.Logger().Error("Failed to create the realtime client", "err", err)
			return nil
		}
		c.realtime = rc
	}
	return c.realtime
}

// ErrClientClosed is returned when a websocket connection (a realtime
// subscription, notification2 or remote access) is opened on a client which was
// closed with [Client.Close]. Match it with errors.Is.
var ErrClientClosed = errors.New("client is closed")

// Close stops what the client started: the realtime client, if one was created,
// and the idle connections of the transport the client created. It is safe to
// call more than once and from several goroutines; every call after the first
// returns nil.
//
// Close does not cancel requests in flight. Requests made after Close still
// work, but a new websocket connection fails with [ErrClientClosed]. A transport
// passed in ClientOptions.Transport is not closed.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.realtimeMu.Lock()
		rc := c.realtime
		c.realtimeMu.Unlock()
		if rc != nil {
			err = rc.Close()
		}
		if c.ownsTransport {
			if t, ok := c.baseTransport.(*http.Transport); ok {
				t.CloseIdleConnections()
			}
		}
	})
	return err
}

// NewClientFromEnvironment creates a client from the C8Y_* environment
// variables (see authentication.HostFromEnvironment and
// authentication.FromEnvironment). The environment only fills what opt leaves
// empty: opt.BaseURL when it is empty, and opt.Auth when it carries no
// credentials (the tenant of the environment is also used when opt.Auth has
// credentials but no tenant). What the caller sets in opt is kept. It returns
// an error when no host is available or the host is invalid, see [NewClient].
func NewClientFromEnvironment(opt ClientOptions) (*Client, error) {
	if opt.BaseURL == "" {
		opt.BaseURL = authentication.HostFromEnvironment()
	}
	opt.Auth = mergeAuth(opt.Auth, authentication.FromEnvironment())
	return NewClient(opt)
}

// mergeAuth returns explicit, with the tenant of fallback when explicit has
// none. When explicit has no credentials at all, fallback is used as a whole.
func mergeAuth(explicit, fallback authentication.AuthOptions) authentication.AuthOptions {
	hasCredentials := explicit.Username != "" || explicit.Password != "" ||
		explicit.Token != "" || explicit.Certificate != "" ||
		explicit.CertificateKey != "" || explicit.TokenSource != nil
	if !hasCredentials {
		if len(explicit.AuthType) > 0 {
			fallback.AuthType = explicit.AuthType
		}
		if explicit.CertificateTransport != "" {
			fallback.CertificateTransport = explicit.CertificateTransport
		}
		if explicit.Tenant != "" {
			fallback.Tenant = explicit.Tenant
		}
		fallback.DisableAutoLogin = explicit.DisableAutoLogin
		return fallback
	}
	if explicit.Tenant == "" {
		explicit.Tenant = fallback.Tenant
	}
	return explicit
}

// buildCertChainHeader returns the value for the X-SSL-CERT-CHAIN request header
// derived from the intermediate certificates in the supplied auth credentials.
// Returns an empty string when no certificate is configured or when there are no
// intermediate certificates in the chain (i.e. the leaf cert was issued directly
// by a root that is already trusted by the platform).
func buildCertChainHeader(auth authentication.AuthOptions) string {
	if auth.Certificate == "" || auth.CertificateKey == "" {
		return ""
	}
	var cert tls.Certificate
	var err error
	if _, statErr := os.Stat(auth.CertificateKey); statErr == nil {
		cert, err = tls.LoadX509KeyPair(auth.Certificate, auth.CertificateKey)
	} else {
		cert, err = tls.X509KeyPair([]byte(auth.Certificate), []byte(auth.CertificateKey))
	}
	if err != nil {
		return ""
	}
	headerValue, err := certutil.CertificateChain([]tls.Certificate{cert}).Header()
	if err != nil || len(headerValue) == 0 {
		return ""
	}
	return string(headerValue)
}

// errTLSConfigUnsupported is returned by setTLSConfig for a transport which has
// no way to take TLS settings.
var errTLSConfigUnsupported = errors.New("transport does not support TLS configuration")

// setTLSConfig attempts to set TLS configuration on a transport.
// It tries multiple approaches to handle different transport implementations.
func setTLSConfig(transport http.RoundTripper, insecureSkipVerify bool) error {
	tlsConfig := &tls.Config{
		InsecureSkipVerify: insecureSkipVerify,
	}

	switch t := transport.(type) {
	case *http.Transport:
		t.TLSClientConfig = tlsConfig
		return nil
	case interface{ SetTLSClientConfig(*tls.Config) error }:
		return t.SetTLSClientConfig(tlsConfig)
	case interface{ BaseTransport() http.RoundTripper }:
		// Transport wrapper that exposes its base transport
		return setTLSConfig(t.BaseTransport(), insecureSkipVerify)
	}

	return errTLSConfigUnsupported
}

func positiveOrDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

func retryWaitOrDefault(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

// newRestyClient creates the resty client with the default retry, error and
// circuit breaker settings, and applies the timeout and base URL from opts.
func newRestyClient(opts ClientOptions, targetBaseURL *url.URL) *resty.Client {
	logger := newRestyLogger(opts.Logger)
	rclient := resty.New().
		SetResultError(core.APIError{}).
		SetLogger(logger)
	// Credentials over plain HTTP to a loopback host (a test server) are not a
	// risk worth a message.
	rclient.AddRequestMiddleware(logger.quietForLoopbackHosts())

	// The SDK decides which requests are retried (see shouldRetry), so resty
	// must not skip POST and PATCH on its own, and its default conditions
	// (which retry a temporary network error such as a timeout for any method
	// once POST and PATCH are allowed) must not run.
	rclient.SetRetryAllowNonIdempotent(true)
	rclient.SetRetryDefaultConditions(false)

	cb := CircuitBreakerOptions{}
	if r := opts.Retry; r != nil && r.CircuitBreaker != nil {
		cb = *r.CircuitBreaker
	}
	if cb.Enabled {
		rclient.SetCircuitBreaker(resty.NewCircuitBreakerCount(
			uint64(positiveOrDefault(cb.FailureThreshold, defaultCircuitBreakerFailures)),
			uint64(positiveOrDefault(cb.SuccessThreshold, defaultCircuitBreakerSuccesses)),
			retryWaitOrDefault(cb.ResetTimeout, defaultCircuitBreakerReset),
		))
	}

	var r RetryOptions
	if opts.Retry != nil {
		r = *opts.Retry
	}
	rclient.SetRetryCount(retryCount(r.Count))
	waitMin := retryWaitOrDefault(r.WaitMin, defaultRetryWaitMin)
	waitMax := retryWaitOrDefault(r.WaitMax, defaultRetryWaitMax)
	rclient.SetRetryWaitTime(waitMin)
	rclient.SetRetryMaxWaitTime(waitMax)

	if opts.Timeout > 0 {
		rclient.SetTimeout(opts.Timeout)
	}

	if targetBaseURL != nil {
		rclient.SetBaseURL(targetBaseURL.String())
	}
	return rclient
}

// loadClientKeyPair loads a client certificate from either file paths or PEM
// encoded content (the key being a file path when it exists on disk).
func loadClientKeyPair(certificate, key string) (tls.Certificate, error) {
	if _, statErr := os.Stat(key); statErr == nil {
		return tls.LoadX509KeyPair(certificate, key)
	}
	return tls.X509KeyPair([]byte(certificate), []byte(key))
}

// newDefaultTransport clones the default transport and configures its TLS
// settings, including client certificates for mTLS when supplied.
func newDefaultTransport(opts ClientOptions, log *slog.Logger) *http.Transport {
	defaultTransport := http.DefaultTransport.(*http.Transport).Clone()
	tlsCfg := &tls.Config{
		InsecureSkipVerify: opts.InsecureSkipVerify,
	}
	// Attach client certificates directly to the transport for mTLS (e.g.
	// device certificate auth on port 8443). SetCertificateChainHeaderIfRequired
	// configures resty's own internal TLS state, but the SetTransport call
	// replaces the transport entirely and loses those settings. We must therefore
	// also set the certificates on the transport we are about to install.
	if opts.Auth.Certificate != "" && opts.Auth.CertificateKey != "" {
		cert, certErr := loadClientKeyPair(opts.Auth.Certificate, opts.Auth.CertificateKey)
		if certErr == nil {
			tlsCfg.Certificates = []tls.Certificate{cert}
		} else {
			log.Debug("Failed to load client certificate onto transport", "err", certErr)
		}
	}
	defaultTransport.TLSClientConfig = tlsCfg
	return defaultTransport
}

// newBaseTransport returns the base transport: the user supplied one (with TLS
// settings applied when supported) or a default transport with TLS config.
func newBaseTransport(opts ClientOptions, log *slog.Logger) http.RoundTripper {
	if opts.Transport == nil {
		// No custom transport, create a default one with TLS config
		return newDefaultTransport(opts, log)
	}
	// User provided a custom transport, use it as the base.
	// Try to set TLS config on the base transport if it supports it
	// A transport which can not take TLS settings (e.g. a test round tripper)
	// is expected and not logged: it brings its own.
	if err := setTLSConfig(opts.Transport, opts.InsecureSkipVerify); err != nil && !errors.Is(err, errTLSConfigUnsupported) {
		log.Debug("Could not set TLS config on custom transport", "err", err)
	}
	return opts.Transport
}

// loadKeyringToken replaces the static token in auth with the one stored in the
// system keyring, if present.
func loadKeyringToken(auth *authentication.AuthOptions, targetBaseURL *url.URL, log *slog.Logger) {
	tok, err := keyring.Get(keyringName(targetBaseURL, auth.Tenant), auth.Username)
	if err != nil {
		log.Warn("Failed to load token from keyring", "err", err)
		return
	}
	if tok != "" {
		log.Warn("loading token from keyring")
		auth.Token = tok
	}
}

// initServices creates all of the API services.
func (c *Client) initServices() {
	c.AuditRecords = servicefactory.New[*auditrecords.Service](&c.common)
	c.TrustedCertificates = servicefactory.New[*trustedcertificates.Service](&c.common)
	c.Binaries = servicefactory.New[*binaries.Service](&c.common)
	c.Identity = servicefactory.New[*identity.Service](&c.common)
	c.ManagedObjects = servicefactory.New[*managedobjects.Service](&c.common)

	// Services that use device resolver must be initialised after ManagedObjects
	c.Alarms = servicefactory.New1[*alarms.Service](&c.common, c.ManagedObjects)
	c.Measurements = servicefactory.New1[*measurements.Service](&c.common, c.ManagedObjects)
	c.Operations = servicefactory.New1[*operations.Service](&c.common, c.ManagedObjects)
	c.BulkOperations = servicefactory.New[*bulkoperations.Service](&c.common)
	c.Events = servicefactory.New1[*events.Service](&c.common, c.ManagedObjects)

	c.Agents = servicefactory.New[*agents.Service](&c.common)
	c.DataBroker = servicefactory.New[*databroker.Service](&c.common)
	c.DataHub = servicefactory.New[*datahub.Service](&c.common)
	c.DataPreparation = servicefactory.New[*dataprep.Service](&c.common)
	c.DeploymentManager = servicefactory.New[*deploymentmanager.Service](&c.common)
	c.DigitalTwin = servicefactory.New1[*dtm.Service](&c.common, c.ManagedObjects)
	c.Devices = servicefactory.New1[*devices.Service](&c.common, c.ManagedObjects)
	c.DeviceGroups = servicefactory.New[*devicegroups.Service](&c.common)
	c.DeviceProfiles = servicefactory.New[*deviceprofiles.Service](&c.common)
	c.Applications = servicefactory.New[*applications.Service](&c.common)
	c.Microservices = servicefactory.New1[*microservices.Service](&c.common, c.Applications)
	c.Repository = servicefactory.New[*repository.Service](&c.common)
	c.UIPlugins = servicefactory.New[*plugins.Service](&c.common)
	c.UIApplicationPlugins = servicefactory.New[*applicationplugins.Service](&c.common)
	c.Notification2 = servicefactory.New1[*notification2.Service](&c.common, c.ManagedObjects)
	c.RemoteAccess = servicefactory.New1[*remoteaccess.Service](&c.common, c.ManagedObjects)
	c.RetentionRules = servicefactory.New[*retentionrules.Service](&c.common)
	c.SmartGroups = servicefactory.New[*smartgroups.Service](&c.common)
	c.SmartRestTemplates = servicefactory.New[*smartresttemplates.Service](&c.common)
	c.Users = servicefactory.New1[*users.Service](&c.common, c.ManagedObjects)
	userResolver := membership.Resolvers{User: membership.FromResolveID(c.Users.ResolveID)}
	c.UserGroups = servicefactory.New1[*usergroups.Service](&c.common, userResolver)
	c.UserRoles = servicefactory.New1[*userroles.Service](&c.common, membership.Resolvers{
		User:  userResolver.User,
		Group: membership.FromResolveID(c.UserGroups.ResolveID),
	})
	c.Tenants = servicefactory.New[*tenants.Service](&c.common)
	c.Features = servicefactory.New[*features.Service](&c.common)
	c.LoginOptions = servicefactory.New[*loginoptions.Service](&c.common)
}

// buildTokenSource determines the token source for auth.
// Priority: explicit TokenSource > credential-backed automatic source. A static
// token needs none, and DisableAutoLogin allows no automatic source. A given
// token is the first token of the automatic source, so the password or the
// certificate is only used when it has expired or was refused. Creating the source does no I/O: the token is requested on
// first use. The source exists whatever the AuthType is, so a request which asks
// for a bearer token (TryRequest.WithAuthType) can use it on a client whose
// AuthType is Basic.
func (c *Client) buildTokenSource(auth authentication.AuthOptions) authentication.TokenSource {
	if auth.TokenSource != nil {
		return auth.TokenSource
	}
	if auth.DisableAutoLogin {
		return nil
	}
	if auth.Username != "" || (auth.Certificate != "" && auth.CertificateKey != "") {
		source := c.newInternalTokenSource()
		if auth.Token != "" {
			source.Seed(givenTokenValue(auth.Token))
		}
		return source
	}
	return nil
}

// currentTokenSource returns the active token source, which SetAuth replaces.
func (c *Client) currentTokenSource() authentication.TokenSource {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	return c.tokenSource
}

// authType is the client-level authentication type (see effectiveAuthType).
func (c *Client) authType() authentication.AuthType {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	return effectiveAuthType(c.Auth())
}

// ErrInvalidBaseURL is returned by [NewClient] when ClientOptions.BaseURL is
// missing or not a valid URL with a host. Match it with errors.Is.
var ErrInvalidBaseURL = errors.New("invalid base URL")

// parseBaseURL normalises and parses a base URL (see FormatBaseURL) and checks
// that it has a host.
func parseBaseURL(v string) (*url.URL, error) {
	if strings.TrimSpace(v) == "" {
		return nil, fmt.Errorf("%w: the base URL (ClientOptions.BaseURL or C8Y_HOST) is empty", ErrInvalidBaseURL)
	}
	u, err := url.Parse(FormatBaseURL(v))
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", ErrInvalidBaseURL, v, err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("%w %q: no host", ErrInvalidBaseURL, v)
	}
	return u, nil
}

// NewClient returns a new Cumulocity API client. It returns an error, and never
// panics, when opts.BaseURL is empty or not a valid URL (see
// [ErrInvalidBaseURL]).
//
// NewClient sends no request and starts no goroutine, so it is safe to call
// without a server. The token is requested on the first request (or by
// [Client.Login]) and, when opts.Auth has no tenant, the tenant is looked up
// (GET /tenant/currentTenant) on the first request whose path needs {tenantId},
// or by [Client.ResolveTenant]. Call [Client.Close] when the client is no longer
// needed.
func NewClient(opts ClientOptions) (*Client, error) {
	targetBaseURL, err := parseBaseURL(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	rclient := newRestyClient(opts, targetBaseURL)

	// Transport chain: DryRunTransport (answers dry-run and mock requests) ->
	// user middleware -> base transport.
	baseTransport := newBaseTransport(opts, logger)
	dryRunTransport := &DryRunTransport{
		Transport: chainMiddleware(baseTransport, opts.Middleware),
		Logger:    opts.Logger,
	}
	rclient.SetTransport(dryRunTransport)

	if opts.UseKeyRing {
		loadKeyringToken(&opts.Auth, targetBaseURL, logger)
	}

	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent()
	}
	rclient.AddRequestMiddleware(middlewareAddUserAgent(defaultApplication, userAgent))
	rclient.AddRequestMiddleware(middlewareAddHost("domain"))
	rclient.AddRequestMiddleware(middlewareRemoveEmptyTenantID())

	c := &Client{
		logger:          opts.Logger,
		websocket:       opts.Websocket,
		httpClient:      rclient,
		dryRunTransport: dryRunTransport,
		baseTransport:   baseTransport,
		ownsTransport:   opts.Transport == nil,
		middleware:      append([]Middleware(nil), opts.Middleware...),
		baseURL:         targetBaseURL,
		userAgent:       userAgent,
		auth:            opts.Auth,

		retryNonIdempotent: opts.Retry != nil && opts.Retry.RetryNonIdempotent,
		retryDial:          opts.Retry != nil && opts.Retry.Count > 0,
		retryAfterMax:      retryAfterMax(opts.Retry),
		retryDelay:         newRetryDelay(opts.Retry),

		useKeyRing: opts.UseKeyRing,
	}
	c.debugEnabled.Store(opts.Debug)
	c.showSensitive.Store(opts.ShowSensitive)
	c.contextTokenExchange.Store(opts.ContextTokenExchange)
	c.contextCertificateSource = opts.ContextCertificateSource
	c.common.Client = rclient
	c.common.MTLSPort = opts.MTLSPort
	c.common.NameLookup = opts.NameLookup
	c.common.Logger = opts.Logger
	c.common.CertChainHeader = buildCertChainHeader(opts.Auth)
	c.common.Realtime = c.Realtime
	c.common.Tenant = c.tenantOf
	c.common.Connector = c
	c.initServices()

	c.registerMiddleware()

	c.tokenSource = c.buildTokenSource(opts.Auth)
	c.givenToken = opts.Auth.Token
	c.refreshAuth()

	return c, nil
}

// ResolveTenant looks up the tenant of the current credentials via
// GET /tenant/currentTenant and stores it as the client's tenant (used for the
// {tenantId} path parameter). The client does this by itself on the first request
// whose path needs {tenantId} when no tenant is known; call ResolveTenant to do
// it earlier, with your own context.
func (c *Client) ResolveTenant(ctx context.Context) error {
	result := c.Tenants.Current.Get(ctx, currenttenant.GetOptions{})
	if result.Err != nil {
		return result.Err
	}
	if id := result.Data.Name(); id != "" {
		c.modifyAuth(func(a *authentication.AuthOptions) { a.Tenant = id })
	}
	return nil
}

// registerMiddleware adds the authentication, token renewal and debug logging
// middleware to the REST client.
func (c *Client) registerMiddleware() error {
	// tokenSourceMiddleware injects per-request auth from the active token source.
	// It runs before the global resty auth and overrides it, so callers always get
	// a fresh (non-expired) token without touching global client state.
	// Registered before it: the client's AuthType decides whether it runs.
	c.httpClient.AddRequestMiddleware(middlewareAuthType(c))
	c.httpClient.AddRequestMiddleware(tokenSourceMiddleware(c.currentTokenSource))
	c.httpClient.AddResponseMiddleware(dropRejectedGivenToken(c))
	c.httpClient.AddRetryConditions(tokenRenewalRetry(c))
	c.registerRetryDelay()

	// Apply per-request credentials carried in the context (see WithAuth /
	// WithServiceUser). Registered after the token source middleware so that
	// context credentials always take priority over client-level credentials.
	c.httpClient.AddRequestMiddleware(middlewareContextAuthorization(c))

	// Look up the tenant for a {tenantId} path when none is known. After the
	// middleware above, which set the tenant of the context credentials.
	c.httpClient.AddRequestMiddleware(middlewareClientTenant(c))

	// Register a pre-prepare request middleware to capture multipart field content
	// for debug logging. It must run before PrepareRequestMiddleware (which starts
	// the streaming goroutine), so AddRequestMiddleware is used — it inserts before
	// the last slot, which is always PrepareRequestMiddleware.
	c.httpClient.AddRequestMiddleware(func(rc *resty.Client, req *resty.Request) error {
		if !c.debugEnabled.Load() {
			return nil
		}
		captureMultipartFields(req)
		return nil
	})

	// Register a single debug middleware that reads the runtime debugEnabled flag.
	// This avoids the problem of middleware accumulating each time SetDebug is called.
	c.httpClient.AddResponseMiddleware(func(rc *resty.Client, resp *resty.Response) error {
		if !c.debugEnabled.Load() {
			return nil
		}
		return debugLogMiddleware(c.debugLogger(), !c.showSensitive.Load())(rc, resp)
	})
	return nil
}

// SetBaseURL changes the base URL which the client sends its requests to. The
// value is cleaned up (a scheme is added when missing and a trailing slash is
// added); it returns an error when the value is not a valid URL.
//
// To configure a new client, set ClientOptions.BaseURL instead. SetBaseURL is
// for a client which already exists, for example in a test which points it at a
// local server.
func (c *Client) SetBaseURL(v string) error {
	fmtURL := FormatBaseURL(v)
	targetBaseURL, err := url.Parse(fmtURL)
	if err != nil {
		return err
	}
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	c.baseURL = targetBaseURL
	return nil
}

// BaseURL returns the base URL of the client, with a trailing slash. The
// returned URL is a copy: change the base URL of the client with SetBaseURL.
func (c *Client) BaseURL() *url.URL {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	if c.baseURL == nil {
		return nil
	}
	u := *c.baseURL
	return &u
}

// Auth returns a copy of the credentials of the client. Change them with
// SetAuth or SetToken.
func (c *Client) Auth() authentication.AuthOptions {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.auth
}

// UserAgent returns the User-Agent header the client sends: ClientOptions.UserAgent,
// or the default "go-c8y/<module version> (<go version>; <os>/<arch>)" when it
// is empty.
func (c *Client) UserAgent() string {
	return c.userAgent
}

// modifyAuth changes the credentials of the client under the state lock.
func (c *Client) modifyAuth(fn func(a *authentication.AuthOptions)) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	fn(&c.auth)
}

// SetAuth replaces the credentials of the client. Nothing of the previous
// credentials is kept: a token, username and password, or token source that opt
// does not contain is no longer used, so switching from a bearer token to Basic
// auth (or the other way) sends only the new credentials. A token source is
// created for opt as NewClient does (no request is made until the first one).
// opt.AuthType applies to every request from now on.
func (c *Client) SetAuth(opt authentication.AuthOptions) {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	c.stateMu.Lock()
	c.auth = opt
	c.stateMu.Unlock()
	c.tokenSource = c.buildTokenSource(opt)
	c.givenToken = opt.Token
	c.updateClientAuth()
}

// refreshAuth applies the credentials of the client to the HTTP client after the client itself changed
// it (e.g. a token came back from a login). Unlike SetAuth it keeps the token
// source.
func (c *Client) refreshAuth() {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	c.updateClientAuth()
}

// useToken makes token the credential of the client, as the result of a login
// flow, and changes nothing else in Auth (username, tenant, AuthType, ... stay).
// The token source is dropped, because it would override the token on each
// request; SetAuth restores one.
func (c *Client) useToken(token string) {
	c.clientMu.Lock()
	c.tokenSource = nil
	c.givenToken = ""
	c.clientMu.Unlock()
	c.setToken(token)
	c.refreshAuth()
}

func (c *Client) updateClientAuth() {
	setAuth(c.httpClient, c.Auth())
}

// SetToken sets the bearer token which the client sends with its requests. It
// is used before a username and password, as a token in [NewClient] is. When
// the client uses the system keyring, the token is saved there too. Pass an
// empty string to clear it.
func (c *Client) SetToken(v string) {
	c.setToken(v)

	c.clientMu.Lock()
	c.givenToken = v
	source := c.tokenSource
	c.updateClientAuth()
	c.clientMu.Unlock()

	// Outside clientMu: a source which is signing in holds its own lock and
	// its login request takes clientMu.
	if cached, ok := source.(*authentication.CachedTokenSource); ok && c.Auth().TokenSource == nil {
		if v == "" {
			cached.Invalidate()
		} else {
			cached.Seed(givenTokenValue(v))
		}
	}
}

// setToken stores the token and saves it in the keyring.
func (c *Client) setToken(v string) {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	c.modifyAuth(func(a *authentication.AuthOptions) { a.Token = v })
	if v != "" {
		if c.useKeyRing {
			c.Logger().Warn("Trying to save token to keyring")
			auth := c.Auth()
			if err := keyring.Set(keyringName(c.BaseURL(), auth.Tenant), auth.Username, auth.Token); err != nil {
				c.Logger().Warn("Failed to save token")
			} else {
				c.Logger().Warn("Saved token in keyring")
			}
		}
	}
}

// SetDebug enables or disables custom debug mode with sensitive header redaction.
// It is a switch for a client which already exists (an example or a test); to
// configure a new client, use ClientOptions.Logger and ClientOptions.Middleware.
// This is the safe debug mode that automatically redacts Authorization, Cookie, and other
// sensitive headers before logging.
//
// For debugging authorization issues where you need to see unredacted headers, use
// SetDebugWithAuth instead (but only in local/dev environments).
//
// Example:
//
//	client.SetDebug(true)  // Enable debug with redacted sensitive headers
//	client.SetDebug(false) // Disable debug mode
func (c *Client) SetDebug(enable bool) {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()

	c.debugEnabled.Store(enable)
	c.showSensitive.Store(false)
}

// SetDebugWithAuth enables debug mode and shows full Authorization headers (unredacted).
// This is useful for local debugging of authentication issues but should NOT be used in production
// as it will expose credentials in logs.
//
// Uses custom middleware to log raw HTTP request/response without header sanitization.
//
// Example:
//
//	client.SetDebugWithAuth(true)  // Shows full auth headers
//	client.SetDebugWithAuth(false) // Disable debug mode
func (c *Client) SetDebugWithAuth(enable bool) {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()

	c.debugEnabled.Store(enable)
	c.showSensitive.Store(enable)
	if enable {
		c.Logger().Warn("⚠️  Debug mode enabled with UNREDACTED auth headers - credentials will be visible in logs!")
	}
}

// formatBinaryBody returns a human-readable representation of a binary body for
// debug output. It never reads from a stream so it cannot affect the request.
//
// Encoding rules:
//   - application/pkcs10, application/pkcs7*, application/x-pem-file: base64
//     (these are DER/PEM formats — base64 is the conventional representation)
//   - everything else: hex dump capped at hexDumpMax bytes
func formatBinaryBody(contentType string, data []byte) string {
	const (
		// Bodies larger than this are not decoded at all — just report the size.
		decodeMax = 64 * 1024 // 64 KB
		// Maximum bytes to show in the output.
		previewMax = 1024
	)
	if len(data) > decodeMax {
		return fmt.Sprintf("***** BINARY CONTENT (%d bytes, too large to display) *****", len(data))
	}

	// Sniff the actual content rather than trusting the declared Content-Type.
	// This catches cases like certificate data declared as application/octet-stream,
	// or CSV files sent without a Content-Type, etc.
	sniffed := http.DetectContentType(data)
	if isTextContent(sniffed) {
		preview := data
		truncated := ""
		if len(preview) > previewMax {
			preview = preview[:previewMax]
			truncated = fmt.Sprintf("\n... (%d bytes total, showing first %d)", len(data), previewMax)
		}
		return fmt.Sprintf("%s%s", preview, truncated)
	}

	// Genuinely binary: use base64 for certificate types (conventional format),
	// hex dump for everything else.
	ct := strings.ToLower(contentType)
	preview := data
	truncated := ""
	if len(preview) > previewMax {
		preview = preview[:previewMax]
		truncated = fmt.Sprintf("\n... (%d bytes total, showing first %d)", len(data), previewMax)
	}
	if strings.Contains(ct, "pkcs") || strings.Contains(ct, "x-pem-file") {
		encoded := base64.StdEncoding.EncodeToString(preview)
		return fmt.Sprintf("(base64, %d bytes)\n%s%s", len(data), encoded, truncated)
	}
	return fmt.Sprintf("(hex, %d bytes)\n%s%s", len(data), hex.Dump(preview), truncated)
}

// clientTLSCerts returns the client certificates configured on the resty client's
// transport, if any. These are the certificates presented during mTLS handshakes.
// Duplicates (same leaf certificate bytes) are removed.
func clientTLSCerts(client *resty.Client) []tls.Certificate {
	var tlsCfg *tls.Config
	switch t := client.Transport().(type) {
	case *DryRunTransport:
		tlsCfg = t.TLSClientConfig()
	case *http.Transport:
		tlsCfg = t.TLSClientConfig
	case interface{ TLSClientConfig() *tls.Config }:
		tlsCfg = t.TLSClientConfig()
	}
	if tlsCfg == nil {
		return nil
	}
	// Deduplicate by leaf certificate bytes so the same cert isn't printed twice
	// (can happen when the cert is registered in multiple places in the TLS config).
	seen := make(map[string]struct{}, len(tlsCfg.Certificates))
	unique := make([]tls.Certificate, 0, len(tlsCfg.Certificates))
	for _, cert := range tlsCfg.Certificates {
		if len(cert.Certificate) == 0 {
			continue
		}
		key := string(cert.Certificate[0])
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, cert)
	}
	return unique
}

// multipartCaptureKey is used as a context key to store pre-captured multipart
// field content so the response debug middleware can display meaningful previews.
type multipartCaptureKey struct{}

type multipartPartCapture struct {
	Name        string
	FileName    string // file name or path
	ContentType string
	FileSize    int64  // only if explicitly set by the caller
	Peeked      []byte // up to multipartPreviewBytes
	TotalRead   int64  // bytes actually read from the Reader during peek
	Truncated   bool
	IsField     bool
	Values      []string
}

const multipartPreviewBytes = 1024

// captureMultipartFields runs as a request middleware BEFORE PrepareRequestMiddleware.
// It peeks at each multipartField Reader (up to multipartPreviewBytes), reassembles
// the reader via io.MultiReader so the original content still flows to the server,
// and stores the captures in the request context for the response debug middleware.
func captureMultipartFields(req *resty.Request) {
	reqVal := reflect.ValueOf(req).Elem()
	mfField := reqVal.FieldByName("multipartFields")
	if !mfField.IsValid() || !mfField.CanAddr() || mfField.IsNil() {
		return
	}
	actualSlice := reflect.NewAt(mfField.Type(), unsafe.Pointer(mfField.UnsafeAddr())).Elem()
	if actualSlice.Len() == 0 {
		return
	}

	captures := make([]multipartPartCapture, 0, actualSlice.Len())
	for i := 0; i < actualSlice.Len(); i++ {
		elem := actualSlice.Index(i)
		if elem.IsNil() {
			continue
		}
		mf := elem.Elem() // MultipartField value, addressable via pointer

		name := mf.FieldByName("Name").String()
		valuesField := mf.FieldByName("Values")
		if valuesField.IsValid() && valuesField.Len() > 0 {
			vals := make([]string, valuesField.Len())
			for j := range vals {
				vals[j] = valuesField.Index(j).String()
			}
			captures = append(captures, multipartPartCapture{Name: name, IsField: true, Values: vals})
			continue
		}

		fileName := mf.FieldByName("FileName").String()
		filePath := mf.FieldByName("FilePath").String()
		contentType := mf.FieldByName("ContentType").String()
		fileSize := mf.FieldByName("FileSize").Int()
		displayName := fileName
		if displayName == "" {
			displayName = filePath
		}

		readerField := mf.FieldByName("Reader")
		if !readerField.IsValid() || readerField.IsNil() {
			captures = append(captures, multipartPartCapture{
				Name: name, FileName: displayName,
				ContentType: contentType, FileSize: fileSize,
			})
			continue
		}

		origReader := readerField.Interface().(io.Reader)
		// A reader which can seek is put back where it was, so it can still be
		// sent again on a retry (a reassembled reader cannot seek).
		seeker, canSeek := origReader.(io.Seeker)
		var startPos int64
		if canSeek {
			var err error
			if startPos, err = seeker.Seek(0, io.SeekCurrent); err != nil {
				canSeek = false
			}
		}
		peek := make([]byte, multipartPreviewBytes)
		n, _ := io.ReadFull(origReader, peek)
		peek = peek[:n]
		truncated := n == multipartPreviewBytes

		if canSeek {
			if _, err := seeker.Seek(startPos, io.SeekStart); err != nil {
				canSeek = false
			}
		}
		if !canSeek {
			// Reassemble: peek bytes + rest of original reader, so the full content
			// still flows to the server unchanged.
			reassembled := io.MultiReader(bytes.NewReader(peek), origReader)
			settable := reflect.NewAt(readerField.Type(), unsafe.Pointer(readerField.UnsafeAddr())).Elem()
			settable.Set(reflect.ValueOf(reassembled))
		}

		captures = append(captures, multipartPartCapture{
			Name:        name,
			FileName:    displayName,
			ContentType: contentType,
			FileSize:    fileSize,
			Peeked:      peek,
			TotalRead:   int64(n),
			Truncated:   truncated,
		})
	}

	if len(captures) > 0 {
		req.SetContext(context.WithValue(req.Context(), multipartCaptureKey{}, captures))
	}
}

// describeMultipartCaptures formats the multipart body for debug output, using
// the pre-captured content from captureMultipartFields where available.
func describeMultipartCaptures(restyReq *resty.Request) string {
	var sb strings.Builder

	size := ""
	if restyReq.RawRequest != nil {
		size = restyReq.RawRequest.Header.Get("Content-Length")
	}
	if size != "" {
		fmt.Fprintf(&sb, "***** MULTIPART/FORM-DATA (Content-Length: %s) *****\n", size)
	} else {
		fmt.Fprintf(&sb, "***** MULTIPART/FORM-DATA *****\n")
	}

	// FormData holds plain fields set via SetMultipartFormData.
	for k, vs := range restyReq.FormData {
		for _, v := range vs {
			fmt.Fprintf(&sb, "  [field] %s = %s\n", k, v)
		}
	}

	captures, _ := restyReq.Context().Value(multipartCaptureKey{}).([]multipartPartCapture)
	for _, c := range captures {
		if c.IsField {
			for _, v := range c.Values {
				fmt.Fprintf(&sb, "  [field] %s = %s\n", c.Name, v)
			}
			continue
		}
		ct := c.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		if c.FileSize > 0 {
			fmt.Fprintf(&sb, "  [part] name=%q filename=%q content-type=%s size=%d\n", c.Name, c.FileName, ct, c.FileSize)
		} else {
			fmt.Fprintf(&sb, "  [part] name=%q filename=%q content-type=%s\n", c.Name, c.FileName, ct)
		}
		if len(c.Peeked) > 0 {
			// Sniff real content type when the declared one is generic; this catches
			// CSV/TSV files sent as application/octet-stream.
			displayCT := ct
			if ct == "" || ct == "application/octet-stream" {
				displayCT = http.DetectContentType(c.Peeked)
			}
			if isTextContent(displayCT) {
				fmt.Fprintf(&sb, "%s", c.Peeked)
				if c.Truncated {
					fmt.Fprintf(&sb, "\n    ... (truncated at %d bytes)", multipartPreviewBytes)
				}
			} else {
				fmt.Fprintf(&sb, "%s", formatBinaryBody(ct, c.Peeked))
				if c.Truncated {
					fmt.Fprintf(&sb, "\n    ... (truncated at %d bytes)", multipartPreviewBytes)
				}
			}
			fmt.Fprintln(&sb)
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// describeMultipartBody reads a multipart body and returns a human-readable
// summary of its parts. contentType must include the boundary parameter.
func describeMultipartBody(r io.Reader, contentType string) (string, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
		return "", fmt.Errorf("not multipart: %w", err)
	}
	boundary, ok := params["boundary"]
	if !ok {
		return "", fmt.Errorf("no boundary in Content-Type")
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "***** MULTIPART/FORM-DATA *****\n")
	mr := multipart.NewReader(r, boundary)
	const maxPartPreview = 512
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		dispName := part.FormName()
		fileName := part.FileName()
		partCT := part.Header.Get("Content-Type")
		if partCT == "" {
			partCT = "text/plain"
		}

		body, readErr := io.ReadAll(io.LimitReader(part, int64(maxPartPreview)+1))
		truncated := readErr == nil && len(body) > maxPartPreview
		if truncated {
			body = body[:maxPartPreview]
		}

		if fileName != "" {
			fmt.Fprintf(&sb, "  [part] name=%q filename=%q content-type=%s size=%d", dispName, fileName, partCT, len(body))
			if truncated {
				fmt.Fprintf(&sb, "+ (truncated)")
			}
			fmt.Fprintln(&sb)
		} else {
			value := string(body)
			if truncated {
				value += "… (truncated)"
			}
			fmt.Fprintf(&sb, "  [field] %s = %s\n", dispName, value)
		}
		part.Close()
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// isTextContent checks if a content type is text-based (safe to log)
func isTextContent(contentType string) bool {
	contentType = strings.ToLower(contentType)
	textTypes := []string{
		"text/",
		"application/json",
		"+json", // Vendor-specific JSON types like application/vnd.*+json
		"application/xml",
		"+xml",
		"application/x-www-form-urlencoded",
	}
	for _, textType := range textTypes {
		if strings.Contains(contentType, textType) {
			return true
		}
	}
	return false
}

// composeHeaders formats HTTP headers in Resty's debug output style
func composeHeaders(headers http.Header) string {
	if len(headers) == 0 {
		return ""
	}
	var result strings.Builder
	for key, values := range headers {
		for _, value := range values {
			result.WriteString("   ")
			result.WriteString(key)
			result.WriteString(": ")
			result.WriteString(value)
			result.WriteString("\n")
		}
	}
	// Remove trailing newline
	s := result.String()
	if len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

// sanitiseHeaders returns a clone of headers with sensitive values redacted.
// Sensitive headers include Authorization, Cookie, Set-Cookie, and X-Auth-Token.
func sanitiseHeaders(headers http.Header) http.Header {
	if len(headers) == 0 {
		return headers
	}

	sensitiveHeaders := []string{
		"Authorization",
		"Cookie",
		"Set-Cookie",
		"X-Auth-Token",
		"X-Api-Key",
		"Proxy-Authorization",
	}

	// Clone headers
	sanitised := make(http.Header, len(headers))
	for key, values := range headers {
		sanitised[key] = make([]string, len(values))
		copy(sanitised[key], values)
	}

	// Redact sensitive headers
	for _, key := range sensitiveHeaders {
		if _, exists := sanitised[key]; exists {
			sanitised[key] = []string{"********************"}
		}
	}

	return sanitised
}

// Login signs in with the credentials of the client (a client certificate, or a
// username and password), returns the token which the platform issued and uses
// it for later requests. It returns an empty token and no error when the client
// has no credentials to sign in with.
func (c *Client) Login(ctx context.Context) (token string, err error) {
	if len(c.Auth().Certificate) > 0 && len(c.Auth().CertificateKey) > 0 {
		// Client certificate (HTTPS exchange or mTLS, see AuthOptions.CertificateTransport)
		token, _, err = c.certificateLogin(ctx, nil)
	} else if len(c.Auth().Username) > 0 && len(c.Auth().Password) > 0 {
		// Internal SSO
		token, err = c.loginInternalSSO(ctx)
	} else {
		// No login necessary
		return
	}
	if err != nil {
		return
	}
	c.Logger().Debug("Updating client token")
	c.seedTokenSource(token)
	return
}

// SMSChallenge is passed to the LoginOptions.SMSCode callback when Cumulocity
// signals that an SMS PIN has been sent to the user (a 401 whose error message
// matches "pin.*generated").
type SMSChallenge struct {
	// Message is the lower-cased error message from the 401 response.
	Message string
}

// PasswordChangeChallenge is passed to the LoginOptions.PasswordChange callback
// when Cumulocity forces the user to set a new password at login time (a 401
// with a non-empty "passwordresettoken" response header).
type PasswordChangeChallenge struct {
	// Token is the one-time reset token from the "passwordresettoken" header.
	// It must be forwarded as-is when calling the password-reset API.
	Token string
	// Email is the pre-populated value from c.Auth().Username. It is provided as
	// a hint only — the username is not always the user's email address, so the
	// callback should confirm or prompt for the actual email before using it.
	Email string
	// Message is the lower-cased error message from the 401 response.
	Message string
}

// LoginOptions configures optional behaviour for LoginWithOptions.
type LoginOptions struct {
	// Method enforces a specific login flow. LoginWithOptions fails immediately
	// if the method requires credentials that are not set, or if the tenant has
	// no external OAuth2 provider (for SSO-based methods).
	// Mutually exclusive with Preference — set one or neither.
	Method authentication.LoginMethod

	// Preference is an ordered list of login flows to try. Each method is
	// evaluated for local availability (credentials present, etc.); the first
	// that is satisfied is attempted. SSO-based methods (device flow, browser
	// flow) are silently skipped when the tenant has no external provider.
	// When both Method and Preference are unset, the default behaviour is
	// preserved: OAUTH2_INTERNAL is attempted with full TFA callback support.
	Preference []authentication.LoginMethod

	// BrowserFlow configures the SSO Authorization Code flow. Used when
	// LoginMethodOAuth2BrowserFlow is selected via Method or Preference.
	// When nil, sane defaults are applied (listen on localhost:5001, open
	// the system browser).
	BrowserFlow *BrowserFlowOptions

	// DeviceFlow configures the SSO Device Authorization flow. Used when
	// LoginMethodOAuth2DeviceFlow is selected via Method or Preference.
	// When nil, OAuth2 endpoints are auto-discovered and the code is printed
	// to stderr.
	DeviceFlow *DeviceFlowOptions

	// TOTPSecret is a base32-encoded TOTP secret used to generate codes
	// automatically via RFC 6238 (HMAC-SHA1, 30-second window). When set,
	// TOTPCode is ignored for code generation and the code is computed from
	// this secret instead.
	//
	// WARNING: this is intended for machine/automation scenarios only.
	// Storing a TOTP secret alongside credentials eliminates the second-factor
	// security benefit and is NOT recommended for interactive users.
	TOTPSecret string

	// TOTPCode is called whenever the login flow needs a TOTP code: either
	// during a first-time enrollment verification or a normal login challenge.
	// Ignored when TOTPSecret is set. If nil and TOTPSecret is not set, the
	// flow will return an error when a code is required.
	TOTPCode totp.TOTPCodeFunc

	// QRCode is called with the otpauth:// URL and the raw TOTP secret when a
	// new TOTP secret is generated, so the caller can render a QR code in the
	// terminal or UI, or display the secret for manual entry.
	// If nil, the URL is silently skipped.
	QRCode func(otpauthURL string, secret string)

	// SMSCode is called when the server issues an SMS PIN challenge (a 401
	// whose message matches "pin.*generated"). The function should prompt the
	// user for the PIN received via SMS and return it.
	// If nil, an SMS challenge surfaces as an error.
	SMSCode func(ctx context.Context, challenge SMSChallenge) (string, error)

	// PasswordChange is called when the server forces a password change at
	// login time (a 401 with a non-empty "passwordresettoken" response header).
	// The function should prompt the user for their email and new password and
	// return both. challenge.Email is pre-populated with the login username as a
	// hint, but it may not be the user's actual email address.
	// If nil, a forced-password-change challenge surfaces as an error.
	PasswordChange func(ctx context.Context, challenge PasswordChangeChallenge) (email string, newPassword string, err error)

	// CredentialPrompt is called when a method that requires credentials is
	// about to be attempted but those credentials are missing from the client's
	// auth state. The callback receives the method being attempted and a
	// pointer to the auth options so it can fill in whatever is missing:
	//
	//   BASIC / OAUTH2_INTERNAL  →  auth.Username, auth.Password
	//   CERTIFICATE              →  auth.Certificate, auth.CertificateKey
	//
	// The updated values are applied to the client before the login attempt
	// proceeds. If the callback returns a non-nil error, the login fails with
	// that error. If nil and credentials are still missing, the method fails
	// with its usual credential-absent error.
	//
	// In Preference mode, returning a non-nil error from CredentialPrompt
	// surfaces immediately rather than moving to the next preference.
	CredentialPrompt func(ctx context.Context, method authentication.LoginMethod, auth *authentication.AuthOptions) error

	// OnSuccess is called after a successful login with the method that was
	// actually used. Useful when Preference is set and the caller wants to
	// know which method in the list won. When neither Method nor Preference
	// is set the reported method is LoginMethodOAuth2Internal.
	// If nil, the callback is skipped.
	OnSuccess func(method authentication.LoginMethod)
}

// LoginWithOptions performs a Cumulocity login using the flow specified by
// opts.Method or opts.Preference. When neither is set the behaviour is
// identical to the pre-preference behaviour: OAUTH2_INTERNAL is attempted
// with full TFA and forced-password-change callback support.
//
// Method vs. Preference:
//
//   - Method (strict): exactly one flow is attempted; login fails immediately
//     if the required credentials are absent or the tenant has no external
//     OAuth2 provider.
//   - Preference (soft): methods are tried in order; a method is skipped
//     when its local prerequisites are not met (username/password absent,
//     certificate files missing), or when the tenant has no external OAuth2
//     provider for SSO flows. Returns ErrNoLoginMethodAvailable if every
//     method in the list is skipped.
//
// On success the client's auth state is updated so that subsequent API calls
// use the obtained token or credential type.
func (c *Client) LoginWithOptions(ctx context.Context, opts LoginOptions) (token string, err error) {
	// Legacy / default path: no explicit method requested.
	if opts.Method == "" && len(opts.Preference) == 0 {
		token, err = c.loginInternalSSOWithTFA(ctx, opts)
		if err == nil && opts.OnSuccess != nil {
			opts.OnSuccess(authentication.LoginMethodOAuth2Internal)
		}
		return
	}

	strict := opts.Method != ""
	methods := opts.Preference
	if strict {
		methods = []authentication.LoginMethod{opts.Method}
	}

	for _, m := range methods {
		// In preference mode, skip methods whose local prerequisites are absent.
		// Exception: if a CredentialPrompt is registered, don't skip credential-
		// based methods just because credentials are currently absent —
		// loginWithMethod will call the prompt to fill them in.
		if !strict && !c.isLoginMethodAvailable(m) {
			isCredentialMethod := m == authentication.LoginMethodBasic ||
				m == authentication.LoginMethodOAuth2Internal ||
				m == authentication.LoginMethodCertificate
			if opts.CredentialPrompt == nil || !isCredentialMethod {
				continue
			}
		}
		token, err = c.loginWithMethod(ctx, m, opts)
		if err == nil {
			if opts.OnSuccess != nil {
				opts.OnSuccess(m)
			}
			return
		}
		// In preference mode, treat "no external provider" as "method
		// unavailable" and continue to the next preference.
		if !strict && errors.Is(err, core.ErrNoAuth2Provider) {
			err = nil
			continue
		}
		// Any other error — surface it (both strict and preference).
		return
	}

	// All preferences were exhausted without a successful login.
	if err == nil {
		err = ErrNoLoginMethodAvailable
	}
	return
}

// isLoginMethodAvailable reports whether the local configuration is sufficient
// to attempt method m, without making any network calls.
func (c *Client) isLoginMethodAvailable(m authentication.LoginMethod) bool {
	switch m {
	case authentication.LoginMethodBasic, authentication.LoginMethodOAuth2Internal:
		return c.Auth().Username != "" && c.Auth().Password != ""
	case authentication.LoginMethodCertificate:
		return c.Auth().Certificate != "" && c.Auth().CertificateKey != ""
	case authentication.LoginMethodOAuth2DeviceFlow, authentication.LoginMethodOAuth2BrowserFlow:
		// SSO availability requires a network call; assume available and let
		// AuthorizeWith* return ErrNoAuth2Provider if the tenant lacks a provider.
		return true
	default:
		return false
	}
}

// loginWithMethod runs the single login flow identified by m.
func (c *Client) loginWithMethod(ctx context.Context, m authentication.LoginMethod, opts LoginOptions) (string, error) {
	// If the method needs credentials and some are missing, give the caller a
	// chance to fill them in interactively before we check.
	if opts.CredentialPrompt != nil {
		needsPrompt := false
		switch m {
		case authentication.LoginMethodBasic, authentication.LoginMethodOAuth2Internal:
			needsPrompt = c.Auth().Username == "" || c.Auth().Password == ""
		case authentication.LoginMethodCertificate:
			needsPrompt = c.Auth().Certificate == "" || c.Auth().CertificateKey == ""
		}
		if needsPrompt {
			auth := c.Auth()
			if err := opts.CredentialPrompt(ctx, m, &auth); err != nil {
				return "", err
			}
			c.SetAuth(auth)
		}
	}

	switch m {
	case authentication.LoginMethodBasic:
		if c.Auth().Username == "" || c.Auth().Password == "" {
			return "", fmt.Errorf("basic auth: username and password are required")
		}
		// Basic auth requires no token exchange; just pin the auth type so
		// the middleware always sends an Authorization: Basic header.
		auth := c.Auth()
		auth.AuthType = []authentication.AuthType{authentication.AuthTypeBasic}
		c.SetAuth(auth)
		return "", nil

	case authentication.LoginMethodOAuth2Internal:
		return c.loginInternalSSOWithTFA(ctx, opts)

	case authentication.LoginMethodCertificate:
		tok, _, err := c.certificateLogin(ctx, &opts)
		if err != nil {
			return "", err
		}
		c.seedTokenSource(tok)
		return tok, nil

	case authentication.LoginMethodOAuth2DeviceFlow:
		d := DeviceFlowOptions{}
		if opts.DeviceFlow != nil {
			d = *opts.DeviceFlow
		}
		accessToken, err := c.AuthorizeWithDeviceFlow(ctx, "", d.AuthEndpoints, d.DisplayFunc)
		if err != nil {
			return "", err
		}
		return accessToken.Token, nil

	case authentication.LoginMethodOAuth2BrowserFlow:
		bOpts := BrowserFlowOptions{}
		if opts.BrowserFlow != nil {
			bOpts = *opts.BrowserFlow
		}
		accessToken, err := c.AuthorizeWithBrowserFlow(ctx, "", bOpts)
		if err != nil {
			return "", err
		}
		return accessToken.Token, nil

	default:
		return "", fmt.Errorf("login: unknown method %q", m)
	}
}

// loginInternalSSOWithTFA performs an OAUTH2_INTERNAL login with full
// TOTP flow, SMS TFA challenges, and forced password-change handling:
//
//  1. Attempts a normal OAI-Secure token request.
//  2. If the server requires TOTP setup:
//     a. Calls GenerateSecret to obtain the TOTP secret.
//     b. Invokes opts.QRCode (if set) with the otpauth:// enrolment URL.
//     c. Calls opts.TOTPCode to get a verification code from the user.
//     d. Verifies the code, then activates TOTP.
//     e. Retries the login with the same code as tfa_code.
//  3. If the server issues a TOTP challenge (already enrolled):
//     a. Calls opts.TOTPCode to get the current TOTP code.
//     b. Retries the login with tfa_code set.
//  4. If the server returns a 401 with a "passwordresettoken" header:
//     a. Calls opts.PasswordChange to get a new password from the user.
//     b. Calls the password-reset API, then re-logs in with the new password.
//  5. If the server returns a 401 with an SMS pin message:
//     a. Calls opts.SMSCode to get the PIN from the user.
//     b. Retries the login with tfa_code set to the SMS PIN.
//  6. On success, stores the token and updates the client auth state.
func (c *Client) loginInternalSSOWithTFA(ctx context.Context, opts LoginOptions) (token string, err error) {
	token, err = c.loginInternalSSO(ctx)
	if err == nil {
		c.seedTokenSource(token)
		return
	}

	if opts.TOTPSecret == "" && opts.TOTPCode == nil && opts.SMSCode == nil && opts.PasswordChange == nil {
		// No handler — surface the error as-is.
		return
	}

	var apiErr *core.Error
	if !errors.As(err, &apiErr) {
		return
	}

	errorMessage := strings.ToLower(apiErr.Error())
	var tfaCode string

	switch {
	case apiErr.StatusCode() == 401 && strings.Contains(errorMessage, "totp setup required"):
		// First-time enrollment: generate secret → show QR → verify → activate.
		secretResult := c.Users.Current.TOTP.GenerateSecret(ctx, totp.GenerateSecretOptions{})
		if secretResult.Err != nil {
			return "", fmt.Errorf("totp: generate secret: %w", secretResult.Err)
		}

		if opts.QRCode != nil {
			rawSecret := secretResult.Data.RawSecret()
			otpauthURL := fmt.Sprintf(
				"otpauth://totp/%s?secret=%s&issuer=%s",
				c.Auth().Username,
				rawSecret,
				c.BaseURL().Host,
			)
			opts.QRCode(otpauthURL, rawSecret)
		}

		tfaCode, err = c.totpCodeFrom(ctx, opts, totp.TOTPChallenge{
			IsSetup: true,
			Message: errorMessage,
		})
		if err != nil {
			return "", fmt.Errorf("totp: code input: %w", err)
		}

		if r := c.Users.Current.TOTP.VerifyCode(ctx, tfaCode, totp.VerifyCodeOptions{}); r.Err != nil {
			return "", fmt.Errorf("totp: verify code: %w", r.Err)
		}
		if r := c.Users.Current.TOTP.SetActivity(ctx, totp.SetActivityOptions{Active: true}); r.Err != nil {
			return "", fmt.Errorf("totp: activate: %w", r.Err)
		}

	case apiErr.StatusCode() == 401 && strings.Contains(errorMessage, "totp"):
		// Ongoing login challenge: user already enrolled, just needs to supply code.
		tfaCode, err = c.totpCodeFrom(ctx, opts, totp.TOTPChallenge{
			IsSetup: false,
			Message: errorMessage,
		})
		if err != nil {
			return "", fmt.Errorf("totp: code input: %w", err)
		}

	case apiErr.StatusCode() == 401 &&
		apiErr.Response != nil &&
		apiErr.Response.Header.Get("passwordresettoken") != "":
		// The server is forcing a password change before allowing login.
		if opts.PasswordChange == nil {
			return
		}
		resetToken := apiErr.Response.Header.Get("passwordresettoken")
		var email, newPassword string
		email, newPassword, err = opts.PasswordChange(ctx, PasswordChangeChallenge{
			Token:   resetToken,
			Email:   c.Auth().Username,
			Message: errorMessage,
		})
		if err != nil {
			return "", fmt.Errorf("password change: %w", err)
		}
		if r := c.Users.ResetPassword(ctx, users.ResetPasswordOptions{
			Tenant:           c.Auth().Tenant,
			Token:            resetToken,
			Email:            email,
			NewPassword:      newPassword,
			PasswordStrength: users.CalculatePasswordStrength(newPassword),
		}); r.Err != nil {
			return "", fmt.Errorf("password change: reset: %w", r.Err)
		}
		c.modifyAuth(func(a *authentication.AuthOptions) { a.Password = newPassword })
		// Re-run the full login flow so that any additional challenges
		// (TOTP, SMS TFA) that follow the password change are handled too.
		token, err = c.LoginWithOptions(ctx, opts)
		if err != nil {
			return "", fmt.Errorf("password change: re-login: %w", err)
		}
		return

	case apiErr.StatusCode() == 401 &&
		strings.Contains(errorMessage, "pin") &&
		strings.Contains(errorMessage, "generated"):
		// The server has sent an SMS PIN to the user's registered phone.
		if opts.SMSCode == nil {
			return
		}
		var smsCode string
		smsCode, err = opts.SMSCode(ctx, SMSChallenge{Message: errorMessage})
		if err != nil {
			return "", fmt.Errorf("sms: code input: %w", err)
		}
		tfaCode = smsCode

	default:
		// Unrelated 401 — surface as-is.
		return
	}

	// Retry login with the TOTP code supplied.
	tok := c.Tenants.LoginTokens.Create(ctx, logintokens.CreateOptions{
		Tenant:    c.Auth().Tenant,
		Username:  c.Auth().Username,
		Password:  c.Auth().Password,
		TFACode:   tfaCode,
		GrantType: logintokens.GrantTypePassword,
	})
	if tok.Err != nil {
		return "", tok.Err
	}
	token = tok.Data.AccessToken()
	c.seedTokenSource(token)
	return
}

// totpCodeFrom resolves a TOTP code for the given challenge using opts.
// If opts.TOTPSecret is set the code is computed automatically via RFC 6238;
// otherwise opts.TOTPCode is invoked interactively.
func (c *Client) totpCodeFrom(ctx context.Context, opts LoginOptions, challenge totp.TOTPChallenge) (string, error) {
	if secret := strings.TrimSpace(opts.TOTPSecret); secret != "" {
		return computeTOTPCode(secret)
	}
	if opts.TOTPCode == nil {
		return "", fmt.Errorf("totp: no code source configured (set TOTPSecret or TOTPCode)")
	}
	return opts.TOTPCode(ctx, challenge)
}

// computeTOTPCode generates a 6-digit TOTP code from a base32-encoded secret
// using RFC 6238 (HMAC-SHA1, 30-second window). It accepts secrets with or
// without standard padding and is case-insensitive.
func computeTOTPCode(secret string) (string, error) {
	secret = strings.ToUpper(strings.ReplaceAll(secret, " ", ""))
	if pad := len(secret) % 8; pad != 0 {
		secret += strings.Repeat("=", 8-pad)
	}
	key, err := base32.StdEncoding.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("totp: invalid base32 secret: %w", err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix())/30)
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	h := mac.Sum(nil)
	offset := h[len(h)-1] & 0x0f
	code := (uint32(h[offset])&0x7f)<<24 |
		uint32(h[offset+1])<<16 |
		uint32(h[offset+2])<<8 |
		uint32(h[offset+3])
	return fmt.Sprintf("%06d", code%1_000_000), nil
}

func (c *Client) loginInternalSSO(ctx context.Context) (string, error) {
	// Do not start a token source exchange for the token request itself.
	ctx = ctxhelpers.WithSkipTokenSource(ctx)
	tok := c.Tenants.LoginTokens.Create(ctx, logintokens.CreateOptions{
		Username:  c.Auth().Username,
		Password:  c.Auth().Password,
		GrantType: logintokens.GrantTypePassword,
	})
	if tok.Err != nil {
		return "", tok.Err
	}
	return tok.Data.AccessToken(), nil
}

// fetchToken requests a fresh bearer token using the configured credentials.
// It does NOT update Client.Auth or the global resty auth state — the caller is
// responsible for that. ctx should carry WithSkipTokenSource so the login
// request does not re-trigger the TokenSource middleware and cause recursion.
func (c *Client) fetchToken(ctx context.Context) (*authentication.Token, error) {
	var raw string
	var err error
	if len(c.Auth().Certificate) > 0 && len(c.Auth().CertificateKey) > 0 {
		var expiry time.Time
		raw, expiry, err = c.certificateLogin(ctx, nil)
		if err != nil {
			return nil, err
		}
		return &authentication.Token{AccessToken: raw, Expiry: expiry}, nil
	} else if len(c.Auth().Username) > 0 && len(c.Auth().Password) > 0 {
		raw, err = c.loginInternalSSO(ctx)
	} else {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Default expiry — C8Y tokens are typically 1 hour; use 55 min as a buffer.
	expiry := time.Now().Add(55 * time.Minute)
	if claims, parseErr := authentication.ParseToken(raw); parseErr == nil && claims.ExpiresAt != nil {
		expiry = claims.ExpiresAt.Time
	}
	return &authentication.Token{
		AccessToken: raw,
		Expiry:      expiry,
	}, nil
}

// seedTokenSource pre-populates the CachedTokenSource cache with a token that
// was just acquired externally (e.g. via a TOTP-gated login), so the next API
// call can use it directly instead of triggering an unnecessary token fetch.
// It also stores the token in Auth and updates the resty client auth state.
func (c *Client) seedTokenSource(raw string) {
	if cached, ok := c.currentTokenSource().(*authentication.CachedTokenSource); ok {
		expiry := time.Now().Add(55 * time.Minute)
		if claims, parseErr := authentication.ParseToken(raw); parseErr == nil && claims.ExpiresAt != nil {
			expiry = claims.ExpiresAt.Time
		}
		cached.Seed(&authentication.Token{AccessToken: raw, Expiry: expiry})
	}
	c.clientMu.Lock()
	c.givenToken = ""
	c.clientMu.Unlock()
	c.setToken(raw)
	c.refreshAuth()
}

// givenTokenValue is a token which the caller gave. It expires when its exp
// claim says so; a token without one is used until the server refuses it.
func givenTokenValue(raw string) *authentication.Token {
	tok := &authentication.Token{AccessToken: raw}
	if claims, err := authentication.ParseToken(raw); err == nil && claims.ExpiresAt != nil {
		tok.Expiry = claims.ExpiresAt.Time
	}
	return tok
}

// rejectedGivenToken reports whether token, which the server refused, is the one
// the caller gave and the client can sign in for another one.
func (c *Client) rejectedGivenToken(token string) bool {
	c.clientMu.Lock()
	defer c.clientMu.Unlock()
	auth := c.Auth()
	if token == "" || token != c.givenToken || auth.TokenSource != nil || c.tokenSource == nil {
		return false
	}
	return auth.Password != "" || (auth.Certificate != "" && auth.CertificateKey != "")
}

// newInternalTokenSource creates a CachedTokenSource backed by this client's
// username/password or device-certificate credentials. The token is refreshed
// automatically when it expires; on a 401, TokenRenewalRetry invalidates the
// cache so the next Token() call fetches a brand-new one.
//
// For username/password: if the token exchange fails (e.g. the tenant has
// OAUTH2_INTERNAL disabled), the source marks itself unavailable and returns
// (nil, nil) so that the resty client-level basic-auth credentials take over
// instead of every request failing with a "token source" error.
//
// For certificate auth: there is no basic-auth fallback, so errors are
// propagated. CachedTokenSource never caches a failed fetch, meaning the
// source retries on every subsequent request until the mTLS endpoint responds.
func (c *Client) newInternalTokenSource() *authentication.CachedTokenSource {
	certAuth := c.Auth().Certificate != "" && c.Auth().CertificateKey != ""
	var oauth2Unavailable atomic.Bool
	return authentication.NewCachedTokenSource(
		authentication.TokenSourceFunc(func() (*authentication.Token, error) {
			if oauth2Unavailable.Load() {
				return nil, nil
			}
			// Mark the inner login request so TokenSourceMiddleware skips it,
			// preventing an infinite recursion loop.
			ctx := ctxhelpers.WithSkipTokenSource(context.Background())
			tok, err := c.fetchToken(ctx)
			if err != nil {
				if certAuth {
					// For certificate-only auth there is no basic-auth fallback.
					// Propagate the error so CachedTokenSource does not cache the
					// failure and retries on the next request.
					return nil, err
				}
				c.Logger().Debug("OAuth2 internal token exchange failed, falling back to basic auth", "err", err)
				oauth2Unavailable.Store(true)
				return nil, nil // Let resty client-level basic auth handle it
			}
			return tok, nil
		}),
	)
}

// HideSensitive checks if sensitive information should be hidden in the logs
func (c *Client) HideSensitive() bool {
	return !c.showSensitive.Load()
}

// HideSensitiveInformationIfActive replaces the tenant, username, password,
// token, host and basic or OAuth2 authorization values in message with
// placeholders, when the client hides sensitive information (see HideSensitive),
// and returns the message unchanged otherwise. The environment variable named by
// EnvVarLoggerHideSensitive overrides the setting of the client. Use it before a
// message is logged or shown.
func (c *Client) HideSensitiveInformationIfActive(message string) string {
	// Default to hiding the information
	hideSensitive := c.HideSensitive()
	if v, err := strconv.ParseBool(os.Getenv(EnvVarLoggerHideSensitive)); err == nil {
		hideSensitive = v
	}
	if !hideSensitive {
		return message
	}

	if os.Getenv("USERNAME") != "" {
		message = strings.ReplaceAll(message, os.Getenv("USERNAME"), "******")
	}
	if c.Auth().Tenant != "" {
		message = strings.ReplaceAll(message, c.Auth().Tenant, "{tenant}")
	}
	if c.Auth().Username != "" {
		message = strings.ReplaceAll(message, c.Auth().Username, "{username}")
	}
	if c.Auth().Password != "" {
		message = strings.ReplaceAll(message, c.Auth().Password, "{password}")
	}
	if c.Auth().Token != "" {
		message = strings.ReplaceAll(message, c.Auth().Token, "{token}")
	}

	if baseURL := c.BaseURL(); baseURL != nil {
		message = strings.ReplaceAll(message, strings.TrimRight(baseURL.Host, "/"), "{host}")
	}

	basicAuthMatcher := regexp.MustCompile(`(Basic\s+)[A-Za-z0-9=]+`)
	message = basicAuthMatcher.ReplaceAllString(message, "$1 {base64 tenant/username:password}")

	// bearerAuthMatcher := regexp.MustCompile(`(Bearer\s+)\S+`)
	// message = bearerAuthMatcher.ReplaceAllString(message, "$1 {token}")

	oauthMatcher := regexp.MustCompile(`(authorization=)[^\s]+`)
	message = oauthMatcher.ReplaceAllString(message, "$1{OAuth2Token}")

	xsrfTokenMatcher := regexp.MustCompile(`(?i)((X-)?Xsrf-Token:)\s*[^\s]+`)
	message = xsrfTokenMatcher.ReplaceAllString(message, "$1 {xsrfToken}")

	return message
}

// dropRejectedGivenToken forgets the token which the caller gave when the server
// answered 401 to it, so that the next request signs in. It is a response
// middleware because the retry conditions do not run without retries.
func dropRejectedGivenToken(c *Client) resty.ResponseMiddleware {
	return func(_ *resty.Client, res *resty.Response) error {
		if res.StatusCode() != http.StatusUnauthorized {
			return nil
		}
		if _, ok := authentication.AuthFromContext(res.Request.Context()); ok || !c.rejectedGivenToken(res.Request.AuthToken) {
			return nil
		}
		if cached, ok := c.currentTokenSource().(*authentication.CachedTokenSource); ok {
			cached.InvalidateToken(res.Request.AuthToken)
		}
		return nil
	}
}

func tokenRenewalRetry(c *Client) func(res *resty.Response, err error) bool {
	return func(res *resty.Response, err error) bool {
		if res == nil || res.Request == nil {
			return false
		}

		// Network errors (no response)
		if res.RawResponse == nil {
			return shouldRetry(res, err, c.retryNonIdempotent, c.retryDial, c.retryAfterMax)
		}

		if !res.IsStatusFailure() {
			return false
		}

		statusCode := res.StatusCode()

		// Handle 401 with token renewal
		if statusCode == 401 {
			// The renewal sends the request again: only for methods which are
			// safe to send twice. A POST or PATCH which got a 401 is not sent
			// again (the rule was the same while resty stopped before the
			// conditions ran for them).
			if _, ok := idempotentMethods[res.Request.Method]; !ok {
				return false
			}
			if res.Request.Attempt > 1 {
				c.Logger().Warn("More than 1 401 detected, giving up", "err", res.ResultError())
				return false
			}

			// Requests using per-request (context) credentials: when an exchanged
			// bearer token was rejected, invalidate the cached token and retry once
			// with the original basic credentials (request middlewares re-run on
			// retry, so the retry is steered via the context rather than by setting
			// headers here). A 401 on basic context credentials is a genuine auth
			// failure and is not retried.
			if auth, ok := authentication.AuthFromContext(res.Request.Context()); ok {
				usedExchangedToken := auth.Token == "" && auth.Username != "" && res.Request.AuthToken != ""
				if usedExchangedToken && !ctxhelpers.IsSkipContextTokenExchange(res.Request.Context()) {
					c.Logger().Debug("Exchanged context token rejected, retrying with basic credentials", "tenant", auth.Tenant)
					c.invalidateContextToken(auth)
					res.Request.SetContext(ctxhelpers.WithSkipContextTokenExchange(res.Request.Context()))
					res.Request.Attempt = 0
					return true
				}
				return false
			}

			// A refused token which the caller gave is renewed with the
			// password, whatever the message says.
			if res.Request.AuthToken != "" && (c.rejectedGivenToken(res.Request.AuthToken) || core.ErrTokenRevoked(res.ResultError())) {
				if source := c.currentTokenSource(); source != nil {
					// Force-refresh: if the source supports explicit invalidation (e.g.
					// CachedTokenSource), drop the rejected token so the next Token() call
					// fetches a new one. Only the rejected token is dropped: when several
					// concurrent requests get a 401 for the same token, the first one
					// refreshes and the others reuse the new token instead of each
					// requesting one.
					switch inv := source.(type) {
					case *authentication.CachedTokenSource:
						inv.InvalidateToken(res.Request.AuthToken)
					case interface{ Invalidate() }:
						inv.Invalidate()
					}
					c.Logger().Warn("Token revoked, refreshing via token source")
					tok, tokErr := source.Token()
					if tokErr != nil || tok == nil {
						return false
					}
					res.Request.SetAuthToken(tok.AccessToken)
					res.Request.Attempt = 0
					return true
				}
				// Fallback for static-token-only clients (no token source configured)
				c.Logger().Warn("Token is not longer valid", "err", res.ResultError())
				if c.Auth().DisableAutoLogin {
					return false
				}
				loginTok, loginErr := c.Login(res.Request.Context())
				if loginErr != nil || loginTok == "" {
					return false
				}
				res.Request.SetAuthToken(loginTok)
				res.Request.Attempt = 0
				return true
			}
			return false
		}

		// Server errors (5xx) and rate limiting (429) by the method rule; never
		// client errors (4xx) like 404, 400 or 403.
		return shouldRetry(res, err, c.retryNonIdempotent, c.retryDial, c.retryAfterMax)
	}

}

// keyringName returns the name under which the credentials of a tenant on a host
// are kept in the system keyring.
func keyringName(host *url.URL, tenant string) string {
	return fmt.Sprintf("go-c8y-%s", strings.Join([]string{host.Hostname(), tenant}, "#"))
}

// Logger returns the logger of the client (ClientOptions.Logger, or
// slog.Default() when none was given), for clients built on it such as the
// remote access client.
func (c *Client) Logger() *slog.Logger {
	if c == nil || c.logger == nil {
		return slog.Default()
	}
	return c.logger
}
