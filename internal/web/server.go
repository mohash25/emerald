package web

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"emerald/internal/api"
	"emerald/internal/cache"
	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/permission"
	"emerald/internal/realtime"
	"emerald/internal/schema"

	"github.com/gin-gonic/gin"
)

// Site binds a configured host to its PostgreSQL database and document policy.
// The caller owns the database handle and its lifetime.
type Site struct {
	Database     *sql.DB
	ReadPolicy   document.ReadPolicy
	ListPolicy   document.ListPolicy
	UpdatePolicy document.UpdatePolicy
	Realtime     *realtime.Bridge
	DeletePolicy document.DeletePolicy
	CreatePolicy document.CreatePolicy
	FormPolicy   metadata.FormPolicy
	Permissions  *permission.Engine
	AuthorPolicy schema.AuthorPolicy
	Controllers  []document.Controller
}

// AuthenticateRequest establishes the actor for a request on the selected
// site. Return api.ErrUnauthenticated when credentials are missing or invalid.
type AuthenticateRequest func(r *http.Request, site string) (actor string, err error)

// NewServer mounts each site’s configured resource and metadata operations
// in Gin. The map is keyed by site hostname, with a separate database per site.
func NewServer(sites map[string]Site, authenticate AuthenticateRequest) (*gin.Engine, error) {
	if len(sites) == 0 || authenticate == nil {
		return nil, errors.New("web server requires configured sites and an authenticator")
	}

	resources := make(map[string]api.DocumentRequest, len(sites))
	createEnabled, formsEnabled, authoringEnabled, listEnabled, updateEnabled, deleteEnabled, realtimeEnabled := false, false, false, false, false, false, false
	databases := make(map[*sql.DB]string, len(sites))
	for host, config := range sites {
		site := requestHostname(host)
		if site == "" || strings.ContainsAny(site, " /\\\t\r\n") {
			return nil, fmt.Errorf("invalid site hostname %q", host)
		}
		if _, exists := resources[site]; exists {
			return nil, fmt.Errorf("duplicate site hostname %q", site)
		}
		var formFields metadata.FormFieldPolicy
		if config.Permissions != nil {
			if !config.Permissions.BoundTo(site, config.Database) {
				return nil, fmt.Errorf("permission engine does not match site %q", site)
			}
			config.ReadPolicy = config.Permissions.Read
			config.ListPolicy = config.Permissions.List
			config.FormPolicy = config.Permissions.Form
			formFields = config.Permissions.FormFieldAccess
			config.CreatePolicy = config.Permissions.Create
			config.UpdatePolicy = config.Permissions.Update
			config.DeletePolicy = config.Permissions.Delete
		}
		var notify document.NotifyUpdate
		if config.Realtime != nil {
			notify = config.Realtime.DocumentNotifier(site, config.ListPolicy != nil)
		}
		reader, err := document.NewReader(site, config.Database, config.ReadPolicy, notify, config.Controllers...)
		if err != nil {
			return nil, err
		}
		if other, exists := databases[config.Database]; exists {
			return nil, fmt.Errorf("sites %q and %q share a database handle", other, site)
		}
		databases[config.Database] = site
		scope := api.DocumentRequest{Site: site, Reader: reader, Permissions: config.Permissions, ListPolicy: config.ListPolicy, UpdatePolicy: config.UpdatePolicy, Realtime: config.Realtime, DeletePolicy: config.DeletePolicy}
		if config.CreatePolicy != nil {
			scope.Creator, err = document.NewCreator(reader, config.CreatePolicy)
			if err != nil {
				return nil, err
			}
			createEnabled = true
		}
		if config.FormPolicy != nil {
			scope.Forms, err = metadata.NewFormReader(site, config.Database, config.FormPolicy, formFields)
			if err != nil {
				return nil, err
			}
			formsEnabled = true
		}
		if config.AuthorPolicy != nil {
			scope.DocTypes, err = schema.NewDocTypeAuthor(site, config.Database, config.AuthorPolicy)
			if err != nil {
				return nil, err
			}
			authoringEnabled = true
		}
		listEnabled = listEnabled || scope.ListPolicy != nil
		updateEnabled = updateEnabled || scope.UpdatePolicy != nil
		deleteEnabled = deleteEnabled || scope.DeletePolicy != nil
		realtimeEnabled = realtimeEnabled || scope.Realtime != nil
		resources[site] = scope
	}

	// Bind the configured site services and authenticate the actor before API dispatch.
	resolve := func(r *http.Request) (api.DocumentRequest, error) {
		// The HTTP host selects the site. Forwarding headers and the actor
		// supplied by authentication cannot override that selection.
		site := requestHostname(r.Host)
		scope, ok := resources[site]
		if !ok {
			return api.DocumentRequest{}, api.ErrUnknownSite
		}
		actor, err := authenticate(r, site)
		if err != nil {
			return api.DocumentRequest{}, err
		}
		scope.Actor = actor
		return scope, nil
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(cache.WithRequestCache(c.Request.Context()))
		c.Next()
	})
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}
	// Preserve the original URL for the resource handler, which decodes
	// names and handles optional trailing slashes.
	router.UseEscapedPath = true
	router.RedirectTrailingSlash = false
	router.Match([]string{http.MethodGet, http.MethodHead}, "/api/resource/:doctype/*name", gin.WrapH(api.NewResourceReadHandler(resolve)))
	if deleteEnabled {
		router.DELETE("/api/resource/:doctype/*name", gin.WrapH(api.NewResourceDeleteHandler(resolve)))
	}
	if updateEnabled {
		router.PUT("/api/resource/:doctype/*name", gin.WrapH(api.NewResourceUpdateHandler(resolve)))
	}
	if listEnabled {
		router.GET("/api/resource/:doctype", gin.WrapH(api.NewResourceListHandler(resolve)))
	}
	if createEnabled {
		router.POST("/api/resource/:doctype", gin.WrapH(api.NewResourceCreateHandler(resolve)))
	}
	if authoringEnabled {
		router.GET(api.ChildDocTypeListPath, gin.WrapH(api.NewChildDocTypeListHandler(resolve)))
		router.POST("/api/resource/DocType", gin.WrapH(api.NewDocTypeCreateHandler(resolve)))
	}
	if realtimeEnabled {
		handler := gin.WrapH(api.NewRealtimeHandler(resolve))
		router.GET(api.RealtimeSitePath, handler)
		router.GET(api.RealtimeAuthorizePath, handler)
		router.Match([]string{http.MethodGet, http.MethodPost}, "/socket.io/*path", func(c *gin.Context) {
			scope := resources[requestHostname(c.Request.Host)]
			if scope.Realtime == nil {
				http.NotFound(c.Writer, c.Request)
				return
			}
			scope.Realtime.ServeHTTP(c.Writer, c.Request)
		})
	}
	if listEnabled {
		router.GET(api.LinkSearchPath, gin.WrapH(api.NewLinkSearchHandler(resolve)))
	}
	router.Match([]string{http.MethodGet, http.MethodPut}, api.PermissionsPath, gin.WrapH(api.NewPermissionsHandler(resolve)))
	router.Match([]string{http.MethodGet, http.MethodPut}, api.UserPermissionsPath, gin.WrapH(api.NewUserPermissionsHandler(resolve)))
	shares := gin.WrapH(api.NewShareHandler(resolve))
	router.GET(api.ShareUsersPath, shares)
	router.GET(api.FormDocInfoPath, gin.WrapH(api.NewFormDocInfoHandler(resolve)))
	router.POST(api.ShareAddPath, shares)
	router.POST(api.ShareSetPermissionPath, shares)
	if formsEnabled {
		router.GET(api.FormMetadataPath, gin.WrapH(api.NewFormMetadataHandler(resolve)))
		router.GET(api.DocTypeListPath, gin.WrapH(api.NewDocTypeListHandler(resolve)))
	}
	return router, nil
}

// requestHostname normalizes the configured or requested hostname for site lookup.
func requestHostname(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}
