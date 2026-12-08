// Command oauth2-client-credentials calls Cumulocity with a token from an
// OAuth2 identity provider, using the client credentials grant.
//
// The settings come from flags or from environment variables. A flag wins.
//
//	C8Y_HOST            the Cumulocity URL
//	OAUTH_TOKEN_URL     the token endpoint of the identity provider
//	OAUTH_CLIENT_ID     the client id
//	OAUTH_CLIENT_SECRET the client secret
//	OAUTH_AUDIENCE      an optional audience
//
// Usage:
//
//	go run . -dry-run
//	go run .
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
	"github.com/reubenmiller/go-c8y/v2/pkg/oauth/clientcredentials"
)

func main() {
	host := flag.String("host", os.Getenv("C8Y_HOST"), "Cumulocity URL")
	tokenURL := flag.String("token-url", os.Getenv("OAUTH_TOKEN_URL"), "token endpoint of the identity provider")
	clientID := flag.String("client-id", os.Getenv("OAUTH_CLIENT_ID"), "client id")
	clientSecret := flag.String("client-secret", os.Getenv("OAUTH_CLIENT_SECRET"), "client secret")
	audience := flag.String("audience", os.Getenv("OAUTH_AUDIENCE"), "optional audience")
	dryRun := flag.Bool("dry-run", false, "show the request instead of sending it")
	flag.Parse()

	if *host == "" || *tokenURL == "" || *clientID == "" {
		log.Fatal("host, token-url and client-id are required (flags or C8Y_HOST, OAUTH_TOKEN_URL, OAUTH_CLIENT_ID)")
	}

	cfg := &clientcredentials.Config{
		TokenURL:     *tokenURL,
		ClientID:     *clientID,
		ClientSecret: *clientSecret,
	}
	if *audience != "" {
		cfg.ExtraParams = url.Values{"audience": {*audience}}
	}

	client, err := api.NewClient(api.ClientOptions{
		BaseURL: *host,
		// The cached source asks the identity provider only when the token
		// is about to expire.
		Auth: authentication.FromTokenSource(authentication.NewCachedTokenSource(cfg)),
	})
	if err != nil {
		log.Fatalf("Could not create the client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if *dryRun {
		// A dry run reports the request and sends nothing, not even the token request.
		ctx = api.WithDryRun(ctx, true)
	}

	result := client.Users.Current.Get(ctx, currentuser.GetOptions{})
	if result.Err != nil {
		log.Fatalf("get the current user: %v", result.Err)
	}
	if result.DryRun {
		fmt.Printf("dry run: %s %s\n", result.Request.Method, result.Request.URL)
		return
	}
	fmt.Printf("logged in as %s\n", result.Data.Username())
}
