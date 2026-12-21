package document

import (
	"context"
	"time"
)

// Change is the information a transport needs after a document write commits.
type Change struct {
	Doctype, Name, Actor, Owner string
	Modified                    time.Time
	ReadOnly                    bool
}

// NotifyUpdate sends a committed document change to the configured transport.
type NotifyUpdate func(context.Context, Change)

// notifyUpdate packages a committed record change for the site's configured transport.
func (reader *Reader) notifyUpdate(ctx context.Context, actor string, doc Document, readOnly bool) {
	if reader.notify == nil {
		return
	}
	doctype, _ := doc["doctype"].(string)
	name, _ := doc["name"].(string)
	owner, _ := doc["owner"].(string)
	modified, _ := doc["modified"].(time.Time)
	reader.notify(ctx, Change{Doctype: doctype, Name: name, Actor: actor, Owner: owner, Modified: modified, ReadOnly: readOnly})
}
