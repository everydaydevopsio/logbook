package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"github.com/BurntSushi/toml"
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,79}$`)
var outcomes = map[string]bool{"passed": true, "failed": true, "unknown": true, "started": true, "completed": true, "skipped": true}

type Factory struct {
	ID      string `toml:"id" json:"id"`
	Version string `toml:"version" json:"version"`
}
type Stage struct {
	Name             string   `toml:"name" json:"name"`
	Order            int      `toml:"order" json:"order"`
	Sources          []string `toml:"sources" json:"sources"`
	Required         bool     `toml:"required" json:"required"`
	ExpectedEvidence []string `toml:"expected_evidence" json:"expected_evidence"`
}
type Control struct {
	Stages           []string `toml:"stages" json:"stages"`
	ExpectedEvidence []string `toml:"expected_evidence" json:"expected_evidence"`
}
type Agent struct {
	Binary string `toml:"binary" json:"binary"`
}
type OTel struct {
	Port    int      `toml:"port" json:"port"`
	Metrics []string `toml:"metrics" json:"metrics"`
	Events  []string `toml:"events" json:"events"`
	Spans   []string `toml:"spans" json:"spans"`
}
type Analysis struct {
	Command []string `toml:"command" json:"-"`
}
type Config struct {
	SchemaVersion int                `toml:"schema_version" json:"schema_version"`
	Factory       Factory            `toml:"factory" json:"factory"`
	OTel          OTel               `toml:"otel" json:"otel"`
	Agents        map[string]Agent   `toml:"agents" json:"agents"`
	SDLC          map[string]Stage   `toml:"sdlc" json:"sdlc"`
	Controls      map[string]Control `toml:"controls" json:"controls"`
	Analysis      Analysis           `toml:"analysis" json:"-"`
}

func loadConfig(path string) (Config, error) {
	var c Config
	md, err := toml.DecodeFile(path, &c)
	if err != nil {
		return c, fmt.Errorf("parse config: %w", err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return c, fmt.Errorf("unrecognized configuration key: %s", unknown[0])
	}
	for id := range c.SDLC {
		if !md.IsDefined("sdlc", id, "required") {
			return c, fmt.Errorf("stage %s needs explicit required flag", id)
		}
	}
	return c, c.validate()
}
func validIDs(values []string) bool {
	for _, v := range values {
		if !safeID.MatchString(v) {
			return false
		}
	}
	return true
}
func (c Config) validate() error {
	if c.SchemaVersion != 1 || !safeID.MatchString(c.Factory.ID) || !safeID.MatchString(c.Factory.Version) {
		return fmt.Errorf("schema_version=1 and opaque factory id/version required")
	}
	if c.OTel.Port < 1024 || c.OTel.Port > 65535 {
		return fmt.Errorf("invalid OTLP loopback port")
	}
	for _, v := range [][]string{c.OTel.Metrics, c.OTel.Events, c.OTel.Spans} {
		if !validIDs(v) {
			return fmt.Errorf("invalid telemetry name")
		}
	}
	if len(c.SDLC) == 0 {
		return fmt.Errorf("define at least one SDLC stage")
	}
	orders := map[int]bool{}
	for id, s := range c.SDLC {
		if !safeID.MatchString(id) || s.Name == "" || s.Order < 1 || orders[s.Order] || len(s.Sources) == 0 || !validIDs(s.Sources) || !validIDs(s.ExpectedEvidence) {
			return fmt.Errorf("invalid or duplicate stage order/name/source/evidence: %s", id)
		}
		orders[s.Order] = true
	}
	for id, ctl := range c.Controls {
		if !safeID.MatchString(id) || len(ctl.Stages) == 0 || !validIDs(ctl.ExpectedEvidence) {
			return fmt.Errorf("invalid control: %s", id)
		}
		for _, s := range ctl.Stages {
			if s != "*" {
				if _, ok := c.SDLC[s]; !ok {
					return fmt.Errorf("control %s references unknown stage", id)
				}
			}
		}
	}
	for p, a := range c.Agents {
		if (p != "claude" && p != "codex") || a.Binary == "" {
			return fmt.Errorf("unsupported agent configuration: %s", p)
		}
	}
	return nil
}
func (c Config) hash() string {
	data, _ := json.Marshal(c)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func (c Config) endpoint(run string) string {
	base := "http://127.0.0.1:" + strconv.Itoa(c.OTel.Port)
	if run != "" {
		base += "/run/" + run
	}
	return base
}
func contains(a []string, v string) bool {
	for _, s := range a {
		if s == v {
			return true
		}
	}
	return false
}
func (c Config) validControl(id, stage string) bool {
	v, ok := c.Controls[id]
	return ok && (contains(v.Stages, "*") || contains(v.Stages, stage))
}
func (c Config) orderedStages() []string {
	ids := make([]string, 0, len(c.SDLC))
	for id := range c.SDLC {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return c.SDLC[ids[i]].Order < c.SDLC[ids[j]].Order })
	return ids
}

type Launch struct {
	Argv []string          `json:"argv"`
	Env  map[string]string `json:"env"`
}

func launchConfig(c Config, p, run string) (Launch, error) {
	a, ok := c.Agents[p]
	if !ok {
		return Launch{}, fmt.Errorf("agent not configured: %s", p)
	}
	base := c.endpoint(run)
	l := Launch{Argv: []string{a.Binary}, Env: map[string]string{}}
	if p == "claude" {
		l.Env = map[string]string{"CLAUDE_CODE_ENABLE_TELEMETRY": "1", "OTEL_METRICS_EXPORTER": "otlp", "OTEL_LOGS_EXPORTER": "otlp", "OTEL_TRACES_EXPORTER": "none", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/json", "OTEL_LOG_USER_PROMPTS": "0", "OTEL_LOG_TOOL_DETAILS": "0", "OTEL_LOG_TOOL_CONTENT": "0", "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "0",
			"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": base + "/v1/metrics", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": "http/json",
			"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": base + "/v1/logs", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/json"}
	} else {
		l.Argv = append(l.Argv, "-c", "otel.log_user_prompt=false", "-c", "otel.log_guardian_assessments=false", "-c", "otel.tool_result.max_bytes=0", "-c", "otel.log_sse_deltas=false")
		for _, pair := range [][2]string{{"exporter", "logs"}, {"metrics_exporter", "metrics"}, {"trace_exporter", "traces"}} {
			l.Argv = append(l.Argv, "-c", fmt.Sprintf(`otel.%s={otlp-http={endpoint="%s/v1/%s",protocol="json"}}`, pair[0], base, pair[1]))
		}
	}
	return l, nil
}
