package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const passwordRounds = 600000

var passwordEncoding = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789./").WithPadding(base64.NoPadding)

// HashPassword creates a salted hash in Frappe's Passlib PBKDF2-SHA256 format.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash, err := pbkdf2.Key(sha256.New, password, salt, passwordRounds, sha256.Size)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$pbkdf2-sha256$%d$%s$%s", passwordRounds, passwordEncoding.EncodeToString(salt), passwordEncoding.EncodeToString(hash)), nil
}

// matchesPassword verifies the credential using the parameters in its stored hash.
func matchesPassword(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "pbkdf2-sha256" {
		return false
	}
	rounds, err := strconv.Atoi(parts[2])
	if err != nil || rounds < 1 || rounds > 2000000 {
		return false
	}
	salt, saltErr := passwordEncoding.DecodeString(parts[3])
	expected, hashErr := passwordEncoding.DecodeString(parts[4])
	if saltErr != nil || hashErr != nil || len(salt) < 8 || len(salt) > 64 || len(expected) != sha256.Size {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, rounds, sha256.Size)
	return err == nil && subtle.ConstantTimeCompare(actual, expected) == 1
}

// InsertPassword associates an initial password hash with a new User.
func InsertPassword(ctx context.Context, tx *sql.Tx, user, hash string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO "__Auth" (doctype, name, fieldname, password, encrypted)
		VALUES ('User', $1, 'password', $2, 0)
	`, user, hash)
	return err
}
