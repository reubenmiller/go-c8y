// Package trustedcertificates provides trusted certificates used for
// certificate based device authentication, with the certificate authority
// (client.TrustedCertificates.CertificateAuthority) and the revocation list
// (client.TrustedCertificates.RevocationList).
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.TrustedCertificates.
//
// Example, with a client and ctx in scope:
//
//	result := client.TrustedCertificates.Get(ctx, "ab12cd34", trustedcertificates.GetOptions{})
//	fmt.Println(result.Data.Get("name").String(), result.Err)
package trustedcertificates
