// Command tfa-login logs in to Cumulocity with a username, a password and a
// TOTP code from an authenticator app.
//
// The code is read from standard input when the platform asks for it. The
// settings come from the environment: C8Y_HOST, C8Y_TENANT, C8Y_USER and
// C8Y_PASSWORD.
//
// Usage:
//
//	go run .
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser/totp"
)

// readCode asks for the TOTP code on standard input.
func readCode(_ context.Context, challenge totp.TOTPChallenge) (string, error) {
	if challenge.IsSetup {
		fmt.Fprint(os.Stderr, "TOTP code of your new authenticator entry: ")
	} else {
		fmt.Fprint(os.Stderr, "TOTP code: ")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func main() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{
		Auth: authentication.Password(
			os.Getenv("C8Y_TENANT"), os.Getenv("C8Y_USER"), os.Getenv("C8Y_PASSWORD")),
	})
	if err != nil {
		log.Fatalf("Could not create the client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if _, err := client.LoginWithOptions(ctx, api.LoginOptions{TOTPCode: readCode}); err != nil {
		log.Fatalf("login failed: %v", err)
	}

	result := client.Users.Current.Get(ctx, currentuser.GetOptions{})
	if result.Err != nil {
		log.Fatalf("get the current user: %v", result.Err)
	}
	fmt.Printf("logged in as %s\n", result.Data.Username())
}
