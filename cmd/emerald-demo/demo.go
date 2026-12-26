package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"emerald/internal/document"
	"emerald/internal/permission"
	"emerald/internal/realtime"
	"emerald/internal/schema"
	"emerald/internal/session"
	"emerald/internal/web"

	"github.com/redis/go-redis/v9"
)

const demoActor = "demo@example.test"
const demoReader = "purchaser@example.test"

// newDemo builds the single-account demo used by the basic document and Desk fixtures.
func newDemo(ctx context.Context, db *sql.DB, site, token string, bridge *realtime.Bridge, definitions ...[]byte) (http.Handler, error) {
	return buildDemo(ctx, db, site, token, "", bridge, definitions...)
}

// buildDemo builds the demo with PostgreSQL permission reads for fixtures that have no Redis cache.
func buildDemo(ctx context.Context, db *sql.DB, site, token, readerToken string, bridge *realtime.Bridge, definitions ...[]byte) (http.Handler, error) {
	return buildDemoWithCache(ctx, db, site, token, readerToken, bridge, nil, definitions...)
}

// buildDemoWithCache synchronizes the site and wires its authentication, permissions, and Desk.
func buildDemoWithCache(ctx context.Context, db *sql.DB, site, token, readerToken string, bridge *realtime.Bridge, client *redis.Client, definitions ...[]byte) (http.Handler, error) {
	if token == "" || len(definitions) == 0 {
		return nil, errors.New("the demo requires a bearer token and at least one DocType definition")
	}
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		return nil, err
	}
	var permissions *permission.Engine
	if readerToken != "" {
		if readerToken == token {
			return nil, errors.New("the permission demo requires a separate reader token")
		}
		if err := syncer.BootstrapPermissions(ctx); err != nil {
			return nil, err
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO "tabUser" (name, email) VALUES ($1, $1), ($2, $2)
			ON CONFLICT (name) DO NOTHING
		`, demoActor, demoReader); err != nil {
			return nil, err
		}
		permissions, err = permission.NewCachedEngine(ctx, site, db, demoActor, client)
		if err != nil {
			return nil, err
		}
	}
	for _, definition := range definitions {
		if err := syncer.SyncDocType(ctx, definition); err != nil {
			return nil, err
		}
	}

	store, err := session.NewStore(ctx, db, time.Hour)
	if err != nil {
		return nil, err
	}
	browser := &demoBrowserSessions{site: site, token: token, readerToken: readerToken, store: store}
	router, err := web.NewServer(map[string]web.Site{
		site: {
			Database:    db,
			Realtime:    bridge,
			Permissions: permissions,
			ReadPolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{Allowed: doc["owner"] == actor}, nil
			},
			ListPolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (document.ListAccess, error) {
				return document.ListAccess{Allowed: actor == demoActor, OwnerOnly: true}, nil
			},
			DeletePolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (bool, error) {
				return actor == demoActor && doc["owner"] == actor, nil
			},
			UpdatePolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.UpdateAccess, error) {
				return document.UpdateAccess{Allowed: actor == demoActor && doc["owner"] == actor}, nil
			},
			CreatePolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (document.CreateAccess, error) {
				return document.CreateAccess{Allowed: actor == demoActor}, nil
			},
			FormPolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (bool, error) {
				return actor == demoActor, nil
			},
			AuthorPolicy: func(_ context.Context, _ *sql.Tx, _, actor string) (bool, error) {
				return actor == demoActor, nil
			},
		},
	}, browser.authenticate)
	if err != nil {
		return nil, err
	}
	return browser.routes(router), nil
}
