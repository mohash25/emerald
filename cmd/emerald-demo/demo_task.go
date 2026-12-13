package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"emerald/internal/api"
	"emerald/internal/database/postgres"
	"emerald/internal/document"
	"emerald/internal/schema"
	"emerald/internal/web"

	"github.com/gin-gonic/gin"
)

const (
	demoDocType = "Demo Task"
	demoActor   = "demo@example.test"
)

// The demo accepts the exact range of its PostgreSQL numeric(21,9) column.
// Reject excess scale before PostgreSQL can round it.
var demoEstimate = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,11})(\.[0-9]{1,9})?$`)

type demoTaskInput struct {
	Title     string      `json:"title"`
	Estimate  json.Number `json:"estimate"`
	Completed int         `json:"completed"`
}

func newDemo(ctx context.Context, db *sql.DB, site, token string, definition []byte) (http.Handler, error) {
	if token == "" {
		return nil, errors.New("the demo requires a bearer token")
	}
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		return nil, err
	}
	if err := syncer.SyncDocType(ctx, site, definition); err != nil {
		return nil, err
	}

	authenticate := func(r *http.Request, _ string) (string, error) {
		supplied := r.Header.Get("Authorization")
		if subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+token)) != 1 {
			return "", api.ErrUnauthenticated
		}
		return demoActor, nil
	}
	router, err := web.NewServer(map[string]web.Site{
		site: {
			Database: db,
			ReadPolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{Allowed: doc["doctype"] == demoDocType && doc["owner"] == actor}, nil
			},
		},
	}, authenticate)
	if err != nil {
		return nil, err
	}
	router.POST("/api/resource/:doctype", func(c *gin.Context) {
		// This route is local to the demo. Apply the same host and actor
		// boundary as the resource reader before allowing an insert.
		host := c.Request.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		if strings.TrimSuffix(strings.ToLower(host), ".") != site || c.Param("doctype") != demoDocType {
			c.JSON(http.StatusNotFound, gin.H{"exc_type": "DoesNotExistError"})
			return
		}
		actor, err := authenticate(c.Request, site)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"exc_type": "AuthenticationError"})
			return
		}
		c.Header("Cache-Control", "no-store")
		createDemoTask(c, db, actor)
	})
	return router, nil
}

func createDemoTask(c *gin.Context, db *sql.DB, actor string) {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	var input demoTaskInput
	var extra json.RawMessage
	if err := decoder.Decode(&input); err != nil || decoder.Decode(&extra) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"exc_type": "ValidationError"})
		return
	}
	if strings.TrimSpace(input.Title) == "" {
		c.JSON(http.StatusExpectationFailed, gin.H{"exc_type": "MandatoryError"})
		return
	}
	if input.Estimate == "" {
		input.Estimate = "0"
	}
	if utf8.RuneCountInString(input.Title) > 140 || strings.ContainsRune(input.Title, '\x00') ||
		(input.Completed != 0 && input.Completed != 1) || !demoEstimate.MatchString(input.Estimate.String()) {
		c.JSON(http.StatusBadRequest, gin.H{"exc_type": "ValidationError"})
		return
	}
	var id [5]byte
	_, _ = rand.Read(id[:])
	name := hex.EncodeToString(id[:])

	ctx := c.Request.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"exc_type": "InternalServerError"})
		return
	}
	defer tx.Rollback()
	// The demo owns this fixed set of writable fields. Identity and owner
	// are supplied by the server, and the response uses public fields only.
	rows, err := postgres.QueryRows(ctx, tx, demoDocType, `
INSERT INTO "tabDemo Task" ("name", "title", "estimate", "completed", "owner", "modified_by", "creation", "modified")
VALUES ($1, $2, $3::numeric, $4, $5, $5, CURRENT_TIMESTAMP AT TIME ZONE 'UTC', CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
RETURNING "name", "title", "estimate", "completed", "owner", "modified_by", "creation", "modified", "docstatus", "idx"`,
		name, input.Title, input.Estimate.String(), input.Completed, actor)
	if err != nil || len(rows) != 1 {
		c.JSON(http.StatusInternalServerError, gin.H{"exc_type": "InternalServerError"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"exc_type": "InternalServerError"})
		return
	}
	rows[0]["doctype"] = demoDocType
	c.JSON(http.StatusOK, gin.H{"data": rows[0]})
}
