package httpcore

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
)

// pathPlaceholder matches a {name} placeholder of a request path template.
var pathPlaceholder = regexp.MustCompile(`\{([A-Za-z0-9_.-]+)\}`)

// emptyPathParamExceptions lists the path parameters which may be empty or
// unresolved when the request is validated, with the reason. {tenantId} is the
// one the client fills later (looked up on first need, see
// api.middlewareClientTenant); an empty value is removed by a middleware.
// Every entry is permanent.
var emptyPathParamExceptions = map[string]string{
	core.PathParamTenantID: "permanent: the client fills the tenant of the credentials, looking it up when it is not known",
}

// validate checks the request before it is sent: no path parameter value is
// empty (or only whitespace), and the path template holds no {name}
// placeholder without a value. It returns an error for which
// errors.Is(err, core.ErrEmptyID) is true, so that a call with an empty id
// fails before a request is sent or reported to a dry-run handler (instead of
// addressing the collection URL, which can delete or list everything).
//
// It is not generic, so it adds nothing to the compile cost of the services.
func (r *TryRequest) validate() error {
	if r == nil || r.Request == nil {
		return nil
	}
	method, template := r.Request.Method, r.Request.URL
	names := make([]string, 0, len(r.Request.PathParams))
	for name := range r.Request.PathParams {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := emptyPathParamExceptions[name]; ok {
			continue
		}
		if blankPathParam(r.Request.PathParams[name]) {
			return emptyIDError(name, method, template)
		}
	}
	path, _, _ := strings.Cut(template, "?")
	for _, m := range pathPlaceholder.FindAllStringSubmatch(path, -1) {
		name := m[1]
		if _, ok := emptyPathParamExceptions[name]; ok {
			continue
		}
		if _, set := r.Request.PathParams[name]; !set {
			return emptyIDError(name, method, template)
		}
	}
	return nil
}

// blankPathParam reports whether the value of a path parameter is empty or only
// whitespace. SetPathParam escapes the value, so " " arrives as "%20".
func blankPathParam(v string) bool {
	if u, err := url.PathUnescape(v); err == nil {
		v = u
	}
	return strings.TrimSpace(v) == ""
}

func emptyIDError(name, method, template string) error {
	return fmt.Errorf("%w: path parameter %q of %s %s", core.ErrEmptyID, name, method, template)
}
