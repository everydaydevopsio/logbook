# 2027 Logbook roadmap

Logbook productizes the software factory research workflow as a standalone Go toolkit. Dates are targets, not release promises. Existing research continues while the product matures. [Requirements](REQUIREMENTS.md) define acceptance, and release notes must identify unresolved gaps.

## Delivery sequence

| Period | Deliverables | Exit gate |
| --- | --- | --- |
| Q1: January–March — foundations | Shared bounded read-only collector and evidence audit; port weekly-reference acceptance tests to Go. Freeze supervised baseline and candidate factory manifest schemas. Add source coverage, occurrence-time windows, stable event IDs, replay, sanitized exports, privacy tests and native OTEL interoperability. LB-01–06, LB-09, LB-12. | Reproducible synthetic weekly evidence packet; source scope/coverage/gaps documented; no synthetic secret leakage; reviewed protocol and reusable manifests. Candidate autonomous mode remains unproven until repeated independent end-to-end acceptance. |
| Q2: April–May — v0.1 candidate | Factory registry, project/run assignment, experiment manifests, verified outcome receipts, comparable metrics, dated weekly notebook and machine-readable export. Local deterministic reports and optional validated AI analysis. LB-02, LB-05–12. | Target May candidate only after the reference workflow produces repeatable independently accepted delivery and all applicable privacy/coverage/verification gates pass. A release is neither automatic nor contingent on installing a particular orchestrator. |
| Q2: June — independent adoption | Onboard a second independent workspace; complete a non-sensitive trial; integrate optional orchestration evidence using the public adapter contract. LB-03–12. | A clean install on a separate workspace reproduces deterministic results; verified delivery, complete trial record, known gaps, safe export and approved analysis destination. No vendor-tool dependency. |
| Q3: July–September — controlled operational evidence | Add incident/recovery, rollout/rollback, operational stability, quality and secret exposure measurement in controlled environments. Extend comparative economics and evidence linking. LB-04–09. | Controlled recovery trial with independently verified outcome, elapsed time, coverage and safety/cleanup evidence. No live credential validation. |
| Q4: October–December — research adoption and publication | Repeat controlled comparisons, evaluate repeat adoption, publish reproducible reviewed methods and synthetic/approved artifacts; improve feedback and independent onboarding. LB-07–12. | Reproducible versioned evidence and comparisons, honest uncertainty and limitations, privacy/editorial review and explicit publication decision. |

## Immediate six-week foundation (starting 2026-12-21)

1. Define versioned requirements, source envelope and synthetic fixture; make the Go PR the implementation baseline and preserve the weekly-reference test contracts.
2. Audit evidence sources, capability/coverage, exact UTC query scope and least privilege; add bounded source interfaces and native-agent acceptance plan.
3. Implement the shared collector and portable weekly aggregation in Go, including deterministic source-separated results and observed versus missing distinctions.
4. Implement versioned factory, experiment and evidence manifests; cross-check identity, overlap, freshness, receipts and data quality.
5. Validate privacy canaries, secret-exposure aggregates, cost/usage semantics and acceptance evidence.
6. Run reproducibility and independent-workspace smoke tests; document actual coverage, unresolved gaps and next release gate.

Scope is deliberately incremental. Start with the shared collector and synthetic weekly acceptance; do not wait for a full platform. Real telemetry, remote credentials, paid runs and publication require their own approvals. If a prerequisite gate slips, defer downstream milestones rather than declare the factory proven.

## Current baseline and limitations

- [Go PR #2](https://github.com/everydaydevopsio/logbook/pull/2): versioned TOML-based SDLC, loopback JSON OTLP, local SQLite metadata, managed CLI launch and evidence packet. Prototype only; tests with real native clients/models, full coverage, verifier identity and security acceptance remain outstanding.
- [Weekly-reference PR #1](https://github.com/everydaydevopsio/logbook/pull/1): prior synthetic offline weekly aggregation and acceptance fixtures. Port the behavior into Go; not a second implementation to ship.
- Optional generic telemetry improvements tracked in [Bridgectl #383](https://github.com/orchael/bridgectl/issues/383). Generic OTLP and read-only adapter tests must work even if Bridgectl is absent.
- No candidate release or licence has been approved. Select an open-source license, finalize security and privacy review, and obtain independent delivery acceptance before release.

Track completion by stable requirement IDs and actual evidence, not dates alone. Keep organization-specific milestones and private research evidence in their authorized systems; do not copy them into public examples.
