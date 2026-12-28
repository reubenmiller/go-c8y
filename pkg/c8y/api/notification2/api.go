package notification2

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/bodydoc"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"resty.dev/v3"
)

// minTokenLifetime is the shortest lifetime which RenewToken asks for when it
// creates a token. A shorter ExpiresIn is raised to it.
const minTokenLifetime = time.Minute

// tokenRenewMargin is how long before its exp a token is renewed. The platform
// refuses a token from its exp on, with no clock skew (live check L1, run
// 50282116952), so a token which expires within the margin is not reused.
const tokenRenewMargin = 5 * time.Second

// validateTokenClaims returns an error when the claims should not be used for
// a connect: the token expires within tokenRenewMargin, or it is not valid yet
// (with tokenRenewMargin of leeway for a clock difference).
func validateTokenClaims(claims jwt.Claims) error {
	if err := jwt.NewValidator(jwt.WithLeeway(tokenRenewMargin)).Validate(claims); err != nil {
		return err
	}
	if exp, err := claims.GetExpirationTime(); err == nil && exp != nil && !time.Now().Add(tokenRenewMargin).Before(exp.Time) {
		return jwt.ErrTokenExpired
	}
	return nil
}

var apiSubscriptions = "/notification2/subscriptions"
var apiSubscription = "/notification2/subscriptions/{id}"
var apiToken = "/notification2/token"
var apiUnsubscribe = "/notification2/unsubscribe"

var paramID = "id"

const resultProperty = "subscriptions"

// newService creates a new notification2 service with device resolution
// capabilities, so the subscription source (a managed object / device) can be
// given as an id, name, external id or query and resolved against the inventory.
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *common,
		deviceResolver: managedobjects.NewDeviceResolver(moService),
	}
}

// Service creates and manages Notification 2.0 subscriptions and tokens, and
// creates the clients which consume them. A subscription source can be given as
// an id, a name, an external id or a query.
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

// CreateTokenOptions are the options of [Service.CreateToken] and the options
// of the token of a notification client ([ClientOptions.Options]).
type CreateTokenOptions struct {
	// Body is the request body of CreateToken, sent as it is. The typed fields
	// which are set are written over it, and the default subscriber is not
	// applied to it. It is used by CreateToken only.
	Body any `json:"-"`

	// ExpiresIn is the lifetime of the token. The platform takes whole minutes,
	// so the SDK sends it rounded up to the next minute. Zero leaves it to the
	// platform.
	ExpiresIn time.Duration `json:"-"`

	Subscriber        string `json:"subscriber,omitempty"`
	DefaultSubscriber string `json:"-"`
	Subscription      string `json:"subscription,omitempty"`
	Shared            bool   `json:"shared,omitempty"`
}

// expiresInMinutes is ExpiresIn in whole minutes, rounded up. It is zero when
// ExpiresIn is not set.
func (nt CreateTokenOptions) expiresInMinutes() int64 {
	if nt.ExpiresIn <= 0 {
		return 0
	}
	return int64((nt.ExpiresIn + time.Minute - 1) / time.Minute)
}

// tokenRequest is the body of the token request.
type tokenRequest struct {
	ExpiresInMinutes int64  `json:"expiresInMinutes,omitempty"`
	Subscriber       string `json:"subscriber,omitempty"`
	Subscription     string `json:"subscription,omitempty"`
	Shared           bool   `json:"shared,omitempty"`
}

// GetDefaultSubscriber returns DefaultSubscriber, or "goc8y" when it is empty.
func (nt *CreateTokenOptions) GetDefaultSubscriber() string {
	if nt.DefaultSubscriber != "" {
		return nt.DefaultSubscriber
	}
	return "goc8y"
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go

// DeleteBySourceOptions select the subscriptions which DeleteBySource removes:
// those of a source (a device, given as an id or a reference) and, optionally, a
// context.
type DeleteBySourceOptions struct {
	Context string `url:"context,omitempty"`
	Source  string `url:"source,omitempty"`
}

// CreateOptions are the options to create a subscription.
type CreateOptions struct {
	// Body is the request body, sent as it is (a map, a json.RawMessage). The
	// typed fields which are set are written over it. A device reference in
	// "source.id" which is not an id (for example "name:dev01") is resolved to
	// the device id. Without a Body the typed fields are the request body.
	Body any `json:"-"`

	Context         string   `json:"context,omitempty"`
	FragmentsToCopy []string `json:"fragmentsToCopy,omitempty"`
	// Source is the device the subscription is for, as a reference: an id,
	// "name:<name>" (wildcards allowed), "ext:<type>:<externalId>" or
	// "query:<inventory query>". It is resolved with the device resolver and
	// sent as "source": {"id": "<id>"}, over a "source" of Body. An id is sent as
	// it is, so a dry run sends no lookup for it.
	Source             string             `json:"-"`
	Subscription       string             `json:"subscription,omitempty"`
	SubscriptionFilter SubscriptionFilter `json:"subscriptionFilter,omitempty"`
}

// SubscriptionFilter limits which notifications a subscription delivers: the
// APIs it covers (alarms, events, measurements, ...) and a type filter.
type SubscriptionFilter struct {
	// APIs are the APIs the subscription covers. For the context mo: alarms,
	// alarmsWithChildren, events, eventsWithChildren, managedobjects,
	// measurements and operations. For the context tenant: alarms, events,
	// managedobjects (new managed objects only), measurements and operations.
	// "*" alone covers all of them, except measurements in the context tenant.
	APIs []string `json:"apis,omitempty"`

	// TypeFilter limits the notifications to items of some types. It is the
	// type as a string ("c8y_Temperature", with or without quotes), or an
	// "or" list of quoted types ("'c8y_Temperature' or 'c8y_Pressure'"). The
	// platform allows no other operator (the OAS says only "or" is allowed).
	// A service which writes items of the APIs it reads should filter its own
	// types, or it reads its own writes.
	TypeFilter string `json:"typeFilter,omitempty"`
}

// UnsubscribeResponse is the answer of the platform to an unsubscribe request.
type UnsubscribeResponse struct {
	Result string `json:"result,omitempty"`
}

// TokenClaim is the content of a Notification 2.0 token: the subscriber, the
// topic (tenant and subscription) and whether the subscription is shared,
// besides the standard JWT claims such as the expiry.
type TokenClaim struct {
	Subscriber string `json:"sub,omitempty"`
	Topic      string `json:"topic,omitempty"`
	Shared     string `json:"shared,omitempty"`
	jwt.RegisteredClaims
}

// IsShared reports whether the token is for a shared subscription, which several
// consumers read from.
func (c *TokenClaim) IsShared() bool {
	return strings.EqualFold(c.Shared, "true")
}

// Tenant returns the tenant of the topic of the token, or an empty string when
// the topic has none.
func (c *TokenClaim) Tenant() string {
	index := strings.Index(c.Topic, "/")
	if index == -1 {
		return ""
	}
	return c.Topic[0:index]
}

// Subscription returns the name of the subscription of the token, which is the
// last part of its topic.
func (c *TokenClaim) Subscription() string {
	index := strings.LastIndex(c.Topic, "/")
	if index == -1 {
		return ""
	}
	return c.Topic[index+1:]
}

// HasExpired reports whether the token is expired or expires within the next 5
// seconds. The platform refuses a token from its exp on, so such a token is
// renewed before a connect.
func (c *TokenClaim) HasExpired() bool {
	return validateTokenClaims(c) != nil
}

// ClientOptions are the options to create a notification client with
// CreateClient: an existing token (or the options to create one), the consumer
// name, the options of the connection and the logger.
type ClientOptions struct {
	Token             string
	Consumer          string
	Options           CreateTokenOptions
	ConnectionOptions notification2.ConnectionOptions

	// Logger receives the log messages of the token handling and of the client
	// created from these options. nil uses the logger of the API client
	// (api.ClientOptions.Logger), so it only needs to be set to log this one
	// subscription differently from the rest of the client.
	Logger *slog.Logger
}

// log returns the logger of the options, or the one of the API client.
func (s *Service) log(opt ClientOptions) *slog.Logger {
	if opt.Logger != nil {
		return opt.Logger
	}
	return s.svc.Log()
}

// GetOptions are the options to get a notification 2 subscription. It has no fields yet.
type GetOptions struct{}

// Get returns a subscription. id is the id of the subscription.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Notification2Subscription] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewNotification2Subscription)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetURL(apiSubscription)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// resolveSource turns a subscription source reference (id, "name:", "ext:" or
// "query:") into a managed object id, hitting the inventory only for non-id
// refs. Resolution runs in a context that ignores dry-run so the resolved id is
// reflected even when the caller is in --dry mode.
func (s *Service) resolveSource(ctx context.Context, source string) (string, error) {
	if source == "" || s.deviceResolver == nil {
		return source, nil
	}
	return s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), source, nil)
}

// List returns the subscriptions which match the filters of opt. The source may
// be an id or a reference, which is resolved first.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Notification2Subscription] {
	resolved, err := s.resolveSource(ctx, opt.Source)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Notification2Subscription](err)
	}
	opt.Source = resolved
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewNotification2Subscription)
}

// ListAll returns an iterator over every subscription matching opts.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Notification2Subscription] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Notification2Subscription] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewNotification2Subscription,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiSubscriptions)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Create creates a subscription. A 409 (the subscription exists) is an
// error; add .IgnoreConflict() to treat it as a duplicate. With opt.Body, the
// request body is the body with the typed fields written over it, and a device
// reference in "source.id" that is not an id (e.g. "dev01", "name:dev01") is
// resolved to the device id first. opt.Source is resolved the same way and wins
// over the "source" of Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Notification2Subscription] {
	body, err := s.createBody(ctx, opt)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Notification2Subscription](err)
	}
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewNotification2Subscription)
}

// createBody returns the request body of Create, with the source resolved.
func (s *Service) createBody(ctx context.Context, opt CreateOptions) (any, error) {
	if opt.Body == nil && opt.Source == "" {
		return opt, nil
	}
	values := []bodydoc.Value{
		{Path: "context", Value: opt.Context},
		{Path: "fragmentsToCopy", Value: opt.FragmentsToCopy},
		{Path: "subscription", Value: opt.Subscription},
		{Path: "subscriptionFilter", Value: opt.SubscriptionFilter},
	}
	if opt.Source != "" {
		id, err := s.resolveSource(ctx, opt.Source)
		if err != nil {
			return nil, err
		}
		values = append(values, bodydoc.Value{Path: "source", Value: map[string]any{"id": id}})
	}
	body, err := bodydoc.Apply(opt.Body, values, nil)
	if err == nil && opt.Source == "" {
		body, err = s.deviceResolver.ResolveBodyRefs(ctx, body, "source.id")
	}
	return body, err
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiSubscriptions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a notification 2 subscription. It has no fields yet.
type DeleteOptions struct{}

// Delete removes a subscription. id is the id of the subscription. A missing
// subscription returns the 404; .IgnoreNotFound() accepts it.
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, id).
		SetURL(apiSubscription)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteBySource deletes the subscriptions of a source (a device, given as an id
// or a reference), and optionally only those of a context.
func (s *Service) DeleteBySource(ctx context.Context, opt DeleteBySourceOptions) op.Result[core.NoContent] {
	resolved, err := s.resolveSource(ctx, opt.Source)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	opt.Source = resolved
	return httpcore.ExecuteNoContent(ctx, s.deleteBySourceB(opt))
}

func (s *Service) deleteBySourceB(opt DeleteBySourceOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiSubscriptions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateToken creates a token for a subscription. With opt.Body, the request
// body is the body with the typed fields written over it, and the default
// subscriber is not applied.
func (s *Service) CreateToken(ctx context.Context, opt CreateTokenOptions) op.Result[jsonmodels.Notification2Token] {
	if opt.Body != nil {
		body, err := bodydoc.Apply(opt.Body, []bodydoc.Value{
			{Path: "expiresInMinutes", Value: opt.expiresInMinutes()},
			{Path: "subscriber", Value: opt.Subscriber},
			{Path: "subscription", Value: opt.Subscription},
			{Path: "shared", Value: opt.Shared},
		}, nil)
		if err != nil {
			return op.Failed[jsonmodels.Notification2Token](err, false)
		}
		return httpcore.Execute(ctx, s.createTokenB(body), jsonmodels.NewNotification2Token)
	}
	if opt.Subscriber == "" {
		opt.Subscriber = opt.GetDefaultSubscriber()
	}
	body := tokenRequest{
		ExpiresInMinutes: opt.expiresInMinutes(),
		Subscriber:       opt.Subscriber,
		Subscription:     opt.Subscription,
		Shared:           opt.Shared,
	}
	return httpcore.Execute(ctx, s.createTokenB(body), jsonmodels.NewNotification2Token)
}

func (s *Service) createTokenB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiToken)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UnsubscribeSubscriberOptions are the options of [Service.UnsubscribeSubscriber]. It has no fields yet.
type UnsubscribeSubscriberOptions struct{}

// UnsubscribeSubscriber unsubscribes the subscriber of the token.
func (s *Service) UnsubscribeSubscriber(ctx context.Context, token string, opt UnsubscribeSubscriberOptions) op.Result[UnsubscribeResponse] {
	return httpcore.Execute(ctx, s.unsubscribeSubscriberB(token), func(data []byte) UnsubscribeResponse {
		var result UnsubscribeResponse
		json.Unmarshal(data, &result)
		return result
	})
}

func (s *Service) unsubscribeSubscriberB(token string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParam("token", token).
		SetURL(apiUnsubscribe)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ParseToken decodes the claims of a Notification 2.0 token without checking its
// signature. It returns an error when the value is not a token.
func (s *Service) ParseToken(tokenString string) (*TokenClaim, error) {
	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid token. expected 3 fields")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, err
	}

	claim := &TokenClaim{}
	err = json.Unmarshal(raw, claim)
	return claim, err
}

// RenewToken returns a token for the subscription and subscriber of opt: the
// token of opt when it is valid for 5 more seconds and matches them, and
// otherwise a new token which it creates. Claims which opt does not set are taken from the token it
// has. When opt.Options.ExpiresIn is not set and the claims match, the new token
// gets the lifetime of the old one (rounded up to whole minutes, one minute at
// the least).
func (s *Service) RenewToken(ctx context.Context, opt ClientOptions) (string, error) {
	isValid := true
	claimMatch := true

	subscription := opt.Options.Subscription
	subscriber := s.NormalizedConsumer(opt.Options.Subscriber)
	expiresIn := opt.Options.ExpiresIn
	shared := opt.Options.Shared

	if opt.Token != "" {
		claims := TokenClaim{}
		parser := jwt.NewParser()
		token, _, err := parser.ParseUnverified(opt.Token, &claims)

		if err != nil {
			s.log(opt).Info("Token is invalid", "err", err)
			isValid = false
		} else if err := validateTokenClaims(token.Claims); err != nil {
			s.log(opt).Info("Token is invalid", "err", err)
			isValid = false
		}

		alg := ""
		if token != nil && token.Method != nil {
			// token is nil when the token could not be parsed at all
			alg = token.Method.Alg()
		}
		s.log(opt).Info("Existing token", "alg", alg, "valid", isValid, "expired", claims.HasExpired(), "issuedAt", claims.IssuedAt, "expiresAt", claims.ExpiresAt, "subscription", claims.Subscription(), "subscriber", claims.Subscriber, "shared", claims.IsShared(), "tenant", claims.Tenant())

		if opt.Options.Subscription != "" {
			if claims.Subscription() != opt.Options.Subscription {
				claimMatch = false
			}
		} else {
			subscription = claims.Subscription()
		}

		if opt.Options.Subscriber != "" {
			if claims.Subscriber != opt.Options.Subscriber {
				claimMatch = false
			}
		} else {
			subscriber = claims.Subscriber
		}

		shared = claims.IsShared()

		if claimMatch && expiresIn == 0 {
			if claims.ExpiresAt != nil && claims.IssuedAt != nil {
				// keep the lifetime of the old token (iat and exp are in seconds)
				expiresIn = time.Duration(claims.ExpiresAt.Unix()-claims.IssuedAt.Unix()) * time.Second
			}
		}

		if isValid && claimMatch {
			s.log(opt).Info("Using existing valid token")
			return opt.Token, nil
		}
		s.log(opt).Info("Token does not match claim. Invalid information will be ignored in the token")
	}

	if expiresIn < minTokenLifetime {
		expiresIn = minTokenLifetime
	}

	s.log(opt).Info("Creating new notification2 token")
	result := s.CreateToken(ctx, CreateTokenOptions{
		ExpiresIn:         expiresIn,
		Subscription:      subscription,
		Subscriber:        subscriber,
		DefaultSubscriber: opt.Options.DefaultSubscriber,
		Shared:            shared,
	})
	if result.Err != nil {
		return "", result.Err
	}
	return result.Data.Token(), nil
}

// CreateClient renews or creates the notification2 token and returns a client
// for it. The client connects through the Cumulocity client (TLS, proxy,
// request middleware and extra headers, dry run), see
// [notification2.Client.SetConnector]. ctx supplies the context
// values of the token renewal done on every reconnect, but not its cancellation.
func (s *Service) CreateClient(ctx context.Context, opt ClientOptions) (*notification2.Client, error) {
	token, err := s.RenewToken(ctx, opt)
	if err != nil {
		return nil, err
	}

	renewCtx := context.WithoutCancel(ctx)
	client, err := notification2.NewClient(s.svc.Client.BaseURL(), nil, notification2.Subscription{
		TokenRenewal: func(v string) (string, error) {
			token, err := s.RenewToken(renewCtx, ClientOptions{
				Token:  v,
				Logger: opt.Logger,
			})
			return token, rejectedRenewal(err)
		},
		Consumer: s.NormalizedConsumer(opt.Consumer),
		Token:    token,
	}, opt.ConnectionOptions)
	if err != nil {
		return nil, err
	}
	// without a logger the client reads the default logger when it logs, so one
	// installed later is used
	if opt.Logger != nil {
		client.SetLogger(opt.Logger)
	} else if s.svc.Logger != nil {
		client.SetLogger(s.svc.Logger)
	}
	if s.svc.Connector != nil {
		client.SetConnector(s.svc.Connector)
	}
	return client, nil
}

// rejectedRenewal wraps notification2.ErrSubscriptionRejected into a failed
// token renewal whose response was a 4xx other than 408 and 429: the
// subscription or the user is gone, and a new try would fail the same way.
func rejectedRenewal(err error) error {
	var cerr core.Error
	var pcerr *core.Error
	code := 0
	switch {
	case errors.As(err, &pcerr) && pcerr != nil:
		code = pcerr.Code
	case errors.As(err, &cerr):
		code = cerr.Code
	}
	if code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests {
		return fmt.Errorf("%w: the token renewal failed with status %d: %w", notification2.ErrSubscriptionRejected, code, err)
	}
	return err
}

// NormalizedConsumer returns the name of a consumer with only the letters and
// digits of v kept, which is what the platform accepts as a subscriber.
func (s *Service) NormalizedConsumer(v string) string {
	result := make([]rune, 0, len(v))
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			result = append(result, r)
		}
	}
	return string(result)
}

// MessageStream is the stream of messages which SubscribeStream returns. Read it
// with Items.
type MessageStream = notification2.Stream[notification2.StreamData[jsondoc.JSONDoc]]

// SubscribeStreamOptions are the options of [Service.SubscribeStream]: the
// ClientOptions of the connection (consumer, token, logger, connection
// options) and the [stream.Options] of the stream (Actions, MaxMessages).
//
// A message which Actions drops never reaches the consumer, so it is not
// acknowledged and the server delivers it again on the next connection. To
// acknowledge every message, leave Actions empty and filter in the loop.
type SubscribeStreamOptions struct {
	ClientOptions
	stream.Options
}

// SubscribeStream creates a Notification 2.0 client for the subscription of
// opt, connects it and returns the stream of its messages. Close the stream (or
// cancel ctx) to unsubscribe and stop the client. Items and Documents keep only
// the messages with one of opt.Actions and end after opt.MaxMessages.
//
// A failed connect has Retryable false when the platform rejected the
// subscription (an upgrade answered with a 4xx status other than 408 and 429;
// the error wraps [notification2.ErrSubscriptionRejected] and names the status
// and the message of the platform) or ctx is done, and Retryable true for a
// 5xx, 408 or 429 answer and for an error without an HTTP answer: a connect
// creates nothing, so sending it again is safe.
func (s *Service) SubscribeStream(ctx context.Context, opt SubscribeStreamOptions) op.Result[*MessageStream] {
	client, err := s.CreateClient(ctx, opt.ClientOptions)
	if err != nil {
		return op.Failed[*MessageStream](err, false)
	}

	// Register the listener before the connection starts reading: the platform
	// can send messages right at connect (a redelivery of the messages which
	// were not acknowledged), and a message without a listener is dropped.
	st, stopForwarding := newMessageStream(ctx, client, opt.Options)

	if err := client.ConnectContext(ctx); err != nil {
		stopForwarding()
		if dry, ok := notification2.DryRunStream[notification2.StreamData[jsondoc.JSONDoc]](ctx, client, err); ok {
			return dry
		}
		_ = client.Close()
		return op.Failed[*MessageStream](err, connectRetryable(err))
	}

	return op.OK(st)
}

// connectRetryable reports whether a failed first connect may succeed when it
// is tried again. A resend is safe, because a connect creates nothing. A
// rejection of the platform (a 4xx status other than 408 and 429, which wraps
// [notification2.ErrSubscriptionRejected]) and a canceled or expired context
// would fail again. A 5xx, 408 or 429 answer, or an error without an HTTP
// answer (a network error), may pass.
func connectRetryable(err error) bool {
	return !errors.Is(err, notification2.ErrSubscriptionRejected) &&
		!errors.Is(err, context.Canceled) &&
		!errors.Is(err, context.DeadlineExceeded)
}

// StreamClient returns the stream of the messages of client, which the caller
// created with [Service.CreateClient] (or [notification2.NewClient]). Call it
// before client.Connect: it registers the listener of the stream, and a message
// which the platform sends right at connect (a redelivery of the messages which
// were not acknowledged) is dropped when no listener is registered yet. It
// sends no request and has no dry-run logic: a caller which connects under a
// dry-run context gets a live stream.
//
// A failed unsubscribe is logged with the logger of the client (not when the
// client already stopped). Close the
// stream to unsubscribe and close the client; canceling ctx stops
// the stream too. When the client stops because the platform rejected the
// subscription (see [notification2.ErrSubscriptionRejected]), Items yields the
// error once and the stream ends. Create the subscription again and call
// CreateClient to go on.
func StreamClient(ctx context.Context, client *notification2.Client, opt stream.Options) *MessageStream {
	st, _ := newMessageStream(ctx, client, opt)
	return st
}

// newMessageStream is StreamClient which also returns the function that stops
// forwarding the messages, for a caller whose connect failed.
func newMessageStream(ctx context.Context, client *notification2.Client, opt stream.Options) (*MessageStream, func()) {
	// The client delivers messages to ch; forward them to the stream until
	// the stream is closed, ctx is done or the client stops.
	streamCtx, stopForwarding := context.WithCancel(ctx)
	messages := make(chan *notification2.Message, 10)
	ch := make(chan notification2.Message)
	client.Register("*", ch)
	go func() {
		defer close(messages)
		for {
			select {
			case <-streamCtx.Done():
				return
			case <-client.Done():
				return
			case msg := <-ch:
				select {
				case messages <- &msg:
				case <-streamCtx.Done():
					return
				case <-client.Done():
					return
				}
			}
		}
	}()

	st := notification2.NewStream(streamCtx, client, messages, func(msg *notification2.Message) notification2.StreamData[jsondoc.JSONDoc] {
		return notification2.StreamData[jsondoc.JSONDoc]{
			Action:      msg.Action,
			Identifier:  msg.Identifier,
			Description: msg.Description,
			Data:        jsondoc.New(msg.Payload),
		}
	}, func() {
		stopForwarding()
		// Unsubscribe from the realtime channel, then stop the client's
		// goroutines.
		if err := client.Unsubscribe(); err != nil && !errors.Is(err, notification2.ErrClientClosed) {
			client.Logger().Warn("Failed to unsubscribe", "err", err)
		}
		_ = client.Close()
	}, opt)
	return st, stopForwarding
}

func init() { servicefactory.Register1(newService) }
