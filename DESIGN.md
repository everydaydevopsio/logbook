# Review design

This prototype is a local deterministic review of explicit, sanitized JSON inputs. Python 3.11+ and the standard library are sufficient. No account, cloud service, model or network is required.

```sh
python logbook.py --week 2027-01-04 --source examples/synthetic.json
python -m unittest discover -s tests -v
```

## Data contract v1

Each source export declares `schema: 1`, a pseudonymous `source`, exact UTC `window_start` and `window_end`, `coverage` (`complete`, `partial`, or `unavailable`), `expected_events` (unique in-window event count from the source, or null), and an `events` array. Complete coverage requires a matching explicit denominator. Coverage is declared by the source, not independently proved. Unavailable sources must carry an empty array and null denominator. An explicit zero differs from unavailable.

Events contain a unique pseudonymous `id` within a source, UTC `at`, `session`, and `kind`. Optional fields are `run`, `project`, `factory`, `provider` and `tokens` (nonnegative count for a single agent turn, null if unknown). Allowed kinds are session_started, session_ended, agent_turn, human_intervention, review, acceptance_passed, acceptance_failed, deployment_verified. Independent acceptance receipts require a run ID; this version does not validate their authenticity. Identifiers must be non-identifying, generated upstream. Do not encode names, URLs, prompts, paths or secrets in identifiers. Reject unexpected fields rather than transporting them. Do not assume identifier syntax itself provides anonymization.

## Weekly review

Use a Monday UTC start and exclusive next Monday end. Deduplicate identical in-window IDs; reject conflicting duplicates. Preserve out-of-window counts and missingness. Stable JSON includes input SHA-256 for private provenance and source-separated metrics. Do not sum overlapping sources, infer starts from snapshots, or infer completed delivery from turn count. The report is an observation, not a causal productivity estimate. Token values are observed subtotals, not billing. Use only private approved storage for real reports.

## Next capabilities

- Versioned factory manifests, preregistered experiments and independently verified run receipts.
- Source adapter protocol for authorized telemetry, repository/CI, issue trackers, billing and deployment evidence. Read-only and bounded by design; avoid overlapping-source double counting.
- Replay-safe private weekly scheduler, manifest/checkpoint, evidence gaps and draft issue/plan updates. Require authorization for writes and editorial approval for publication.
- Human time, direct versus allocated cost, failure accounting, quality/security gates, second-workspace acceptance and migration across schema versions.

## Privacy boundary

All public fixtures are synthetic. No real prompts, telemetry, account IDs, credentials, private URLs, customer data or real reports belong in Git. Adapters must sanitize at source using explicit allowlists, reject unknown fields and enforce authorization. Keep configuration and evidence in a separate private workspace; `.gitignore` is defense in depth, not a security boundary. Opt-in public report review is a separate process. No automatic issue tracker writes, remote reads, deployment, publishing or paid trials are implemented in this prototype.
