# Logbook

A portable evidence-first review toolkit for AI software factories.

Logbook measures the journey from requirements through verified deployment and operation. It records source coverage, factory versions, quality gates and missing evidence rather than treating agent activity as delivery.

## Standalone prototype

Python 3.11+; standard library only. No required Orchael, Everyday DevOps, SaaS, agent or LLM dependency. The initial prototype includes a loopback OTLP/HTTP JSON receiver, metadata-only SQLite evidence, ephemeral native agent configuration, a versioned SDLC definition, and an AI-ready analysis packet. License selection remains pending; no license grant is implied by this PR.

```sh
cp logbook.example.toml logbook.toml
python3 logbook.py validate
python3 logbook.py serve
# In another terminal:
python3 logbook.py configure claude
python3 logbook.py configure codex
python3 logbook.py run --stage implementation --work-item DEMO-1 codex
python3 logbook.py run --stage design --work-item DEMO-1 claude
python3 logbook.py record --stage testing --source github-actions --work-item DEMO-1 --outcome passed
python3 logbook.py analyze > evidence-packet.txt
# Optional: configure a trusted, installed analysis.command; explicitly opt in.
python3 logbook.py analyze --execute
```

`configure` shows the launch argv and environment without changing either agent's settings. `run` launches the native CLI with a per-run OTLP endpoint; normal provider authentication and administrative policy still apply. Pass additional agent arguments after `--`. Claude tracing is not enabled by this prototype; logs and metrics are enabled. Codex logs, metrics and traces are configured. Verify actual signal names, protocol support and delivery for each installed version before using the data in a study.

Generic OTLP/HTTP JSON clients can send to `http://127.0.0.1:4318/v1/{logs,metrics,traces}`; the records are unattributed unless sent to a registered run endpoint. An existing OTEL collector may forward HTTP JSON, provided its exporter supports the JSON encoding; protobuf and gRPC reception are future work. The receiver is intended for a trusted single-user workstation, not a public or multi-tenant endpoint. Do not expose it remotely.

`record` sends a metadata-only SDLC outcome through OTLP. This is a reported outcome, not independent proof. The config defines allowed source IDs per stage and whether the stage is required. Work-item labels are locally pseudonymized, not included in packets. The config hash identifies the exact definition; a changed definition creates a separate analysis cohort. Keep the DB and actual config private, and use synthetic public examples.

`analyze` creates a deterministic evidence inventory and an analysis instruction. Optional `--since 2026-12-21T00:00:00Z --until 2026-12-28T00:00:00Z` bounds by receipt time. Review the packet before sharing. `--execute` passes it to the configured command on stdin, without a shell. The example uses Ollama; this works only when it and the chosen model are installed. The command can have network/tool access outside Logbook's control; only use a trusted command and an approved data destination. Output is advisory, not verified research. No prompts, tool output, or raw OTLP bodies persist. A strict allowlist intentionally drops unsupported event names; numeric evidence and pseudonymous IDs still require private handling.

Run tests:

```sh
python3 -m unittest discover -s tests -v
```

See [architecture and next steps](docs/architecture.md).
