package fakeserver

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"
)

// handleTenants routes /tenant/ requests.
func (fs *FakeServer) handleTenants(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	switch {
	case strings.HasPrefix(path, "/tenant/currentTenant"):
		fs.handleCurrentTenant(w, r)

	case strings.HasPrefix(path, "/tenant/loginOptions"):
		fs.handleLoginOptions(w, r)

	case strings.HasPrefix(path, "/tenant/oauth/certificate"):
		fs.handleCertificateToken(w, r)

	case strings.HasPrefix(path, "/tenant/oauth"):
		fs.handleOAuth(w, r)

	case strings.HasPrefix(path, "/tenant/statistics"):
		fs.handleTenantStatistics(w, r)

	case strings.HasPrefix(path, "/tenant/system/options"):
		fs.handleSystemOptions(w, r)

	case strings.HasPrefix(path, "/tenant/options"):
		fs.handleTenantOptions(w, r)

	case strings.HasPrefix(path, "/tenant/trusted-certificates/settings/crl"):
		fs.handleCertificateRevocationList(w, r)

	case strings.HasPrefix(path, "/tenant/tenants"):
		fs.handleTenantsCRUD(w, r)

	default:
		writeUnrouted(w, "tenant")
	}
}

func (fs *FakeServer) handleCurrentTenant(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.Tenants.Get("current")
		if !ok {
			writeNotFound(w, "tenant")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, _ := fs.Tenants.Update("current", body)
		writeJSON(w, http.StatusOK, doc)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

func (fs *FakeServer) handleTenantsCRUD(w http.ResponseWriter, r *http.Request) {
	segments := extractPathSegments(r.URL.Path, "/tenant/tenants")

	if len(segments) == 0 {
		// /tenant/tenants (collection)
		switch r.Method {
		case http.MethodGet:
			items := fs.Tenants.List()
			if domain := r.URL.Query().Get("domain"); domain != "" {
				items = slices.DeleteFunc(items, func(item json.RawMessage) bool {
					return getJSONString(item, "domain") != domain
				})
			}
			page := Paginate(r, items)
			writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "tenants", page))

		case http.MethodPost:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			// a second tenant with the domain or the id is a conflict
			id, domain := getJSONString(body, "id"), getJSONString(body, "domain")
			for _, item := range fs.Tenants.List() {
				if (domain != "" && getJSONString(item, "domain") == domain) || (id != "" && getJSONString(item, "id") == id) {
					writeError(w, http.StatusConflict, "tenant/conflict", "The tenant exists already")
					return
				}
			}
			if id != "" {
				doc := mergeFields(body, map[string]any{"self": fs.URL() + "/tenant/tenants/" + id})
				fs.Tenants.CreateWithID(id, doc)
				writeJSON(w, http.StatusCreated, doc)
				return
			}
			_, doc := fs.Tenants.Create(body, fs.URL()+"/tenant/tenants")
			writeJSON(w, http.StatusCreated, doc)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	tenantID := segments[0]

	// /tenant/tenants/{id}/trusted-certificates-pop/{fingerprint}/...
	if len(segments) >= 2 && segments[1] == "trusted-certificates-pop" {
		fs.handleTrustedCertificatesPop(w, r, tenantID, segments[2:])
		return
	}

	// /tenant/tenants/{id}/trusted-certificates
	if len(segments) >= 2 && segments[1] == "trusted-certificates" {
		fs.handleTrustedCertificates(w, r, tenantID, segments[2:])
		return
	}

	// /tenant/tenants/{id}/applications and /tenant/tenants/{id}/applications/{appId}
	if len(segments) >= 2 && segments[1] == "applications" {
		switch r.Method {
		case http.MethodGet:
			items := fs.Applications.List()
			page := Paginate(r, items)
			writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "applications", page))
		case http.MethodPost:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, body)
		case http.MethodDelete:
			writeNoContent(w)
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// /tenant/tenants/{id}/tfa
	if len(segments) >= 2 && segments[1] == "tfa" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, marshalJSON(map[string]any{
				"strategy":       "SMS",
				"tfaEnforced":    false,
				"lastTfaRequest": "",
			}))
		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, body)
		case http.MethodDelete:
			writeNoContent(w)
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// any other sub-path must not reach the tenant itself
	if len(segments) >= 2 {
		writeUnrouted(w, "tenant")
		return
	}

	// /tenant/tenants/{id}
	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.Tenants.Get(tenantID)
		if !ok {
			writeNotFound(w, "tenant")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, ok := fs.Tenants.Update(tenantID, body)
		if !ok {
			writeNotFound(w, "tenant")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodDelete:
		if !fs.Tenants.Delete(tenantID) {
			writeNotFound(w, "tenant")
			return
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

func (fs *FakeServer) handleTenantOptions(w http.ResponseWriter, r *http.Request) {
	segments := extractPathSegments(r.URL.Path, "/tenant/options")

	if len(segments) == 0 {
		// /tenant/options (collection)
		switch r.Method {
		case http.MethodGet:
			items := fs.TenantOptions.List()
			page := Paginate(r, items)
			writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "options", page))

		case http.MethodPost:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			category := getJSONString(body, "category")
			key := getJSONString(body, "key")
			compID := category + "/" + key
			body = mergeFields(body, map[string]any{
				"self": fs.URL() + "/tenant/options/" + compID,
			})
			fs.TenantOptions.CreateWithID(compID, body)
			writeJSON(w, http.StatusOK, body)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	if len(segments) == 1 {
		// /tenant/options/{category}
		category := segments[0]
		switch r.Method {
		case http.MethodGet:
			// Return flat key:value map for the category
			result := map[string]any{}
			for _, doc := range fs.TenantOptions.List() {
				if getJSONString(doc, "category") == category {
					result[getJSONString(doc, "key")] = getJSONString(doc, "value")
				}
			}
			writeJSON(w, http.StatusOK, marshalJSON(result))
		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			// Body is a flat map like {"prop1":"value1","prop2":"value2"}
			var kvPairs map[string]string
			json.Unmarshal(body, &kvPairs)
			for k, v := range kvPairs {
				compID := category + "/" + k
				optDoc := marshalJSON(map[string]any{
					"category": category,
					"key":      k,
					"value":    v,
					"self":     fs.URL() + "/tenant/options/" + compID,
				})
				fs.TenantOptions.CreateWithID(compID, optDoc)
			}
			// Return flat key:value map
			result := map[string]any{}
			for _, doc := range fs.TenantOptions.List() {
				if getJSONString(doc, "category") == category {
					result[getJSONString(doc, "key")] = getJSONString(doc, "value")
				}
			}
			writeJSON(w, http.StatusOK, marshalJSON(result))
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// .../{key}/editable is the only sub-path of an option
	if len(segments) > 2 && !(len(segments) == 3 && segments[2] == "editable" && r.Method == http.MethodPut) {
		writeUnrouted(w, "option")
		return
	}

	// /tenant/options/{category}/{key}
	compID := segments[0] + "/" + segments[1]

	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.TenantOptions.Get(compID)
		if !ok {
			writeNotFound(w, "option")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, ok := fs.TenantOptions.Update(compID, body)
		if !ok {
			// Create on PUT if not exists
			body = mergeFields(body, map[string]any{
				"self": fs.URL() + "/tenant/options/" + compID,
			})
			fs.TenantOptions.CreateWithID(compID, body)
			doc = body
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodDelete:
		if !fs.TenantOptions.Delete(compID) {
			writeNotFound(w, "option")
			return
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

func (fs *FakeServer) handleSystemOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}

	// GET /tenant/system/options/{category}/{key}
	path := strings.TrimPrefix(r.URL.Path, "/tenant/system/options")
	path = strings.TrimPrefix(path, "/")
	if path != "" {
		// Lookup by category/key
		doc, ok := fs.SystemOptions.Get(path)
		if !ok {
			writeNotFound(w, "option")
			return
		}
		writeJSON(w, http.StatusOK, doc)
		return
	}

	// List all system options
	items := fs.SystemOptions.List()
	resp := marshalJSON(map[string]any{
		"options": items,
		"self":    fs.URL() + "/tenant/system/options",
		"statistics": map[string]int{
			"currentPage":   1,
			"pageSize":      len(items),
			"totalPages":    1,
			"totalElements": len(items),
		},
	})
	writeJSON(w, http.StatusOK, resp)
}

func (fs *FakeServer) handleLoginOptions(w http.ResponseWriter, r *http.Request) {
	// Route the sub-resources (.../{typeOrId}/accessMappings|inventoryAccessMappings|restrict)
	// before the base login-option CRUD.
	segments := extractPathSegments(r.URL.Path, "/tenant/loginOptions")
	if len(segments) >= 2 {
		typeOrID := segments[0]
		var itemID string
		if len(segments) >= 3 {
			itemID = segments[2]
		}
		switch segments[1] {
		case "accessMappings":
			fs.handleLoginOptionMappings(w, r, fs.accessMappingStore(typeOrID), "accessMappings", itemID)
			return
		case "inventoryAccessMappings":
			fs.handleLoginOptionMappings(w, r, fs.inventoryAccessMappingStore(typeOrID), "inventoryAccessMappings", itemID)
			return
		case "restrict":
			fs.handleLoginOptionRestrict(w, r, typeOrID)
			return
		}
	}

	if writeUnroutedSubPath(w, r.URL.Path, "/tenant/loginOptions", "loginOption") {
		return
	}
	id := extractID(r.URL.Path, "/tenant/loginOptions")

	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.LoginOptions.Get(id)
			if !ok {
				writeNotFound(w, "loginOption")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			doc, ok := fs.LoginOptions.Update(id, body)
			if !ok {
				writeNotFound(w, "loginOption")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.LoginOptions.Delete(id) {
				writeNotFound(w, "loginOption")
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := fs.LoginOptions.List()
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "loginOptions", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		_, doc := fs.LoginOptions.Create(body, fs.URL()+"/tenant/loginOptions")
		writeJSON(w, http.StatusCreated, doc)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

func (fs *FakeServer) handleTenantStatistics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}

	path := r.URL.Path

	// /tenant/statistics/allTenantsSummary answers a plain JSON array with one
	// summary per tenant (SummaryAllTenantsUsageStatisticsCollection), not a
	// collection envelope.
	if strings.HasSuffix(path, "/allTenantsSummary") {
		summary := marshalJSON(map[string]any{
			"alarmsCreatedCount":       0,
			"alarmsUpdatedCount":       0,
			"deviceCount":              1,
			"deviceEndpointCount":      0,
			"deviceRequestCount":       0,
			"deviceWithChildrenCount":  0,
			"eventsCreatedCount":       0,
			"eventsUpdatedCount":       0,
			"inventoriesCreatedCount":  5,
			"inventoriesUpdatedCount":  0,
			"measurementsCreatedCount": 0,
			"operationsCreatedCount":   0,
			"operationsUpdatedCount":   0,
		})
		writeJSON(w, http.StatusOK, marshalJSON([]json.RawMessage{summary}))
		return
	}

	if strings.HasSuffix(path, "/summary") {
		resp := marshalJSON(map[string]any{
			"self":                    fs.URL() + path,
			"day":                     "2024-01-01",
			"deviceCount":             1,
			"requestCount":            42,
			"storageSize":             1024,
			"inventoriesCreatedCount": 5,
		})
		writeJSON(w, http.StatusOK, resp)
		return
	}

	// /tenant/statistics — collection of daily stats
	day := marshalJSON(map[string]any{
		"day":                     "2024-01-01",
		"deviceCount":             1,
		"requestCount":            42,
		"storageSize":             1024,
		"inventoriesCreatedCount": 5,
	})
	items := []json.RawMessage{day}
	page := Paginate(r, items)
	writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "usageStatistics", page))
}

func (fs *FakeServer) handleTrustedCertificates(w http.ResponseWriter, r *http.Request, tenantID string, rest []string) {
	if len(rest) == 0 {
		// /tenant/tenants/{id}/trusted-certificates
		switch r.Method {
		case http.MethodGet:
			items := fs.TrustedCerts.List()

			// Filter by certificateAuthority query param
			if caStr := r.URL.Query().Get("certificateAuthority"); caStr == "true" {
				var filtered []json.RawMessage
				for _, item := range items {
					if getJSONString(item, "tenantCertificateAuthority") == "true" {
						filtered = append(filtered, item)
					}
				}
				items = filtered
			}

			page := Paginate(r, items)
			writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "certificates", page))

		case http.MethodPost:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			// The fingerprint is the SHA-1 of the DER of the certificate. A body
			// without a readable certificate gets a stable one from its text.
			fingerprint := certificateFingerprint(getJSONString(body, "certInPemFormat"))
			if fingerprint == "" {
				fingerprint = getJSONString(body, "fingerprint")
			}
			if fingerprint == "" {
				fingerprint = fmt.Sprintf("%x", sha1.Sum([]byte(getJSONString(body, "certInPemFormat")))) // NOSONAR: the Cumulocity fingerprint is the SHA-1 thumbprint, not a security hash
			}
			if _, ok := fs.TrustedCerts.Get(fingerprint); ok {
				writeError(w, http.StatusConflict, "security/duplicateCertificate", "The certificate is trusted already")
				return
			}
			body = mergeFields(body, map[string]any{"fingerprint": fingerprint})
			// Use fingerprint as the ID
			body = mergeFields(body, map[string]any{
				"self": fs.URL() + "/tenant/tenants/" + tenantID + "/trusted-certificates/" + fingerprint,
				"proofOfPossessionUnsignedVerificationCode":    "proof-verification-code-" + fingerprint[:8],
				"proofOfPossessionValid":                       false,
				"proofOfPossessionVerificationCodeUsableUntil": "2099-01-01T00:00:00Z",
			})
			fs.TrustedCerts.CreateWithID(fingerprint, body)
			writeJSON(w, http.StatusCreated, body)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	certID := rest[0]

	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.TrustedCerts.Get(certID)
		if !ok {
			writeNotFound(w, "certificate")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, ok := fs.TrustedCerts.Update(certID, body)
		if !ok {
			writeNotFound(w, "certificate")
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodDelete:
		if !fs.TrustedCerts.Delete(certID) {
			writeNotFound(w, "certificate")
			return
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleOAuth handles /tenant/oauth/* endpoints (token creation).
func (fs *FakeServer) handleOAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}

	// Parse form data
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", "Invalid form data")
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	// Simple credential check — accept the seeded admin user.
	if username != "admin" || password != "admin-pass" {
		writeError(w, http.StatusUnauthorized, "security/Unauthorized", "Invalid credentials") //nolint:misspell
		return
	}

	// Return a fake OAI-Secure token (JWT with sub, ten, xsrfToken claims, and
	// iat/nbf/exp so that clients can check when it expires, like a real token)
	const expiresIn = 604800
	now := time.Now()
	b64 := base64.RawURLEncoding
	header := b64.EncodeToString([]byte(`{"alg":"RS256"}`))
	claims, _ := json.Marshal(map[string]any{
		"sub":       "admin",
		"ten":       fs.tenantID(),
		"xsrfToken": "fakeXSRFToken123",
		"iss":       "http://localhost",
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"exp":       now.Add(expiresIn * time.Second).Unix(),
	})
	writeJSON(w, http.StatusOK, marshalJSON(map[string]any{
		"access_token": header + "." + b64.EncodeToString(claims) + ".fakesig",
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
	}))
}

// handleTrustedCertificatesPop handles /tenant/tenants/{id}/trusted-certificates-pop/{fingerprint}/...
func (fs *FakeServer) handleTrustedCertificatesPop(w http.ResponseWriter, r *http.Request, tenantID string, rest []string) {
	if len(rest) < 2 {
		writeError(w, http.StatusNotFound, "general/notFound", "Endpoint not found")
		return
	}
	fingerprint := rest[0]
	action := rest[1]

	cert, ok := fs.TrustedCerts.Get(fingerprint)
	if !ok {
		writeNotFound(w, "certificate")
		return
	}

	switch action {
	case "verification-code":
		// POST /tenant/tenants/{id}/trusted-certificates-pop/{fingerprint}/verification-code
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
			return
		}
		// Return cert with a fresh verification code
		doc := mergeFields(cert, map[string]any{
			"proofOfPossessionUnsignedVerificationCode":    "proof-verification-code-" + fingerprint[:8],
			"proofOfPossessionVerificationCodeUsableUntil": "2099-01-01T00:00:00Z",
		})
		fs.TrustedCerts.Update(fingerprint, doc)
		writeJSON(w, http.StatusOK, doc)

	case "pop":
		// POST /tenant/tenants/{id}/trusted-certificates-pop/{fingerprint}/pop
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
			return
		}
		// Accept any signed verification code and mark as valid
		doc := mergeFields(cert, map[string]any{
			"proofOfPossessionValid": true,
		})
		fs.TrustedCerts.Update(fingerprint, doc)
		writeJSON(w, http.StatusOK, doc)

	default:
		writeError(w, http.StatusNotFound, "general/notFound", "Endpoint not found: "+action)
	}
}

// handleCertificateRevocationList handles /tenant/trusted-certificates/settings/crl
func (fs *FakeServer) handleCertificateRevocationList(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// Return a minimal DER-encoded CRL
		w.Header().Set("Content-Type", "application/pkix-crl")
		w.WriteHeader(http.StatusOK)
		// Minimal ASN.1 CRL structure (empty revocation list)
		// This is a DER-encoded X.509 CRL with no revoked certs
		crl := fs.generateMinimalCRL()
		w.Write(crl)

	case http.MethodPut:
		// Accept CRL additions (JSON or multipart)
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

func (fs *FakeServer) generateMinimalCRL() []byte {
	// Generate a proper self-signed CRL using Go's crypto libraries
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil
	}
	now := time.Now()
	issuerTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "Fake CA",
		},
		NotBefore: now.Add(-time.Hour),
		NotAfter:  now.Add(24 * 365 * time.Hour),
		IsCA:      true,
		KeyUsage:  x509.KeyUsageCRLSign | x509.KeyUsageCertSign,
	}
	issuerDER, err := x509.CreateCertificate(rand.Reader, issuerTemplate, issuerTemplate, &key.PublicKey, key)
	if err != nil {
		return nil
	}
	issuer, err := x509.ParseCertificate(issuerDER)
	if err != nil {
		return nil
	}
	template := &x509.RevocationList{
		Number:     big.NewInt(1),
		ThisUpdate: now,
		NextUpdate: now.Add(24 * time.Hour),
	}
	crlBytes, err := x509.CreateRevocationList(rand.Reader, template, issuer, key)
	if err != nil {
		return nil
	}
	return crlBytes
}

// handleCertificateAuthority handles POST /certificate-authority, which
// creates the tenant's CA certificate (409 when one exists), and POST
// /certificate-authority/renew.
func (fs *FakeServer) handleCertificateAuthority(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	var existing json.RawMessage
	for _, item := range fs.TrustedCerts.List() {
		if getJSONString(item, "tenantCertificateAuthority") == "true" {
			existing = item
			break
		}
	}
	renew := strings.HasSuffix(r.URL.Path, "/renew")
	switch {
	case existing != nil && !renew:
		writeError(w, http.StatusConflict, "certificate/alreadyExists", "Certificate authority already exists")
		return
	case existing == nil && renew:
		writeNotFound(w, "certificate authority")
		return
	case existing != nil:
		fs.TrustedCerts.Delete(getJSONString(existing, "fingerprint"))
	}
	// A stable-looking, 40 hex digit fingerprint (like a SHA-1 one); not used for security.
	fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(time.Now().String())))[:40]
	doc := marshalJSON(map[string]any{
		"fingerprint":                fingerprint,
		"name":                       "Tenant CA Certificate",
		"status":                     "ENABLED",
		"autoRegistrationEnabled":    true,
		"algorithmName":              "RSA",
		"version":                    3,
		"proofOfPossessionValid":     true,
		"tenantCertificateAuthority": true,
		"notBefore":                  time.Now().UTC().Format(time.RFC3339),
		"notAfter":                   time.Now().UTC().AddDate(10, 0, 0).Format(time.RFC3339),
		"self":                       fs.URL() + "/tenant/tenants/" + fs.tenantID() + "/trusted-certificates/" + fingerprint,
	})
	fs.TrustedCerts.CreateWithID(fingerprint, doc)
	writeJSON(w, http.StatusCreated, doc)
}

// certificateFingerprint returns the fingerprint of a certificate given as PEM
// or base64 DER, and "" when it is neither.
func certificateFingerprint(text string) string {
	var der []byte
	if block, _ := pem.Decode([]byte(text)); block != nil {
		der = block.Bytes
	} else {
		der, _ = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	}
	if _, err := x509.ParseCertificate(der); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha1.Sum(der)) // NOSONAR: the Cumulocity fingerprint is the SHA-1 thumbprint, not a security hash
}
