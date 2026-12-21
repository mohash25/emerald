package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"emerald/internal/api"
	"emerald/internal/metadata"
)

type deskMetadataResponse struct {
	Docs         []metadata.FormDocType `json:"docs"`
	UserSettings string                 `json:"user_settings"`
	ErrorType    string                 `json:"exc_type"`
}

type deskMetadataObservation struct {
	Status int                  `json:"status"`
	Body   deskMetadataResponse `json:"body"`
}

// checkFormMetadata requests Desk metadata for allowed, missing, and unauthorized forms.
func checkFormMetadata(t *testing.T, ctx context.Context, router http.Handler, token string) {
	t.Helper()
	native := savedFormMetadata(t)
	for _, tc := range []struct {
		name, doctype, host, credential, errorType string
		status                                     int
		fields                                     []string
	}{
		{"Demo Task", "Demo Task", "127.0.0.1", token, "", http.StatusOK, []string{"title", "description", "completed", "estimate"}},
		{"Demo Note", "Demo Note", "127.0.0.1", token, "", http.StatusOK, []string{"subject", "state", "copies", "publish_on", "details", "private_note"}},
		{"missing", "Missing Demo", "127.0.0.1", token, "DoesNotExistError", http.StatusNotFound, nil},
		{"guest", "Demo Task", "127.0.0.1", "", "PermissionError", http.StatusForbidden, nil},
		{"unknown host", "Demo Task", "unknown.test", token, "DoesNotExistError", http.StatusNotFound, nil},
	} {
		t.Run("Desk metadata/"+tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(ctx, http.MethodGet,
				"http://"+tc.host+api.FormMetadataPath+"?with_parent=1&doctype="+url.QueryEscape(tc.doctype), nil)
			if tc.credential != "" {
				request.Header.Set("Authorization", "Bearer "+tc.credential)
			}
			request.Header.Set("X-Frappe-Site-Name", "127.0.0.1")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			var body deskMetadataResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != tc.status || body.ErrorType != tc.errorType ||
				recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("metadata HTTP %d %+v, headers %v", recorder.Code, body, recorder.Header())
			}
			if tc.fields != nil {
				if len(body.Docs) != 1 || body.Docs[0].Name != tc.doctype || body.UserSettings != "{}" {
					t.Fatalf("unexpected Desk envelope: %+v", body)
				}
				var names []string
				for i, field := range body.Docs[0].Fields {
					if field.Index != i+1 || field.Parent != tc.doctype || field.ParentType != "DocType" ||
						field.ParentField != "fields" || field.Doctype != "DocField" || field.Name == "" {
						t.Fatalf("unexpected field identity: %+v", field)
					}
					names = append(names, field.FieldName)
				}
				if !reflect.DeepEqual(names, tc.fields) {
					t.Fatalf("field order %v, want %v", names, tc.fields)
				}
			} else if len(body.Docs) != 0 {
				t.Fatal("metadata error exposed a DocType")
			}
			if native != nil && tc.name != "unknown host" {
				want, ok := native[tc.name]
				got := deskMetadataObservation{Status: recorder.Code, Body: body}
				if !ok || !reflect.DeepEqual(normalizeFormMetadata(got), normalizeFormMetadata(want)) {
					t.Errorf("response differs from pinned Frappe\ngot: %+v\nwant: %+v", got, want)
				}
			}
		})
	}
}

// normalizeFormMetadata removes generated child names and the fixture-specific custom flag.
func normalizeFormMetadata(result deskMetadataObservation) deskMetadataObservation {
	for i := range result.Body.Docs {
		doc := &result.Body.Docs[i]
		// The oracle installs the fixture as custom to avoid exporting
		// app files, and Frappe generates distinct names for metadata rows.
		doc.Custom = 0
		for i := range doc.Fields {
			doc.Fields[i].Name = ""
		}
		for i := range doc.Permissions {
			doc.Permissions[i].Name = ""
		}
	}
	return result
}

// savedFormMetadata loads the pinned fixture responses when a native capture is configured.
func savedFormMetadata(t *testing.T) map[string]deskMetadataObservation {
	t.Helper()
	path := os.Getenv("EMERALD_M5_FORM_META_OBSERVATIONS")
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		Commit       string                             `json:"framework_commit"`
		Observations map[string]deskMetadataObservation `json:"observations"`
	}
	if err := json.Unmarshal(data, &capture); err != nil {
		t.Fatal(err)
	}
	if capture.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" || len(capture.Observations) != 4 {
		t.Fatal("unexpected pinned Frappe metadata observation")
	}
	return capture.Observations
}
