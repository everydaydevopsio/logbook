# Logbook

A portable evidence-first review toolkit for AI software factories.

Logbook measures the journey from requirements through verified deployment and operation. It records source coverage, factory versions, quality gates and missing evidence rather than treating agent activity as delivery.

## Requirements and roadmap

See [product requirements](REQUIREMENTS.md) for the 2027 research and acceptance baseline and [2027 roadmap](ROADMAP.md) for the gated delivery sequence. This prototype is not yet the complete research toolkit.

## Standalone prototype

Go 1.25+; build a single executable using pinned TOML and pure-Go SQLite dependencies. No Python runtime or CGO required. No required Orchael, Everyday DevOps, SaaS, agent or LLM dependency. The initial prototype includes a loopback OTLP/HTTP JSON receiver, metadata-only SQLite evidence, ephemeral native agent configuration, a versioned SDLC definition, and an AI-ready analysis packet. License selection remains pending; no license grant is implied by this PR.

```sh
go build -o logbook .
cp logbook.example.toml logbook.toml
./logbook validate
./logbook serve
# In another terminal:
./logbook configure claude
./logbook configure codex
./logbook run --stage implementation --work-item DEMO-1 codex
./logbook run --stage design --work-item DEMO-1 claude
./logbook record --stage testing --source github-actions --work-item DEMO-1 --outcome passed --evidence-type test_results
./logbook record --stage implementation --source human --work-item DEMO-1 --outcome passed --control security --evidence-type secret_protection
./logbook analyze > evidence-packet.txt
# Optional: configure a trusted, installed analysis.command; explicitly opt in.
./logbook analyze --execute
```

`configure` shows the launch argv and environment without changing either agent's settings. `run` launches the native CLI with a per-run OTLP endpoint; normal provider authentication and administrative policy still apply. Pass additional agent arguments after `--`. Claude tracing is not enabled by this prototype; logs and metrics are enabled. Codex logs, metrics and traces are configured. Verify actual signal names, protocol support and delivery for each installed version before using the data in a study.

Generic OTLP/HTTP JSON clients can send to `http://127.0.0.1:4318/v1/{logs,metrics,traces}`; the records are unattributed unless sent to a registered run endpoint. An existing OTEL collector may forward HTTP JSON, provided its exporter supports the JSON encoding; protobuf and gRPC reception are future work. The receiver is intended for a trusted single-user workstation, not a public or multi-tenant endpoint. Do not expose it remotely.

`record` sends a metadata-only SDLC outcome through OTLP. This is a reported outcome, not independent proof. The config defines ordered stage labels, allowed source IDs, whether the stage normally requires evidence, and expected evidence types. The default example maps the nine portable SDLC stages in [Ballast](https://github.com/everydaydevopsio/ballast/tree/main/cli/ballast/userrules/files/sdlc), with security as a cross-cutting control. Stage order is for reporting, not enforcement: stages may recur or be skipped. Any organization can replace all stages, controls and sources without installing Ballast. A reported evidence type is a claim, not proof that an artifact exists. Work-item labels are locally pseudonymized, not included in packets. The config hash identifies the exact definition; a changed definition creates a separate analysis cohort. Keep the DB and actual config private, and use synthetic public examples.

`analyze` creates a deterministic evidence inventory and an analysis instruction. Optional `--since 2026-12-21T00:00:00Z --until 2026-12-28T00:00:00Z` bounds by receipt time. Review the packet before sharing. `--execute` passes it to the configured command on stdin, without a shell. The example uses Ollama; this works only when it and the chosen model are installed. The command can have network/tool access outside Logbook's control; only use a trusted command and an approved data destination. Output is advisory, not verified research. No prompts, tool output, or raw OTLP bodies persist. A strict allowlist intentionally drops unsupported event names; numeric evidence and pseudonymous IDs still require private handling.

Run tests:

```sh
go test ./...
go vet ./...
go build ./...
```

This Go implementation is the proposed core. The separate [weekly-review reference prototype](https://github.com/everydaydevopsio/logbook/pull/1) supplies acceptance contracts to port into Go; Python is not a supported runtime. It retains the SQLite table layout but updates the versioned configuration and pseudonymous IDs; previous prototype records remain in separate cohorts and are not automatically migrated or re-attributed. The analysis packet never claims a missing stage failed.

See [architecture and next steps](docs/architecture.md).
