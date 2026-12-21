package document

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"strings"
	"time"
)

// NewHashName generates Frappe's ten-character hash name for an operation
// without a request trace ID: three clock characters and seven random ones.
func NewHashName() string {
	var prefix [5]byte
	binary.BigEndian.PutUint32(prefix[1:], uint32(time.Now().UnixMilli()/100))
	var random [5]byte
	rand.Read(random[:])
	clock := base32.HexEncoding.EncodeToString(prefix[:])
	suffix := base32.HexEncoding.EncodeToString(random[:])
	return strings.ToLower(clock[len(clock)-3:] + suffix[:7])
}
