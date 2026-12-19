// Package realtime connects the Emerald HTTP server to its Socket.IO process.
package realtime

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"time"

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
	payload, err := json.Marshal(struct {
		Event     string         `json:"event"`
		Namespace string         `json:"namespace"`
		Room      string         `json:"room"`
		Message   DocumentUpdate `json:"message"`
	}{
		Event: "doc_update", Namespace: update.Site,
		Room: "doc:" + update.DocType + "/" + update.Name, Message: update,
	})
	if err != nil {
		return err
	}
	publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	return bridge.redis.Publish(publishCtx, bridge.channel, payload).Err()
}
