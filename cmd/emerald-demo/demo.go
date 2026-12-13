package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"

	"emerald/internal/api"
	"emerald/internal/document"
	"emerald/internal/schema"
	"emerald/internal/web"
)

const demoActor = "demo@example.test"

func newDemo(ctx context.Context, db *sql.DB, site, token string, definitions ...[]byte) (http.Handler, error) {
	if token == "" || len(definitions) == 0 {
		return nil, errors.New("the demo requires a bearer token and at least one DocType definition")
	}
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		return nil, err
	}
	for _, definition := range definitions {
		if err := syncer.SyncDocType(ctx, site, definition); err != nil {
			return nil, err
		}
	}

	authenticate := func(r *http.Request, _ string) (string, error) {
		supplied := r.Header.Get("Authorization")
		if subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+token)) != 1 {
			return "", api.ErrUnauthenticated
		}
		return demoActor, nil
	}
	return web.NewServer(map[string]web.Site{
		site: {
			Database: db,
			ReadPolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{Allowed: doc["owner"] == actor}, nil
			},
			CreatePolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (document.CreateAccess, error) {
				return document.CreateAccess{Allowed: actor == demoActor}, nil
			},
			FormPolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (bool, error) {
				return actor == demoActor, nil
			},
		},
	}, authenticate)
}
