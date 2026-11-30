// Package certificaterevocationlist provides the certificate revocation list
// of the tenant.
//
// Reach it from a client with client.TrustedCertificates.RevocationList.
//
// Example, with a client and ctx in scope:
//
//	result := client.TrustedCertificates.RevocationList.Download(ctx, certificaterevocationlist.GetOptions{})
//	fmt.Println(result.Err)
package certificaterevocationlist
