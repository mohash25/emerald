package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestCapturePreservesResponseAndProvenance checks the recorded HTTP data and source and runtime identities.
func TestCapturePreservesResponseAndProvenance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Host != "reference-a.test" {
			t.Errorf("Host = %q, want reference-a.test", request.Host)
		}
		if request.URL.Path != "/api/method/frappe.ping" {
			t.Errorf("path = %q", request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("{\"message\":\"pong\"}"))
	}))
	defer server.Close()

	target, err := url.Parse(server.URL + "/api/method/frappe.ping")
	if err != nil {
		t.Fatal(err)
	}
	provenance := provenanceRecord{
		SourceLockSHA256: "source-hash",
		SourceCommit:     "framework-commit",
		RuntimeSHA256:    "runtime-hash",
		RuntimeVersions:  map[string]string{"python": "3.14.10"},
	}
	got, err := fetch(target, "reference-a.test", "ping", provenance)
	if err != nil {
		t.Fatal(err)
	}
	if got.Response.StatusCode != http.StatusOK || got.Response.ContentType != "application/json; charset=utf-8" {
		t.Fatalf("response metadata = %#v", got.Response)
	}
	if string(got.Response.Body) != `{"message":"pong"}` {
		t.Fatalf("body = %q", got.Response.Body)
	}
	if !reflect.DeepEqual(got.Provenance, provenance) {
		t.Fatalf("provenance = %#v", got.Provenance)
	}
	contents, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var decoded capture
	if err := json.Unmarshal(contents, &decoded); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.Response.Body, got.Response.Body) {
		t.Fatalf("JSON round trip changed body: %q", decoded.Response.Body)
	}
}

// TestCaptureDoesNotFollowRedirect verifies that capture records the original redirect response.
func TestCaptureDoesNotFollowRedirect(t *testing.T) {
	destinationHits := 0
	destination := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		destinationHits++
		writer.WriteHeader(http.StatusOK)
	}))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Redirect(writer, &http.Request{}, destination.URL, http.StatusFound)
	}))
	defer redirect.Close()
	target, _ := url.Parse(redirect.URL)
	got, err := fetch(target, "reference-a.test", "redirect", provenanceRecord{
		SourceLockSHA256: "source", SourceCommit: "commit", RuntimeSHA256: "runtime",
		RuntimeVersions: map[string]string{"python": "3.14"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Response.StatusCode != http.StatusFound || destinationHits != 0 {
		t.Fatalf("status=%d destination hits=%d", got.Response.StatusCode, destinationHits)
	}
}

// TestCapturePreservesCompressedResponseBytes checks that HTTP transport does not decode the captured body.
func TestCapturePreservesCompressedResponseBytes(t *testing.T) {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte("compressed response")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	wireBody := append([]byte(nil), compressed.Bytes()...)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Encoding", "gzip")
		writer.Header().Set("Content-Type", "application/octet-stream")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write(wireBody)
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	got, err := fetch(target, "reference-a.test", "compressed", testCapture().Provenance)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Response.Body, wireBody) {
		t.Fatal("capture changed compressed response bytes")
	}
}

// TestReadProvenanceHashesInputsAndLoadsVersions checks version extraction and fingerprinting of input files.
func TestReadProvenanceHashesInputsAndLoadsVersions(t *testing.T) {
	directory := t.TempDir()
	sourceBytes := []byte(`{"framework":{"commit":"abc123"}}`)
	runtimeBytes := []byte(`{"framework_commit":"abc123","versions":{"python":"3.14.10","postgres":"16.16"}}`)
	sourcePath := filepath.Join(directory, "source.json")
	runtimePath := filepath.Join(directory, "runtime.json")
	if err := os.WriteFile(sourcePath, sourceBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runtimePath, runtimeBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readProvenance(sourcePath, runtimePath)
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceLockSHA256 != hashHex(sourceBytes) || got.RuntimeSHA256 != hashHex(runtimeBytes) {
		t.Fatalf("input hashes = %#v", got)
	}
	if got.SourceCommit != "abc123" || got.RuntimeVersions["python"] != "3.14.10" {
		t.Fatalf("observed provenance = %#v", got)
	}
	if err := os.WriteFile(runtimePath, []byte(`{"framework_commit":"different","versions":{"python":"3.14.10"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readProvenance(sourcePath, runtimePath); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched framework commit error = %v", err)
	}
}

// TestCompareCaptures checks equality and reports material HTTP response differences.
func TestCompareCaptures(t *testing.T) {
	expected := testCapture()
	if err := compareCaptures(expected, testCapture()); err != nil {
		t.Fatalf("matching captures: %v", err)
	}

	actual := testCapture()
	actual.Response.Body = []byte(`{"message":"error"}`)
	actual.Response.StatusCode = http.StatusBadRequest
	actual.Response.ContentType = "application/problem+json"
	err := compareCaptures(expected, actual)
	if err == nil {
		t.Fatal("mismatching captures unexpectedly matched")
	}
	message := err.Error()
	for _, expectedText := range []string{"status", "Content-Type", "body differs"} {
		if !strings.Contains(message, expectedText) {
			t.Errorf("mismatch %q lacks %q", message, expectedText)
		}
	}
	if strings.Contains(message, "error") || strings.Contains(message, "pong") {
		t.Fatalf("mismatch exposed body data: %q", message)
	}
}

// TestCompareRequiresSameRequest rejects response comparisons for mismatched requests.
func TestCompareRequiresSameRequest(t *testing.T) {
	expected := testCapture()
	actual := testCapture()
	actual.Request.Path = "/different"
	if err := compareCaptures(expected, actual); err == nil || !strings.Contains(err.Error(), "request mismatch") {
		t.Fatalf("request mismatch error = %v", err)
	}
}

// TestReadCaptureRejectsIncompleteIdentityAndStatus checks validation of saved capture identity and status.
func TestReadCaptureRejectsIncompleteIdentityAndStatus(t *testing.T) {
	for _, test := range []struct {
		name    string
		content string
	}{
		{name: "missing scenario", content: `{"format_version":1,"request":{"host":"site.test","path":"/ping"},"response":{"status_code":200}}`},
		{name: "missing host", content: `{"format_version":1,"scenario":"ping","request":{"path":"/ping"},"response":{"status_code":200}}`},
		{name: "missing path", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test"},"response":{"status_code":200}}`},
		{name: "missing status", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{}}`},
		{name: "invalid status", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{"status_code":700}}`},
		{name: "missing body", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{"status_code":200},"provenance":{"source_lock_sha256":"source","source_commit":"commit","runtime_sha256":"runtime","runtime_versions":{"python":"3.14"}}}`},
		{name: "null body", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{"status_code":200,"body":null},"provenance":{"source_lock_sha256":"source","source_commit":"commit","runtime_sha256":"runtime","runtime_versions":{"python":"3.14"}}}`},
		{name: "missing provenance", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{"status_code":200,"body":""}}`},
		{name: "incomplete provenance", content: `{"format_version":1,"scenario":"ping","request":{"host":"site.test","path":"/ping"},"response":{"status_code":200,"body":""},"provenance":{"source_lock_sha256":"source","source_commit":"commit","runtime_sha256":"runtime"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "capture.json")
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readCapture(path); err == nil {
				t.Fatal("malformed capture was accepted")
			}
		})
	}
}

// TestReadCaptureAcceptsEmptyResponseBody verifies that an empty body remains a valid HTTP capture.
func TestReadCaptureAcceptsEmptyResponseBody(t *testing.T) {
	value := testCapture()
	value.Response.Body = []byte{}
	contents, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "capture.json")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readCapture(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Response.Body == nil || len(got.Response.Body) != 0 {
		t.Fatalf("empty response body = %#v", got.Response.Body)
	}
}

// TestWriteCaptureAtomicallyReplacesWithPrivateMode verifies that a completed replacement keeps private permissions.
func TestWriteCaptureAtomicallyReplacesWithPrivateMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.json")
	if err := os.WriteFile(path, []byte("old capture"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeCapture(path, testCapture()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("capture mode = %04o, want 0600", info.Mode().Perm())
	}
	if _, err := readCapture(path); err != nil {
		t.Fatalf("replacement capture is invalid: %v", err)
	}
}

// TestWriteCaptureFailurePreservesExistingOutputAndCleansTemporary checks that a failed write leaves earlier output intact.
func TestWriteCaptureFailurePreservesExistingOutputAndCleansTemporary(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "capture.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(path, "keep")
	if err := os.WriteFile(sentinel, []byte("old output"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeCapture(path, testCapture()); err == nil {
		t.Fatal("writing over a directory unexpectedly succeeded")
	}
	contents, err := os.ReadFile(sentinel)
	if err != nil || string(contents) != "old output" {
		t.Fatalf("existing output changed: contents=%q err=%v", contents, err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "capture.json" {
		t.Fatalf("temporary capture left behind: %v", entries)
	}
}

// testCapture creates a minimal valid capture shared by comparison and file tests.
func testCapture() capture {
	return capture{
		FormatVersion: captureVersion,
		Scenario:      "ping",
		Request:       requestRecord{Host: "reference-a.test", Path: "/api/method/frappe.ping"},
		Response: responseRecord{
			StatusCode: http.StatusOK, ContentType: "application/json", Body: []byte(`{"message":"pong"}`),
		},
		Provenance: provenanceRecord{
			SourceLockSHA256: "source-hash",
			SourceCommit:     "framework-commit",
			RuntimeSHA256:    "runtime-hash",
			RuntimeVersions:  map[string]string{"python": "3.14.10"},
		},
	}
}
