package main

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const limit = 4 * 1024 * 1024

var errMalformed = errors.New("invalid OTLP record")

var runPath = regexp.MustCompile(`^(?:/run/([0-9a-f]{32}))?/v1/(logs|metrics|traces)$`)
var signals = map[string][3]string{"logs": {"resourceLogs", "scopeLogs", "logRecords"}, "metrics": {"resourceMetrics", "scopeMetrics", "metrics"}, "traces": {"resourceSpans", "scopeSpans", "spans"}}

type object = map[string]any
type row struct {
	name     string
	data     object
	original any
}

func obj(v any) object { m, _ := v.(map[string]any); return m }
func list(v any) []any { a, _ := v.([]any); return a }
func str(v any) string { x, _ := v.(string); return x }
func attrs(v object) object {
	out := object{}
	for _, x := range list(v["attributes"]) {
		a := obj(x)
		k := str(a["key"])
		if k == "" {
			continue
		}
		val := obj(a["value"])
		for _, field := range []string{"stringValue", "intValue", "doubleValue", "boolValue"} {
			if v, ok := val[field]; ok {
				switch v.(type) {
				case string, json.Number, bool:
					out[k] = v
				}
				break
			}
		}
	}
	return out
}
func merge(a, b object) object {
	out := object{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
func numeric(v any) (float64, bool) {
	var n float64
	var err error
	switch x := v.(type) {
	case json.Number:
		n, err = x.Float64()
	case string:
		n, err = strconv.ParseFloat(x, 64)
	case float64:
		n = x
	default:
		return 0, false
	}
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}
func nanos(v any) (int64, bool) {
	var t string
	switch x := v.(type) {
	case string:
		t = x
	case json.Number:
		t = x.String()
	default:
		return 0, false
	}
	n, e := strconv.ParseInt(t, 10, 64)
	return n, e == nil && n >= 0
}
func temporal(v any) any {
	switch x := v.(type) {
	case string:
		if contains([]string{"AGGREGATION_TEMPORALITY_UNSPECIFIED", "AGGREGATION_TEMPORALITY_DELTA", "AGGREGATION_TEMPORALITY_CUMULATIVE"}, x) {
			return x
		}
	case json.Number:
		if n, e := x.Int64(); e == nil && n >= 0 && n <= 2 {
			return n
		}
	}
	return 0
}
func (s *Store) normalize(c Config, signal string, b object, stage string) ([]row, error) {
	keys := signals[signal]
	allowed := map[string][]string{"logs": c.OTel.Events, "metrics": c.OTel.Metrics, "traces": c.OTel.Spans}[signal]
	if v, ok := b[keys[0]]; ok {
		if _, ok = v.([]any); !ok {
			return nil, fmt.Errorf("invalid resource collection")
		}
	}
	rows := []row{}
	for _, rv := range list(b[keys[0]]) {
		resource := obj(rv)
		if resource == nil {
			return nil, fmt.Errorf("invalid resource")
		}
		ra := attrs(obj(resource["resource"]))
		for _, sv := range list(resource[keys[1]]) {
			scope := obj(sv)
			if scope == nil {
				return nil, fmt.Errorf("invalid scope")
			}
			for _, iv := range list(scope[keys[2]]) {
				item := obj(iv)
				if item == nil {
					return nil, fmt.Errorf("invalid record")
				}
				a := merge(ra, attrs(item))
				name := str(item["name"])
				if signal == "logs" {
					name = str(item["eventName"])
					if name == "" {
						name = str(a["event.name"])
					}
					if name == "" {
						name = str(a["event_name"])
					}
					if name == "" {
						name = str(obj(item["body"])["stringValue"])
					}
				}
				if !contains(allowed, name) {
					continue
				}
				common := object{}
				for _, k := range []string{"session.id", "conversation.id", "thread.id", "trace.id", "model", "gen_ai.request.model", "tool_name", "tool.name"} {
					if v, ok := a[k]; ok {
						common[k+".hash"] = s.token(v)
					}
				}
				for _, k := range []string{"duration_ms", "input_tokens", "output_tokens", "cached_tokens", "reasoning_tokens", "cost_usd"} {
					if n, ok := numeric(a[k]); ok {
						common[k] = n
					}
				}
				for _, k := range []string{"timeUnixNano", "startTimeUnixNano", "endTimeUnixNano"} {
					if n, ok := nanos(item[k]); ok {
						common[k] = n
					}
				}
				for _, k := range []string{"traceId", "spanId"} {
					if v := str(item[k]); v != "" {
						common[k+".hash"] = s.token(v)
					}
				}
				if signal == "metrics" {
					for _, kind := range []string{"sum", "gauge", "histogram", "exponentialHistogram", "summary"} {
						metric := obj(item[kind])
						if metric == nil {
							continue
						}
						for _, pv := range list(metric["dataPoints"]) {
							point := obj(pv)
							if point == nil {
								return nil, fmt.Errorf("invalid point")
							}
							p := merge(common, object{"point_kind": kind, "temporality": temporal(metric["aggregationTemporality"])})
							pa := attrs(point)
							for _, k := range []string{"session.id", "conversation.id", "thread.id", "model", "type", "token.type"} {
								if v, ok := pa[k]; ok {
									p[k+".hash"] = s.token(v)
								}
							}
							for _, k := range []string{"asInt", "asDouble", "count", "sum", "min", "max"} {
								if n, ok := numeric(point[k]); ok {
									p[k] = n
								}
							}
							for _, k := range []string{"timeUnixNano", "startTimeUnixNano"} {
								if n, ok := nanos(point[k]); ok {
									p[k] = n
								}
							}
							rows = append(rows, row{name, p, []any{resource["resource"], scope["scope"], name, kind, p["temporality"], point}})
						}
					}
				} else {
					if signal == "logs" && name == "logbook.stage" {
						if out := str(a["logbook.outcome"]); outcomes[out] {
							common["outcome"] = out
						}
						control := str(a["logbook.control"])
						if control != "" && c.validControl(control, stage) {
							common["control"] = control
						}
						typ := str(a["logbook.evidence_type"])
						if st, ok := c.SDLC[stage]; ok && typ != "" {
							permitted := st.ExpectedEvidence
							if control != "" && c.validControl(control, stage) {
								permitted = c.Controls[control].ExpectedEvidence
							}
							if contains(permitted, typ) {
								common["evidence_type"] = typ
							}
						}
					}
					rows = append(rows, row{name, common, []any{resource["resource"], scope["scope"], item}})
				}
			}
		}
	}
	return rows, nil
}
func (s *Store) ingest(c Config, signal string, b object, run string) error {
	var ref any
	stage := ""
	if run != "" {
		var err error
		stage, err = s.stage(c, run)
		if err != nil {
			return err
		}
		ref = run
	}
	rows, err := s.normalize(c, signal, b, stage)
	if err != nil {
		return fmt.Errorf("%w: %v", errMalformed, err)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UnixNano()
	for _, r := range rows {
		id := s.token([]any{c.hash(), run, signal, r.name, r.original})
		payload, err := json.Marshal(r.data)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO evidence VALUES (?,?,?,?,?,?,?)", id, ref, c.hash(), signal, r.name, string(payload), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func handler(c Config, s *Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := func(status int, v object) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		failure := func(status int, msg string) { reply(status, object{"error": msg}) }
		if r.Method == "GET" && r.URL.Path == "/health" {
			reply(200, object{"status": "ok", "factory_hash": c.hash(), "store_id": s.identity()})
			return
		}
		match := runPath.FindStringSubmatch(r.URL.Path)
		if r.Method != "POST" || match == nil {
			failure(404, "unknown OTLP path")
			return
		}
		if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
			failure(415, "use OTLP/HTTP JSON")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		defer r.Body.Close()
		var reader io.Reader = r.Body
		switch r.Header.Get("Content-Encoding") {
		case "", "identity":
		case "gzip":
			g, err := gzip.NewReader(reader)
			if err != nil {
				failure(400, "invalid gzip request")
				return
			}
			defer g.Close()
			reader = g
		default:
			failure(415, "unsupported encoding")
			return
		}
		data, err := io.ReadAll(io.LimitReader(reader, limit+1))
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) || len(data) > limit {
			failure(413, "request too large")
			return
		}
		if err != nil {
			failure(400, "invalid request")
			return
		}
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.UseNumber()
		var b object
		if err = dec.Decode(&b); err != nil || b == nil {
			failure(400, "invalid OTLP JSON")
			return
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			failure(400, "invalid OTLP JSON")
			return
		}
		if match[1] != "" {
			if _, err = s.stage(c, match[1]); errors.Is(err, sql.ErrNoRows) {
				failure(404, "unknown run or config mismatch")
				return
			} else if err != nil {
				failure(503, "storage unavailable")
				return
			}
		}
		if err = s.ingest(c, match[2], b, match[1]); err != nil {
			if errors.Is(err, errMalformed) {
				failure(400, "invalid OTLP request")
			} else {
				failure(503, "storage unavailable")
			}
			return
		}
		reply(200, object{})
	})
}
