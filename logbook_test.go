package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Config, *Store, string) {
	t.Helper()
	c, err := loadConfig("logbook.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openStore(filepath.Join(t.TempDir(), "data.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	id, err := s.register(c, "implementation", "codex", "PRIVATE-TASK")
	if err != nil {
		t.Fatal(err)
	}
	return c, s, id
}
func decode(t *testing.T, raw string) object {
	t.Helper()
	var b object
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&b); err != nil {
		t.Fatal(err)
	}
	return b
}
func TestBallastExampleAndCustomSDLC(t *testing.T) {
	c, _, _ := fixture(t)
	expected := []string{"intake", "requirements", "design", "implementation", "testing", "review", "release", "operations", "closure"}
	if strings.Join(c.orderedStages(), ",") != strings.Join(expected, ",") {
		t.Fatal(c.orderedStages())
	}
	for _, id := range expected {
		if !c.validControl("security", id) {
			t.Fatal(id)
		}
	}
	hash := c.hash()
	c.SDLC = map[string]Stage{"build": {Name: "Build", Order: 1, Sources: []string{"custom"}, Required: true, ExpectedEvidence: []string{"build_result"}}}
	c.Controls = nil
	c.Agents = nil
	if err := c.validate(); err != nil {
		t.Fatal("non-Ballast SDLC must work:", err)
	}
	if c.hash() == hash {
		t.Fatal("factory definition not hashed")
	}
	c.Controls = map[string]Control{"security": {Stages: []string{"missing"}}}
	if c.validate() == nil {
		t.Fatal("unknown control scope accepted")
	}
}
func TestLaunch(t *testing.T) {
	c, _, id := fixture(t)
	l, err := launchConfig(c, "claude", id)
	if err != nil {
		t.Fatal(err)
	}
	if l.Env["OTEL_LOG_USER_PROMPTS"] != "0" || !strings.Contains(l.Env["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"], id) {
		t.Fatal(l)
	}
	l, err = launchConfig(c, "codex", id)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(l.Argv, "otel.log_user_prompt=false") || !strings.Contains(strings.Join(l.Argv, " "), id) {
		t.Fatal(l)
	}
}
func TestDedupePrivacyAndAttribution(t *testing.T) {
	c, s, id := fixture(t)
	b := decode(t, `{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"eventName":"codex.api_request","timeUnixNano":"123","body":{"stringValue":"SECRET"},"attributes":[{"key":"input_tokens","value":{"intValue":"14"}},{"key":"session.id","value":{"stringValue":"private session"}},{"key":"prompt","value":{"stringValue":"SECRET"}}]},{"eventName":"unknown-SECRET"}]}]}]}`)
	for i := 0; i < 2; i++ {
		if err := s.ingest(c, "logs", b, id); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.packet(c, 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	if p.Counts["logs:codex.api_request"] != 1 || len(p.Evidence) != 1 || p.Runs[0].EvidenceCount != 1 {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "PRIVATE-TASK") || strings.Contains(string(raw), "private session") {
		t.Fatal("private data retained")
	}
	if p.Evidence[0].Payload["input_tokens"] != json.Number("14") {
		t.Fatal(p.Evidence[0])
	}
	if _, err = s.register(c, "implementation", "jira", "x"); err == nil {
		t.Fatal("unconfigured source accepted")
	}
}
func TestMetricsAndCrossCuttingEvidence(t *testing.T) {
	c, s, id := fixture(t)
	b := decode(t, `{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"claude_code.token.usage","sum":{"aggregationTemporality":2,"dataPoints":[{"asInt":"40","timeUnixNano":"100"},{"asInt":"90","timeUnixNano":"200"}]}}]}]}]}`)
	if err := s.ingest(c, "metrics", b, ""); err != nil {
		t.Fatal(err)
	}
	b = decode(t, `{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"eventName":"logbook.stage","attributes":[{"key":"logbook.outcome","value":{"stringValue":"passed"}},{"key":"logbook.control","value":{"stringValue":"security"}},{"key":"logbook.evidence_type","value":{"stringValue":"secret_protection"}}]}]}]}]}`)
	if err := s.ingest(c, "logs", b, id); err != nil {
		t.Fatal(err)
	}
	p, err := s.packet(c, 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	if p.Unattributed != 2 || p.Counts["metrics:claude_code.token.usage"] != 2 || p.Counts["logs:logbook.stage"] != 1 {
		t.Fatal(p)
	}
	for _, e := range p.Evidence {
		if e.Signal == "metrics" && e.Payload["temporality"] != json.Number("2") {
			t.Fatal(e)
		}
		if e.Signal == "logs" && (e.Payload["control"] != "security" || e.Payload["evidence_type"] != "secret_protection") {
			t.Fatal(e)
		}
	}
}
func TestHTTP(t *testing.T) {
	c, s, id := fixture(t)
	server := httptest.NewServer(handler(c, s))
	defer server.Close()
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	_, _ = io.WriteString(g, `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"claude_code.tool","startTimeUnixNano":"100","endTimeUnixNano":"200"}]}]}]}`)
	g.Close()
	req, _ := http.NewRequest("POST", server.URL+"/run/"+id+"/v1/traces", &b)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	for _, tc := range []struct {
		path, contentType, body string
		status                  int
	}{
		{"/v1/logs", "application/x-protobuf", "bad", 415},
		{"/v1/logs", "application/json", "bad", 400},
		{"/v1/logs", "application/json", "{} {}", 400},
		{"/v1/logs", "application/json", `{"resourceLogs":{}}`, 400},
		{"/run/" + strings.Repeat("a", 32) + "/v1/logs", "application/json", `{"resourceLogs":[]}`, 404},
		{"/v1/logs", "application/json", strings.Repeat("x", limit+1), 413},
	} {
		r, err := http.Post(server.URL+tc.path, tc.contentType, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != tc.status {
			t.Fatalf("%s got %d expected %d", tc.path, r.StatusCode, tc.status)
		}
	}
	p, err := s.packet(c, 0, math.MaxInt64)
	if err != nil || p.Counts["traces:claude_code.tool"] != 1 {
		t.Fatal(p, err)
	}
}
func TestPrivateStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "public.sqlite")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if s, err := openStore(path); err == nil {
		s.close()
		t.Fatal("public database accepted")
	}
}
func TestTimeWindow(t *testing.T) {
	c, s, id := fixture(t)
	if err := s.ingest(c, "logs", decode(t, `{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"eventName":"codex.api_request"}]}]}]}`), id); err != nil {
		t.Fatal(err)
	}
	p, err := s.packet(c, 0, 1)
	if err != nil || len(p.Evidence) != 0 {
		t.Fatal(p, err)
	}
}
