package microservice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// RegisterHealthEndpoints adds the standard microservice endpoints to the given
// mux:
//
//   - /prometheus
//   - /health
//   - /env
//   - /logfile
//
// The handlers are plain net/http handlers so they can also be mounted
// individually on any router (e.g. chi, gorilla, or echo via echo.WrapHandler).
func (m *Microservice) RegisterHealthEndpoints(mux *http.ServeMux) {
	m.Client.Logger().Info("Adding /prometheus, /health, /env and /logfile endpoints to the microservice")

	mux.Handle("/prometheus", m.PrometheusHandler())
	mux.HandleFunc("/health", m.HealthHandler)
	mux.HandleFunc("/env", m.EnvironmentVariablesHandler)
	mux.HandleFunc("/logfile", m.GetLogFileHandler)
}

// PrometheusHandler returns the Prometheus metrics handler served on /prometheus.
func (m *Microservice) PrometheusHandler() http.Handler {
	return promhttp.Handler()
}

// healthCheckTimeout is how long one health check may run.
const healthCheckTimeout = 5 * time.Second

type healthCheck struct {
	name  string
	check func(context.Context) error
}

// AddHealthCheck registers a check which [Microservice.HealthHandler] runs on
// every request, in the order the checks were added, each with the request
// context and a timeout of 5 seconds. A check returns nil when the service is
// healthy.
//
// Warning: the platform restarts a microservice whose liveness probe on
// /health fails. A check which fails while the platform is unreachable can
// make the platform restart a service which only needed to wait. Add a check
// only for a state which a restart fixes, such as a lost Notification 2.0
// subscription: feed it from the OnStateChange of [NotificationOptions] and
// fail on notification2.StateRejected only.
//
//	var rejected atomic.Bool
//	m.AddHealthCheck("notifications", func(context.Context) error {
//		if rejected.Load() {
//			return errors.New("subscription rejected")
//		}
//		return nil
//	})
func (m *Microservice) AddHealthCheck(name string, check func(ctx context.Context) error) {
	m.healthMu.Lock()
	m.healthChecks = append(m.healthChecks, healthCheck{name: name, check: check})
	m.healthMu.Unlock()
}

// HealthHandler returns the health endpoint. It answers 200 with
// {"status":"UP"} when every check added with [Microservice.AddHealthCheck]
// passes (and when there is none), and 503 with {"status":"DOWN","details":
// {"<name>":"<error text>"}} when a check fails. Beware that the platform
// restarts a service whose /health is DOWN.
func (m *Microservice) HealthHandler(w http.ResponseWriter, r *http.Request) {
	m.healthMu.Lock()
	checks := append([]healthCheck(nil), m.healthChecks...)
	m.healthMu.Unlock()

	details := map[string]any{}
	for _, c := range checks {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		err := c.check(ctx)
		cancel()
		if err != nil {
			details[c.name] = err.Error()
		}
	}
	if len(details) > 0 {
		writeJSON(m.Client.Logger(), w, http.StatusServiceUnavailable, map[string]any{
			"status":  "DOWN",
			"details": details,
		})
		return
	}
	writeJSON(m.Client.Logger(), w, http.StatusOK, map[string]any{
		"status": "UP",
	})
}

// EnvironmentVariablesHandler returns the list of environment variables and
// configuration properties. Values of keys containing "password" are masked.
func (m *Microservice) EnvironmentVariablesHandler(w http.ResponseWriter, _ *http.Request) {
	const masked = "*******************************************"

	// System settings
	systemProperties := map[string]any{}
	for _, key := range m.Config.AllKeys() {
		if strings.Contains(key, "password") {
			systemProperties[key] = masked
		} else {
			systemProperties[key] = m.Config.GetString(key)
		}
	}

	// Environment variables
	environmentVariables := map[string]any{}
	for _, e := range os.Environ() {
		pair := strings.SplitN(e, "=", 2)
		if len(pair) != 2 {
			continue
		}
		if strings.Contains(strings.ToLower(pair[0]), "password") {
			environmentVariables[pair[0]] = masked
		} else {
			environmentVariables[pair[0]] = pair[1]
		}
	}

	writeJSON(m.Client.Logger(), w, http.StatusOK, map[string]any{
		"systemEnvironment": environmentVariables,
		"systemProperties":  systemProperties,
	})
}

// GetLogFileHandler returns the current log file contents. The optional "tail"
// query parameter limits the output to the last n lines (capped at 200).
func (m *Microservice) GetLogFileHandler(w http.ResponseWriter, r *http.Request) {
	filepath := m.Config.GetString("log.file")

	text := ""
	tail := r.URL.Query().Get("tail")
	lines, err := strconv.ParseInt(tail, 10, 64)

	if err == nil {
		if lines > 200 {
			lines = 200
		}
		text, err = getLastLineWithSeek(filepath, lines)
		if err != nil {
			writeJSON(m.Client.Logger(), w, http.StatusInternalServerError, map[string]any{
				"reason": fmt.Sprintf("Could not read log file: %s", err),
			})
			return
		}
	} else {
		b, err := os.ReadFile(filepath)
		if err != nil {
			writeJSON(m.Client.Logger(), w, http.StatusInternalServerError, map[string]any{
				"reason": fmt.Sprintf("Could not read log file: %s", err),
			})
			return
		}
		text = string(b)
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, text)
}

func writeJSON(log *slog.Logger, w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Warn("Failed to encode response", "err", err)
	}
}

func getLastLineWithSeek(filepath string, numberLines int64) (string, error) {
	fileHandle, err := os.Open(filepath)

	if err != nil {
		return "", err
	}
	defer fileHandle.Close()

	line := ""
	var cursor int64
	stat, err := fileHandle.Stat()
	if err != nil {
		return "", err
	}
	fileSize := stat.Size()
	var totalLines int64
	for {
		cursor--
		fileHandle.Seek(cursor, io.SeekEnd)

		char := make([]byte, 1)
		fileHandle.Read(char)

		if cursor != -1 && (char[0] == 10 || char[0] == 13) { // stop if we find a line
			totalLines++
		}

		if totalLines >= numberLines {
			break
		}

		line = fmt.Sprintf("%s%s", string(char), line) // there is more efficient way

		if cursor == -fileSize { // stop if we are at the beginning
			break
		}
	}

	return line, nil
}
