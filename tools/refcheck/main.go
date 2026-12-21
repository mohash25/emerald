// Command refcheck captures HTTP responses and compares saved captures.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	captureVersion = 1
	requestTimeout = 30 * time.Second
	maxBodyBytes   = 16 << 20
)

type capture struct {
	FormatVersion int              `json:"format_version"`
	Scenario      string           `json:"scenario"`
	Request       requestRecord    `json:"request"`
	Response      responseRecord   `json:"response"`
	Provenance    provenanceRecord `json:"provenance"`
}

type requestRecord struct {
	Host string `json:"host"`
	Path string `json:"path"`
}

type responseRecord struct {
	StatusCode  int    `json:"status_code"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

type provenanceRecord struct {
	SourceLockSHA256 string            `json:"source_lock_sha256"`
	SourceCommit     string            `json:"source_commit"`
	RuntimeSHA256    string            `json:"runtime_sha256"`
	RuntimeVersions  map[string]string `json:"runtime_versions"`
}

type sourceLock struct {
	Framework struct {
		Commit string `json:"commit"`
	} `json:"framework"`
}

type runtimeInfo struct {
	FrameworkCommit string            `json:"framework_commit"`
	Versions        map[string]string `json:"versions"`
}

// main runs the capture or comparison command and maps failures to the exit status.
func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run dispatches the reference capture and compare subcommands.
func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: refcheck <capture|compare> [flags]")
	}
	switch args[0] {
	case "capture":
		return runCapture(args[1:], stdout, stderr)
	case "compare":
		return runCompare(args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q: use capture or compare", args[0])
	}
}

// runCapture validates request arguments, records provenance, and stores the reference HTTP response.
func runCapture(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("capture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	urlValue := flags.String("url", "", "URL to request")
	host := flags.String("host", "", "Host header selecting the site")
	scenario := flags.String("scenario", "", "stable scenario name")
	sourcePath := flags.String("source-lock", "", "Frappe source lock JSON")
	runtimePath := flags.String("runtime", "", "M1-B runtime provenance JSON")
	outPath := flags.String("out", "", "capture output file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("capture accepts flags only")
	}
	if *host == "" || *scenario == "" || *sourcePath == "" || *runtimePath == "" || *outPath == "" {
		return errors.New("capture requires -url, -host, -scenario, -source-lock, -runtime, and -out")
	}
	parsedURL, err := url.Parse(*urlValue)
	if err != nil || parsedURL.Scheme != "http" && parsedURL.Scheme != "https" || parsedURL.Host == "" {
		return errors.New("-url must be an absolute HTTP or HTTPS URL")
	}
	if parsedURL.Fragment != "" {
		return errors.New("-url must not contain a fragment")
	}

	provenance, err := readProvenance(*sourcePath, *runtimePath)
	if err != nil {
		return err
	}
	result, err := fetch(parsedURL, *host, *scenario, provenance)
	if err != nil {
		return err
	}
	if err := writeCapture(*outPath, result); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "captured HTTP %d for %s %s\n", result.Response.StatusCode, result.Request.Host, result.Request.Path)
	return nil
}

// readProvenance reads the lock and native runtime and hashes the provenance inputs.
func readProvenance(sourcePath, runtimePath string) (provenanceRecord, error) {
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		return provenanceRecord{}, fmt.Errorf("read source lock: %w", err)
	}
	runtimeBytes, err := os.ReadFile(runtimePath)
	if err != nil {
		return provenanceRecord{}, fmt.Errorf("read runtime provenance: %w", err)
	}
	var source sourceLock
	if err := json.Unmarshal(sourceBytes, &source); err != nil {
		return provenanceRecord{}, fmt.Errorf("parse source lock: %w", err)
	}
	if source.Framework.Commit == "" {
		return provenanceRecord{}, errors.New("source lock has no framework commit")
	}
	var runtime runtimeInfo
	if err := json.Unmarshal(runtimeBytes, &runtime); err != nil {
		return provenanceRecord{}, fmt.Errorf("parse runtime provenance: %w", err)
	}
	if len(runtime.Versions) == 0 {
		return provenanceRecord{}, errors.New("runtime provenance has no observed versions")
	}
	if runtime.FrameworkCommit == "" || runtime.FrameworkCommit != source.Framework.Commit {
		return provenanceRecord{}, errors.New("runtime framework commit does not match source lock")
	}
	return provenanceRecord{
		SourceLockSHA256: hashHex(sourceBytes),
		SourceCommit:     source.Framework.Commit,
		RuntimeSHA256:    hashHex(runtimeBytes),
		RuntimeVersions:  runtime.Versions,
	}, nil
}

// fetch sends the scoped reference request and preserves the returned status, headers, and body bytes.
func fetch(target *url.URL, host, scenario string, provenance provenanceRecord) (capture, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DisableCompression = true
	client := &http.Client{
		Transport: transport,
		Timeout:   requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer transport.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return capture{}, fmt.Errorf("create request: %w", err)
	}
	request.Host = host
	response, err := client.Do(request)
	if err != nil {
		return capture{}, fmt.Errorf("request %s: %w", target.Redacted(), err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return capture{}, fmt.Errorf("read response body: %w", err)
	}
	if len(body) > maxBodyBytes {
		return capture{}, fmt.Errorf("response body exceeds %d bytes", maxBodyBytes)
	}
	return capture{
		FormatVersion: captureVersion,
		Scenario:      scenario,
		Request:       requestRecord{Host: host, Path: request.URL.RequestURI()},
		Response: responseRecord{
			StatusCode:  response.StatusCode,
			ContentType: response.Header.Get("Content-Type"),
			Body:        body,
		},
		Provenance: provenance,
	}, nil
}

// writeCapture publishes a complete capture atomically with private file permissions.
func writeCapture(path string, value capture) error {
	contents, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode capture: %w", err)
	}
	contents = append(contents, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create capture directory: %w", err)
	}
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary capture: %w", err)
	}
	temporaryPath := temporary.Name()
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()
	written, err := temporary.Write(contents)
	if err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write temporary capture: %w", err)
	}
	if written != len(contents) {
		_ = temporary.Close()
		return fmt.Errorf("write temporary capture: %w", io.ErrShortWrite)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary capture: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("write capture: %w", err)
	}
	removeTemporary = false
	return nil
}

// runCompare loads both captures and reports differences for the same request.
func runCompare(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	expectedPath := flags.String("expected", "", "expected capture JSON")
	actualPath := flags.String("actual", "", "actual capture JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *expectedPath == "" || *actualPath == "" {
		return errors.New("compare requires -expected and -actual")
	}
	expected, err := readCapture(*expectedPath)
	if err != nil {
		return fmt.Errorf("read expected capture: %w", err)
	}
	actual, err := readCapture(*actualPath)
	if err != nil {
		return fmt.Errorf("read actual capture: %w", err)
	}
	if err := compareCaptures(expected, actual); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "match: scenario %q, HTTP %d\n", actual.Scenario, actual.Response.StatusCode)
	return nil
}

// readCapture validates a saved capture's identity and reconstructs its response.
func readCapture(path string) (capture, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return capture{}, err
	}
	var value capture
	if err := json.Unmarshal(contents, &value); err != nil {
		return capture{}, err
	}
	if value.FormatVersion != captureVersion {
		return capture{}, fmt.Errorf("unsupported capture format version %d", value.FormatVersion)
	}
	if value.Scenario == "" {
		return capture{}, errors.New("capture has no scenario")
	}
	if value.Request.Host == "" || value.Request.Path == "" {
		return capture{}, errors.New("capture has incomplete request host or path")
	}
	if value.Response.StatusCode < 100 || value.Response.StatusCode > 599 {
		return capture{}, errors.New("capture has invalid or missing HTTP status")
	}
	if value.Response.Body == nil {
		return capture{}, errors.New("capture has missing response body")
	}
	if value.Provenance.SourceLockSHA256 == "" || value.Provenance.SourceCommit == "" ||
		value.Provenance.RuntimeSHA256 == "" || len(value.Provenance.RuntimeVersions) == 0 {
		return capture{}, errors.New("capture has incomplete provenance")
	}
	return value, nil
}

// compareCaptures checks request identity, status, content type, and raw response bytes.
func compareCaptures(expected, actual capture) error {
	if expected.Scenario != actual.Scenario || expected.Request != actual.Request {
		return fmt.Errorf("capture request mismatch: expected scenario %q %s %s, got %q %s %s",
			expected.Scenario, expected.Request.Host, expected.Request.Path,
			actual.Scenario, actual.Request.Host, actual.Request.Path)
	}
	var differences []string
	if expected.Response.StatusCode != actual.Response.StatusCode {
		differences = append(differences, fmt.Sprintf("status expected %d, got %d", expected.Response.StatusCode, actual.Response.StatusCode))
	}
	if expected.Response.ContentType != actual.Response.ContentType {
		differences = append(differences, fmt.Sprintf("Content-Type expected %q, got %q", expected.Response.ContentType, actual.Response.ContentType))
	}
	if !bytes.Equal(expected.Response.Body, actual.Response.Body) {
		differences = append(differences, fmt.Sprintf("body differs (expected %d bytes, got %d)", len(expected.Response.Body), len(actual.Response.Body)))
	}
	if len(differences) > 0 {
		return fmt.Errorf("scenario %q mismatch: %s", actual.Scenario, strings.Join(differences, "; "))
	}
	return nil
}

// hashHex produces a stable hexadecimal digest for a provenance input or response.
func hashHex(contents []byte) string {
	hash := sha256.Sum256(contents)
	return hex.EncodeToString(hash[:])
}
