package schema

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var (
	// ErrAuthoringDenied reports a rejected DocType creation policy.
	ErrAuthoringDenied = errors.New("DocType creation denied")
	// ErrInvalidDraft reports an invalid custom DocType definition.
	ErrInvalidDraft = errors.New("invalid DocType draft")
	// ErrRepeatedField reports two draft fields with the same name.
	ErrRepeatedField = errors.New("duplicate DocType field name")
	// ErrDocTypeExists reports an existing definition that authoring must preserve.
	ErrDocTypeExists = errors.New("DocType already exists")

	draftName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ -]*$`)
	draftField = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

// DocTypeDraft describes a new custom DocType. Role configuration
// belongs to the site policy. The authoring API sets initial permissions for regular DocTypes.
type DocTypeDraft struct {
	DocType         string       `json:"doctype,omitempty"`
	Name            string       `json:"name"`
	Module          string       `json:"module"`
	Custom          int          `json:"custom,omitempty"`
	IsChild         int          `json:"istable,omitempty"`
	Autoname        string       `json:"autoname,omitempty"`
	TitleField      string       `json:"title_field,omitempty"`
	ShowTitleInLink int          `json:"show_title_field_in_link,omitempty"`
	Fields          []DraftField `json:"fields"`
}

// DraftField describes a regular input supported by schema sync and the ORM.
type DraftField struct {
	Name      string `json:"fieldname"`
	Type      string `json:"fieldtype"`
	Label     string `json:"label"`
	Required  int    `json:"reqd,omitempty"`
	PermLevel int    `json:"permlevel,omitempty"`
	Options   string `json:"options,omitempty"`
}

// AuthorPolicy grants permission to create a DocType on the addressed site.
// The author owns the transaction used for policy evaluation and schema sync.
type AuthorPolicy func(ctx context.Context, tx *sql.Tx, site, actor string) (bool, error)

// DocTypeAuthor publishes custom DocTypes through the site schema synchronizer.
type DocTypeAuthor struct {
	syncer *Synchronizer
	policy AuthorPolicy
}

// NewDocTypeAuthor binds an interactive authoring policy to a site database.
func NewDocTypeAuthor(site string, db *sql.DB, policy AuthorPolicy) (*DocTypeAuthor, error) {
	if policy == nil {
		return nil, errors.New("DocType author requires a policy")
	}
	syncer, err := NewSynchronizer(site, db)
	if err != nil {
		return nil, err
	}
	return &DocTypeAuthor{syncer: syncer, policy: policy}, nil
}

// Create validates and publishes a new DocType. Validation or DDL failure
// leaves the existing site catalog intact.
func (author *DocTypeAuthor) Create(ctx context.Context, actor string, draft DocTypeDraft) (DocTypeDraft, error) {
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return DocTypeDraft{}, ErrAuthoringDenied
	}
	if err := validateDraft(draft); err != nil {
		return DocTypeDraft{}, err
	}
	draft.DocType, draft.Custom = "DocType", 1
	if draft.IsChild == 0 {
		draft.Autoname = "hash"
	}
	// Child rows inherit access from their parent. Regular definitions start
	// with Frappe's System Manager metadata and use the site's runtime policy.
	permissions := []map[string]any{}
	if draft.IsChild == 0 {
		permissions = append(permissions, map[string]any{
			"role": "System Manager", "read": 1, "write": 1, "create": 1, "delete": 1,
			"report": 1, "export": 1, "share": 1, "print": 1, "email": 1,
		})
	}
	source, err := json.Marshal(struct {
		DocTypeDraft
		Permissions []map[string]any `json:"permissions"`
	}{DocTypeDraft: draft, Permissions: permissions})
	if err != nil {
		return DocTypeDraft{}, err
	}
	def, err := parseDefinition(source)
	if err != nil {
		return DocTypeDraft{}, fmt.Errorf("%w: %w", ErrInvalidDraft, err)
	}
	err = author.syncer.sync(ctx, def, func(tx *sql.Tx) error {
		return author.checkPermission(ctx, tx, actor)
	})
	if err != nil {
		return DocTypeDraft{}, fmt.Errorf("create DocType %q on %q: %w", draft.Name, author.syncer.site, err)
	}
	return draft, nil
}

// checkPermission evaluates DocType authoring access in the schema transaction.
func (author *DocTypeAuthor) checkPermission(ctx context.Context, tx *sql.Tx, actor string) error {
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return ErrAuthoringDenied
	}
	allowed, err := author.policy(ctx, tx, author.syncer.site, actor)
	if err != nil {
		return fmt.Errorf("check DocType creation permission: %w", err)
	}
	if !allowed {
		return ErrAuthoringDenied
	}
	return nil
}

// validateDraft validates the custom DocType and field options before model sync.
func validateDraft(draft DocTypeDraft) error {
	if (draft.DocType != "" && draft.DocType != "DocType") ||
		(draft.Custom != 0 && draft.Custom != 1) ||
		(draft.IsChild != 0 && draft.IsChild != 1) ||
		(draft.ShowTitleInLink != 0 && draft.ShowTitleInLink != 1) ||
		(draft.ShowTitleInLink == 1 && draft.TitleField == "") ||
		(draft.IsChild == 1 && draft.TitleField != "") ||
		(draft.Autoname != "" && draft.Autoname != "hash") ||
		!draftName.MatchString(draft.Name) || strings.TrimSpace(draft.Name) != draft.Name ||
		len(draft.Name) > 60 || draft.Name == "constructor" || draft.Name == "prototype" ||
		strings.TrimSpace(draft.Module) == "" || len(draft.Fields) == 0 {
		return ErrInvalidDraft
	}
	seen := make(map[string]bool, len(draft.Fields))
	validTitle := draft.TitleField == ""
	for _, field := range draft.Fields {
		_, supported := columnTypes[field.Type]
		table := field.Type == "Table"
		link := field.Type == "Link"
		validTitle = validTitle || (field.Name == draft.TitleField && field.Type == "Data")
		if (!supported && !table) || (table && draft.IsChild != 0) || !draftField.MatchString(field.Name) || strings.TrimSpace(field.Label) == "" ||
			field.Name == "__proto__" || field.Name == "constructor" || field.Name == "prototype" || field.Name == "autoname" ||
			(field.Required != 0 && field.Required != 1) || field.PermLevel < 0 || field.PermLevel > math.MaxInt32 ||
			(field.Type == "Select" && (strings.TrimSpace(field.Options) == "" || field.Options == "[Select]" || field.Options == "Loading...")) ||
			((table || link) && strings.TrimSpace(field.Options) == "") ||
			(!table && !link && field.Type != "Select" && field.Options != "") {
			return fmt.Errorf("%w: field %q", ErrInvalidDraft, field.Name)
		}
		if seen[field.Name] {
			return ErrRepeatedField
		}
		seen[field.Name] = true
	}
	if !validTitle {
		return ErrInvalidDraft
	}
	return nil
}
