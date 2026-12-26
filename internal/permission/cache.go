package permission

import (
	"context"
	"database/sql"
	"encoding/json"
)

const rolesHash = "roles"
const userPermissionsHash = "user_permissions"

// ReviseUser invalidates permission inputs alongside a saved User document.
func (engine *Engine) ReviseUser(ctx context.Context, tx *sql.Tx, user string) error {
	return revisePermissionCache(ctx, tx, user, true)
}

// EvictUser clears the committed User's superseded cache entries.
func (engine *Engine) EvictUser(ctx context.Context, user string) {
	engine.evictPermissionCache(ctx, user, true)
}

type cacheEntry[T any] struct {
	Revision string `json:"revision"`
	Values   []T    `json:"values"`
}

// cachedPermissions supplies a candidate whose revision still needs to be checked by PostgreSQL.
func cachedPermissions[T any](ctx context.Context, engine *Engine, hash, actor string) cacheEntry[T] {
	var entry cacheEntry[T]
	if engine.cache != nil {
		value := engine.cache.HGet(ctx, hash, actor)
		if json.Unmarshal([]byte(value), &entry) != nil || entry.Values == nil {
			return cacheEntry[T]{}
		}
	}
	return entry
}

// permissionValues returns a validated entry or fills Redis from the same SQL snapshot as the revision.
func permissionValues[T any](ctx context.Context, engine *Engine, hash, actor string, entry cacheEntry[T], revision string, rows []byte) ([]T, error) {
	if revision == entry.Revision && entry.Values != nil {
		return entry.Values, nil
	}
	var values []T
	if err := json.Unmarshal(rows, &values); err != nil {
		return nil, err
	}
	if engine.cache != nil {
		payload, err := json.Marshal(cacheEntry[T]{Revision: revision, Values: values})
		if err != nil {
			return nil, err
		}
		engine.cache.HSet(ctx, hash, actor, string(payload))
	}
	return values, nil
}

// permissionRevision resolves the actor's revisions, falling back to the site's
// initial revisions until that actor's first permission change.
const permissionRevision = `
	SELECT COALESCE(actor.roles, initial.roles)::text AS roles,
	       COALESCE(actor.user_permissions, initial.user_permissions)::text AS user_permissions
	FROM emerald_permission_cache_revision initial
	LEFT JOIN emerald_permission_cache_revision actor ON actor.actor = subject.actor
	WHERE initial.actor = ''
`

// revisePermissionCache changes the inputs' identity in the same transaction as
// the authoring operation. UUIDs avoid reusing revisions after rollback or a site rebuild.
func revisePermissionCache(ctx context.Context, tx *sql.Tx, actor string, rolesChanged bool) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO emerald_permission_cache_revision (actor, roles, user_permissions)
		SELECT $1, CASE WHEN $2 THEN gen_random_uuid() ELSE roles END, gen_random_uuid()
		FROM emerald_permission_cache_revision WHERE actor = ''
		ON CONFLICT (actor) DO UPDATE SET
		    roles = CASE WHEN $2 THEN EXCLUDED.roles ELSE emerald_permission_cache_revision.roles END,
		    user_permissions = EXCLUDED.user_permissions
	`, actor, rolesChanged)
	return err
}

// evictPermissionCache discards superseded entries after commit. The revision
// check also rejects stale entries from concurrent fills and failed Redis calls.
func (engine *Engine) evictPermissionCache(ctx context.Context, actor string, rolesChanged bool) {
	if engine.cache == nil {
		return
	}
	if rolesChanged {
		engine.cache.HDel(ctx, rolesHash, actor)
	}
	engine.cache.HDel(ctx, userPermissionsHash, actor)
}
