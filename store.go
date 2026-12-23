package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB   *sql.DB
	salt []byte
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
func openStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) {
		return nil, fmt.Errorf("evidence DB must be a private regular file")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*Store, error) { db.Close(); return nil, err }
	_, err = db.Exec(`PRAGMA busy_timeout=10000;
 CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS runs(id TEXT PRIMARY KEY,factory_hash TEXT,stage TEXT,provider TEXT,work_hash TEXT,started INTEGER,ended INTEGER,exit_code INTEGER);
 CREATE TABLE IF NOT EXISTS evidence(id TEXT PRIMARY KEY,run_id TEXT,factory_hash TEXT,signal TEXT,name TEXT,payload TEXT,received INTEGER);`)
	if err != nil {
		return fail(err)
	}
	salt, err := randomHex(32)
	if err != nil {
		return fail(err)
	}
	if _, err = db.Exec("INSERT OR IGNORE INTO meta VALUES ('salt',?)", salt); err != nil {
		return fail(err)
	}
	if err = db.QueryRow("SELECT value FROM meta WHERE key='salt'").Scan(&salt); err != nil {
		return fail(err)
	}
	key, err := hex.DecodeString(salt)
	if err != nil || len(key) != 32 {
		return fail(fmt.Errorf("invalid store identity"))
	}
	return &Store{db, key}, nil
}
func (s *Store) close() { s.DB.Close() }
func (s *Store) token(value any) string {
	data, _ := json.Marshal(value)
	mac := hmac.New(sha256.New, s.salt)
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
func (s *Store) identity() string { return s.token("store-identity") }
func (s *Store) register(c Config, stage, source, work string) (string, error) {
	st, ok := c.SDLC[stage]
	if !ok || !contains(st.Sources, source) || work == "" {
		return "", fmt.Errorf("stage, source and nonempty work item must match configuration")
	}
	id, err := randomHex(16)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec("INSERT INTO runs VALUES (?,?,?,?,?,?,NULL,NULL)", id, c.hash(), stage, source, s.token(work), time.Now().UnixNano())
	return id, err
}
func (s *Store) finish(run string, code *int) error {
	_, err := s.DB.Exec("UPDATE runs SET ended=?,exit_code=? WHERE id=?", time.Now().UnixNano(), code, run)
	return err
}
func (s *Store) stage(c Config, run string) (string, error) {
	var stage string
	err := s.DB.QueryRow("SELECT stage FROM runs WHERE id=? AND factory_hash=?", run, c.hash()).Scan(&stage)
	return stage, err
}

type Run struct {
	ID            string `json:"id"`
	FactoryHash   string `json:"factory_hash"`
	Stage         string `json:"stage"`
	Provider      string `json:"provider"`
	WorkHash      string `json:"work_hash"`
	Started       int64  `json:"started"`
	Ended         *int64 `json:"ended"`
	ExitCode      *int   `json:"exit_code"`
	EvidenceCount int    `json:"evidence_count"`
}
type Evidence struct {
	ID          string         `json:"id"`
	RunID       *string        `json:"run_id"`
	FactoryHash string         `json:"factory_hash"`
	Signal      string         `json:"signal"`
	Name        string         `json:"name"`
	Payload     map[string]any `json:"payload"`
	Received    int64          `json:"received"`
}
type Packet struct {
	SchemaVersion int                `json:"schema_version"`
	Factory       Factory            `json:"factory"`
	FactoryHash   string             `json:"factory_hash"`
	Stages        map[string]Stage   `json:"stages"`
	StageOrder    []string           `json:"stage_order"`
	Controls      map[string]Control `json:"controls"`
	Runs          []Run              `json:"runs"`
	Counts        map[string]int     `json:"event_counts"`
	Unattributed  int                `json:"unattributed_count"`
	Evidence      []Evidence         `json:"evidence"`
	Limitations   []string           `json:"limitations"`
	Window        map[string]any     `json:"window"`
}

func (s *Store) packet(c Config, since, until int64) (Packet, error) {
	p := Packet{SchemaVersion: 1, Factory: c.Factory, FactoryHash: c.hash(), Stages: c.SDLC, StageOrder: c.orderedStages(), Controls: c.Controls, Runs: []Run{}, Counts: map[string]int{}, Evidence: []Evidence{}, Window: map[string]any{"since_ns": since, "until_ns_exclusive": until, "basis": "received time"}, Limitations: []string{"Counts are retained evidence records, not task or request counts.", "Cumulative metric points are not additive.", "Stage order is advisory; missing events do not prove a skipped or failed stage.", "Reported outcomes and process exits do not prove expected evidence or verified delivery.", "No end-to-end completeness guarantee; unattributed data must not be assigned by guessing."}}
	rows, err := s.DB.Query("SELECT id,factory_hash,stage,provider,work_hash,started,ended,exit_code FROM runs WHERE factory_hash=? AND started<? AND (ended IS NULL OR ended>=?) ORDER BY started,id", c.hash(), until, since)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var r Run
		if err = rows.Scan(&r.ID, &r.FactoryHash, &r.Stage, &r.Provider, &r.WorkHash, &r.Started, &r.Ended, &r.ExitCode); err != nil {
			rows.Close()
			return p, err
		}
		p.Runs = append(p.Runs, r)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return p, err
	}
	rows.Close()
	rows, err = s.DB.Query("SELECT id,run_id,factory_hash,signal,name,payload,received FROM evidence WHERE factory_hash=? AND received>=? AND received<? ORDER BY received,id", c.hash(), since, until)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	byRun := map[string]int{}
	for rows.Next() {
		var e Evidence
		var payload string
		if err = rows.Scan(&e.ID, &e.RunID, &e.FactoryHash, &e.Signal, &e.Name, &payload, &e.Received); err != nil {
			return p, err
		}
		decoder := json.NewDecoder(strings.NewReader(payload))
		decoder.UseNumber()
		if err = decoder.Decode(&e.Payload); err != nil {
			return p, err
		}
		p.Counts[e.Signal+":"+e.Name]++
		if e.RunID == nil {
			p.Unattributed++
		} else {
			byRun[*e.RunID]++
		}
		p.Evidence = append(p.Evidence, e)
	}
	for i := range p.Runs {
		p.Runs[i].EvidenceCount = byRun[p.Runs[i].ID]
	}
	return p, rows.Err()
}
