// Package realtime connects the Emerald HTTP server to its Socket.IO process.
package realtime

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"time"
)

// Bridge proxies Socket.IO connections and sends committed document events.
type Bridge struct {
	target *url.URL
	key    string
	proxy  *httputil.ReverseProxy
}

// NewBridge binds a loopback Socket.IO process to this framework server.
func NewBridge(port int, key string) (*Bridge, error) {
	if port < 1 || port > 65535 || len(key) < 32 {
		return nil, errors.New("realtime requires a loopback port and a shared key of at least 32 bytes")
	}
	target := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}
	bridge := &Bridge{target: target, key: key}
	bridge.proxy = &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(target)
		request.Out.Host = request.In.Host
		request.Out.Header.Set("X-Emerald-Realtime-Key", key)
		request.Out.Header.Del("Authorization")
	}}
	return bridge, nil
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
	Site     string    `json:"site"`
	DocType  string    `json:"doctype"`
	Name     string    `json:"name"`
	Modified time.Time `json:"modified"`
}

// Publish delivers a committed update with a bounded wait. A caller can report
// transport failure independently of the already-committed write.
func (bridge *Bridge) Publish(ctx context.Context, update DocumentUpdate) error {
	payload, err := json.Marshal(update)
	if err != nil {
		return err
	}
	target := bridge.target.ResolveReference(&url.URL{Path: "/publish"})
	request, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("X-Emerald-Realtime-Key", bridge.key)
	request.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		return fmt.Errorf("realtime publish returned HTTP %d", response.StatusCode)
	}
	return nil
}
