# Standalone research architecture

Logbook owns the portable research schema, configuration, evidence inventory, analysis and exports. Instrumentation comes from any OTLP-speaking source or optional adapter. No integration can become a requirement.

## SDLC definition

The editable TOML file declares factory ID/version, stage IDs, permitted sources (not authenticated identities), required gates, enabled agents, accepted telemetry names, OTLP port and optional analysis command. Production iterations should extend the schema with stage dependencies, entry/exit criteria, artifact types, responsible roles, verification evidence and per-stage metric definitions. Keep schema versions distinct from factory versions. Record provider/version/model, config hashes, experiment IDs and actual work-item joins. Never infer a completed work item from an agent exit code.

## OTEL

Use standard OTLP logs, metrics and traces. The current prototype accepts JSON over HTTP on loopback and associates managed launches with unique endpoint paths. A production installation should ship a reference OpenTelemetry Collector pipeline (OTLP HTTP/protobuf and gRPC receivers, allowlist/redaction, persistent sending queue, TLS/auth, batch/limits). Accept both standalone and existing Collector deployments. Use OpenTelemetry GenAI semantic conventions where applicable; retain provider-specific schema versions and original metric units/temporality. Do not attach work-item/session IDs to high-cardinality metric series unnecessarily; use logs/traces or a sidecar mapping. Add a privacy-safe raw-to-normalized evidence mapping and reliable checkpoints, without claiming complete capture.

Adapters should report source capabilities and missing evidence. Generic integrations: GitHub/GitLab, Jira/Linear, CI, test reports, security scans, deployment and production observability. Emit standard OTLP logs/spans or use independently testable read-only API adapters. Optional Bridgectl/Bridge, Ballast, Bosun, Pilot and similar integrations must be replaceable.

## AI analysis

Start from deterministic statistics and bounded evidence packets. Preserve evidence IDs, time windows, config hashes, attribution and data quality. Develop typed, validated findings (observations, uncertainty, counterexamples, proposed experiments, and evidence references). Next implement an optional local OpenAI-compatible endpoint and cloud provider adapter with explicit consent and budget. Provide read-only query/reporting tools or MCP for interactive analysis. Do not let model output change the source dataset, execute commands or publish findings by default. Separate analysis sessions from study sessions. Reject unsupported citations and use controlled repeatable experiments.

## Bridgectl enhancements (optional, no Logbook dependency)

1. Add a generic opt-in OTLP exporter for metadata-only interaction events. Preserve existing redacted archives and completeness semantics; share stable source/session IDs with native provider records. Support external collector endpoint and per-signal TLS/auth, retry/spool, explicit export health. Never place credentials in child agent env unnecessarily.
2. Capture provider-native IDs at the already-existing Claude SessionStart hook and Codex app-server thread start/resume/fork. Export a correlation event with pseudonymous source/session/native IDs, version, provider, and provenance. Preserve lifecycle boundaries, session resume and parent/child relationships.
3. Emit structured state changes (working, input wait, approval wait, idle, unknown, exited), request/decision IDs and timestamps from existing observers. Distinguish true provider observations from inferred terminal questions; mark ambiguity/timeouts. Do not infer permission decision time from tool completion.
4. Support an optional metadata context (factory ID/version, experiment, work-item, SDLC phase, run ID) provided by any caller; propagate via resource attributes or a run-to-native-ID mapping as supported by provider versions. Add an environment/CLI-only telemetry configuration option that preserves native settings and respects managed policy. Avoid duplicate exports if Logbook configures native agents.
5. Emit data-quality counters: omissions, gaps, queue loss, retries, capture policy, unsupported provider features and connection loss. Document where end-to-end completeness cannot be known. Use versioned events and stable event IDs, deduplicate retransmissions, and verify no prompt/tool arguments, paths, secrets or user identifiers leak.
6. Add integration fixtures: run Claude and Codex against a generic local collector, correlate native events with an independent session ID, validate state transitions and redaction, restart/replay, and prove the integration works without Bridge or Logbook installed. Pin tested versions and demonstrate compatibility fallback.

## Roadmap beyond prototype

* Native CLI live acceptance with installed versions; test all expected signals, policy controls and privacy.
* Production Collector packaging, protobuf/gRPC, persistence, auth and retention; schema validation and event coverage tests.
* Evidence linking across requirement, commit, PR, test, deployment, incident; source-specific adapters, verified gates and missing-source coverage.
* Correct cumulative/delta counter math, resets, token classes, API-equivalent cost, active/wait time, verified outcomes and comparison across versions. Include uncertainty and control for task complexity.
* Local model analysis and validated citations; optional commercial adapters, budget and explicit export boundaries.
* Reproducible weekly reports, evidence snapshot hashes, experiment registration, CI and MCP.
