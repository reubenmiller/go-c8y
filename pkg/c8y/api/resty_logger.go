package api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"

	"resty.dev/v3"
)

// restyLogger sends the HTTP layer's messages to a slog logger, so they
// follow the application's logging instead of always going to stderr.
//
// Its debug messages are only produced when ClientOptions.Debug is set, so
// they are logged at info level to be visible with a default logger. Its
// warnings are about how the HTTP layer is used (e.g. credentials over plain
// HTTP) and are also logged at info level, so an application can hide them
// without hiding the SDK's own warnings. A warning is logged once per client,
// however many requests trigger it.
type restyLogger struct {
	logger *slog.Logger
	warned *sync.Map
	// quietPlainHTTP drops the warning about credentials over plain HTTP. A
	// request to a loopback host uses it: the traffic does not leave the machine.
	quietPlainHTTP bool
}

// plainHTTPCredentialsWarning is the message of the HTTP layer for credentials
// sent over plain HTTP.
const plainHTTPCredentialsWarning = "Using sensitive credentials in HTTP mode is not secure. Use HTTPS"

func newRestyLogger(logger *slog.Logger) restyLogger {
	return restyLogger{logger: logger, warned: &sync.Map{}}
}

func (l restyLogger) log(level slog.Level, format string, v ...any) {
	logger := l.logger
	if logger == nil {
		logger = slog.Default()
	}
	if !logger.Enabled(context.Background(), level) {
		return
	}
	logger.Log(context.Background(), level, strings.TrimRight(fmt.Sprintf(format, v...), "\n"), "component", "http")
}

func (l restyLogger) Errorf(format string, v ...any) { l.log(slog.LevelError, format, v...) }

// Warnf logs a warning of the HTTP layer; the same warning is logged once per client.
func (l restyLogger) Warnf(format string, v ...any) {
	if l.quietPlainHTTP && format == plainHTTPCredentialsWarning {
		return
	}
	if l.warned != nil {
		if _, seen := l.warned.LoadOrStore(fmt.Sprintf(format, v...), struct{}{}); seen {
			return
		}
	}
	l.log(slog.LevelInfo, format, v...)
}
func (l restyLogger) Debugf(format string, v ...any) { l.log(slog.LevelInfo, format, v...) }

// quietForLoopbackHosts returns a request middleware that hides the plain HTTP
// credentials warning for a request to localhost or a loopback IP address
// (127.0.0.0/8, ::1), as a test server has. Other warnings of the request, and
// the warning for any other host, are unchanged.
func (l restyLogger) quietForLoopbackHosts() resty.RequestMiddleware {
	quiet := l
	quiet.quietPlainHTTP = true
	return func(c *resty.Client, r *resty.Request) error {
		if isLoopbackRequest(c.BaseURL(), r.URL) {
			r.SetLogger(quiet)
		}
		return nil
	}
}

// isLoopbackRequest reports whether the host of the request is localhost or a
// loopback IP address. A path without a host uses the host of baseURL.
func isLoopbackRequest(baseURL, requestURL string) bool {
	host := ""
	if u, err := url.Parse(requestURL); err == nil {
		host = u.Hostname()
	}
	if host == "" {
		if u, err := url.Parse(baseURL); err == nil {
			host = u.Hostname()
		}
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
