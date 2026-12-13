package web

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"emerald/internal/api"
	"emerald/internal/document"

	"github.com/gin-gonic/gin"
)

// Site binds a configured host to its PostgreSQL database and document policy.
// The caller owns the database handle and its lifetime.
type Site struct {
	Database   *sql.DB
	ReadPolicy document.ReadPolicy
}

// AuthenticateRequest establishes the actor for a request on the selected
// site. Return api.ErrUnauthenticated when credentials are missing or invalid.
type AuthenticateRequest func(r *http.Request, site string) (actor string, err error)

// NewServer mounts named resource reads in Gin. The sites map is keyed by
// site hostname. Each site uses a separate PostgreSQL database.
func NewServer(sites map[string]Site, authenticate AuthenticateRequest) (*gin.Engine, error) {
	if len(sites) == 0 || authenticate == nil {
		return nil, errors.New("web server requires configured sites and an authenticator")
	}

	readers := make(map[string]*document.Reader, len(sites))
	databases := make(map[*sql.DB]string, len(sites))
	for host, config := range sites {
		site := requestHostname(host)
		if site == "" || strings.ContainsAny(site, " /\\\t\r\n") {
			return nil, fmt.Errorf("invalid site hostname %q", host)
		}
		if _, exists := readers[site]; exists {
			return nil, fmt.Errorf("duplicate site hostname %q", site)
		}
		reader, err := document.NewReader(site, config.Database, config.ReadPolicy)
		if err != nil {
			return nil, err
		}
		if other, exists := databases[config.Database]; exists {
			return nil, fmt.Errorf("sites %q and %q share a database handle", other, site)
		}
		databases[config.Database] = site
		readers[site] = reader
	}

	resource := api.NewResourceReadHandler(func(r *http.Request) (api.DocumentRequest, error) {
		// The HTTP host selects the site. Forwarding headers and the actor
		// supplied by authentication cannot override that selection.
		site := requestHostname(r.Host)
		reader, ok := readers[site]
		if !ok {
			return api.DocumentRequest{}, api.ErrUnknownSite
		}
		actor, err := authenticate(r, site)
		if err != nil {
			return api.DocumentRequest{}, err
		}
		return api.DocumentRequest{Site: site, Actor: actor, Reader: reader}, nil
	})
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}
	// Preserve the original URL for the resource handler, which decodes
	// names and handles optional trailing slashes.
	router.UseEscapedPath = true
	router.RedirectTrailingSlash = false
	router.Match([]string{http.MethodGet, http.MethodHead}, "/api/resource/:doctype/*name", gin.WrapH(resource))
	return router, nil
}

func requestHostname(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}
