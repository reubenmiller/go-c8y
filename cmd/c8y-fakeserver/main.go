// Command c8y-fakeserver runs the stateful in-memory fake Cumulocity server
// (internal/pkg/fakeserver) as a standalone process so out-of-process
// consumers — notably the go-c8y-cli commander test suite — can point
// C8Y_HOST at a real localhost endpoint without a tenant.
//
// Usage:
//
//	c8y-fakeserver --addr 127.0.0.1:8111 [--tls] [--realtime-subscribe-delay 150ms]
//
// It prints the listening URL (the line "C8Y_HOST=<url>") and blocks until
// interrupted. Credentials: any non-empty basic auth is accepted for normal
// endpoints; the seeded admin user is "admin"/"admin-pass" on the credential
// endpoint.
//
// Realtime: the fake answers a /meta/subscribe like the platform. A subscribe to
// a standard channel with the id of an object that does not exist is answered
// with successful=false. --realtime-subscribe-delay makes the answer (and the
// activation of the channel) come after that time, as the platform does after
// about 130 ms; a publication during the delay is not delivered. Use it to
// test code that must not create events before its subscription is active.
//
// Control endpoint: POST requests under /_fake/ drop and refuse websockets and
// fail token requests on demand (no credentials, no flag). See -help.
//
// Notification 2.0 is live: a REST write of an alarm, event, measurement,
// operation or managed object is sent to the connected consumers whose
// subscription matches, and a message which was not acknowledged is sent again
// on the next connect. See docs/maintainers/FAKESERVER_COVERAGE.md.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "address to listen on (host:port); port 0 picks a free port")
	useTLS := flag.Bool("tls", false, "serve https with a self-signed certificate (like a real tenant); clients must accept it, e.g. C8Y_SETTINGS_DEFAULTS_INSECURE=true")
	subscribeDelay := flag.Duration("realtime-subscribe-delay", 0, "delay of the answer to a realtime /meta/subscribe (the channel is active only after it), like the platform's ~130 ms; 0 answers at once")
	flag.Usage = usage
	flag.Parse()

	newServer := fakeserver.NewServer
	if *useTLS {
		newServer = fakeserver.NewTLSServer
	}
	fs, err := newServer(*addr)
	if err != nil {
		log.Fatalf("failed to start fake server: %v", err)
	}
	defer fs.Server.Close()
	fs.Realtime.SetSubscribeDelay(*subscribeDelay)

	// Emit the URL in an env-assignable form so callers can `eval` or grep it.
	fmt.Printf("C8Y_HOST=%s\n", fs.URL())
	fmt.Fprintf(os.Stderr, "fake Cumulocity server listening on %s (tenant t12345, user admin)\n", fs.URL())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	fmt.Fprintln(os.Stderr, "shutting down")
}

// usageText is the help of the binary after the flags.
const usageText = `
Default tenant and credentials:
  tenant t12345, user admin, password admin-pass.
  Any non-empty basic auth works on the normal endpoints.

Seed data:
  Managed objects  TestDevice001 (c8y_Linux) and three thin-edge.io devices
                   (thin-edge-device-001 to 003, with c8y_Agent)
  Applications     cockpit, devicemanagement, administration, reporting and
                   11 microservice applications
  User groups      admins, devices
  Alarms           2 active alarms (WARNING and MAJOR)
  Also             tenant options, system options, a 90-day retention rule,
                   login options (BASIC) and a trusted CA certificate

Control endpoint (POST only, no credentials; do not expose the server):
  /_fake/realtime/drop
      close every realtime websocket (the client sees a lost connection)
  /_fake/realtime/rejectUpgrades?status=403&count=1&message=Access%20Denied
      refuse the next realtime upgrades with a JSON error
  /_fake/notification2/drop[?subscription=name]
      close the Notification 2.0 websockets of every subscription or of one
  /_fake/notification2/rejectUpgrades?status=403&count=1&message=...&format=html|json
      refuse the next Notification 2.0 upgrades (format html is the default)
  /_fake/notification2/failTokens?status=404&count=1
      fail the next requests to /notification2/token
  count is how many requests fail: -1 for every request, 0 to clear, 1 if omitted.

Example:
  curl -X POST "$C8Y_HOST/_fake/notification2/drop"

More: docs/OFFLINE_TESTING.md and docs/maintainers/FAKESERVER_COVERAGE.md.
`

// usage prints the flags, the credentials, the seed data and the control endpoint.
func usage() { writeUsage(flag.CommandLine.Output(), flag.CommandLine) }

func writeUsage(w io.Writer, fl *flag.FlagSet) {
	fmt.Fprintf(w, "c8y-fakeserver runs a stateful in-memory fake of the Cumulocity REST API for offline tests.\n")
	fmt.Fprintf(w, "It prints the line C8Y_HOST=<url> on stdout and runs until interrupted.\n\n")
	fmt.Fprintf(w, "Usage:\n  c8y-fakeserver [flags]\n\nFlags:\n")
	fl.PrintDefaults()
	fmt.Fprint(w, usageText)
}
