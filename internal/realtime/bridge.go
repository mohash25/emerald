// Package realtime connects the Emerald HTTP server to its Socket.IO process.
package realtime

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"time"

	"emerald/internal/document"

	"github.com/redis/go-redis/v9"
)

// Bridge proxies Socket.IO connections and sends committed document events.
type Bridge struct {
	key     string
	proxy   *httputil.ReverseProxy
	redis   *redis.Client
	channel string
}

// NewBridge binds a loopback Socket.IO process to this framework server.
func NewBridge(port int, key, redisURL, channel string) (*Bridge, error) {
	if port < 1 || port > 65535 || len(key) < 32 {
		return nil, errors.New("realtime requires a loopback port and a shared key of at least 32 bytes")
	}
	target := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}
	if channel == "" {
		channel = "emerald:realtime:events"
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, errors.New("invalid realtime Redis URL")
	}
	options.ContextTimeoutEnabled = true
	options.MaxRetries = -1
	bridge := &Bridge{key: key, redis: redis.NewClient(options), channel: channel}
	bridge.proxy = &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(target)
		request.Out.Host = request.In.Host
		request.Out.Header.Set("X-Emerald-Realtime-Key", key)
		request.Out.Header.Del("Authorization")
	}}
	return bridge, nil
}

// Close releases the Redis connections owned by the bridge.
func (bridge *Bridge) Close() error {
	return bridge.redis.Close()
}

// Trusted identifies an authorization callback from the realtime process.
func (bridge *Bridge) Trusted(r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Emerald-Realtime-Key")), []byte(bridge.key)) == 1
}

// ServeHTTP forwards the Socket.IO endpoint and browser client on the site's origin.
func (bridge *Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/socket.io/" && r.URL.Path != "/socket.io/socket.io.js" {
		http.NotFound(w, r)
		return
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != scheme+"://"+r.Host {
		http.Error(w, "Invalid origin", http.StatusForbidden)
		return
	}
	bridge.proxy.ServeHTTP(w, r)
}

// DocumentNotifier binds committed document notifications to the selected site.
func (bridge *Bridge) DocumentNotifier(site string, listEnabled bool) document.NotifyUpdate {
	return func(ctx context.Context, change document.Change) {
		if !change.Modified.IsZero() {
			event := DocumentUpdate{Site: site, DocType: change.Doctype, Name: change.Name, Modified: change.Modified}
			if err := bridge.Publish(ctx, event); err != nil {
				log.Printf("publish realtime update: %v", err)
			}
		}
		if listEnabled && !change.ReadOnly {
			event := ListUpdate{DocType: change.Doctype, Name: change.Name, User: change.Actor}
			if err := bridge.PublishList(ctx, site, change.Owner, event); err != nil {
				log.Printf("publish realtime list update: %v", err)
			}
		}
	}
}

// DocumentUpdate contains the public notification fields and its site scope.
type DocumentUpdate struct {
	Site     string    `json:"-"`
	DocType  string    `json:"doctype"`
	Name     string    `json:"name"`
	Modified time.Time `json:"modified"`
}

// Publish delivers a committed update with a bounded wait. A caller can report
// transport failure independently of the already-committed write.
func (bridge *Bridge) Publish(ctx context.Context, update DocumentUpdate) error {
	return bridge.publish(ctx, envelope{
		Event: "doc_update", Namespace: update.Site,
		Room: "doc:" + update.DocType + "/" + update.Name, Message: update,
	})
}

// ListUpdate matches the browser notification payload used by Frappe.
type ListUpdate struct {
	DocType string `json:"doctype"`
	Name    string `json:"name"`
	User    string `json:"user"`
}

// PublishList routes a committed change to the DocType room. Owner is private
// routing data for the sidecar's owner-only permission check.
func (bridge *Bridge) PublishList(ctx context.Context, site, owner string, update ListUpdate) error {
	return bridge.publish(ctx, envelope{
		Event: "list_update", Namespace: site,
		Room: "doctype:" + update.DocType, Owner: owner, Message: update,
	})
}

type envelope struct {
	Event     string `json:"event"`
	Namespace string `json:"namespace"`
	Room      string `json:"room"`
	Owner     string `json:"owner,omitempty"`
	Message   any    `json:"message"`
}

// publish serializes the envelope and bounds Redis delivery independently of request cancellation.
func (bridge *Bridge) publish(ctx context.Context, event envelope) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	return bridge.redis.Publish(publishCtx, bridge.channel, payload).Err()
}
