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
// Notification 2.0 is live: a REST write of an alarm, event, measurement,
// operation or managed object is sent to the connected consumers whose
// subscription matches, and a message which was not acknowledged is sent again
// on the next connect. See docs/maintainers/FAKESERVER_COVERAGE.md.
package main

import (
	"flag"
	"fmt"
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
