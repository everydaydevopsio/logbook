"""Offline evidence review reference implementation. Standard library only."""

import argparse
from collections import Counter
from datetime import datetime, timedelta, timezone
from hashlib import sha256
import json
from pathlib import Path
import re
import sys

SCHEMA = 1
ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}\Z")
KINDS = {"session_started", "session_ended", "agent_turn", "human_intervention",
         "review", "acceptance_passed", "acceptance_failed", "deployment_verified"}
EVENT_FIELDS = {"id", "at", "session", "run", "project", "factory", "kind", "provider", "tokens"}
SOURCE_FIELDS = {"schema", "source", "window_start", "window_end", "coverage", "expected_events", "events"}
MAX_BYTES = 16 * 1024 * 1024


def timestamp(value):
    if not isinstance(value, str) or not value.endswith("Z"):
        raise ValueError("timestamps must be UTC ISO-8601 ending in Z")
    dt = datetime.fromisoformat(value[:-1] + "+00:00")
    if dt.tzinfo != timezone.utc:
        raise ValueError("timestamps must be UTC")
    return dt


def identifier(value):
    if not isinstance(value, str) or not ID.fullmatch(value):
        raise ValueError("invalid pseudonymous identifier")
    return value


def validate_event(event):
    if not isinstance(event, dict) or set(event) - EVENT_FIELDS:
        raise ValueError("unexpected event field; sanitize at source")
    for key in ("id", "session", "run", "project", "factory", "provider"):
        if key in ("run", "project", "factory", "provider") and event.get(key) is None:
            continue
        identifier(event.get(key))
    timestamp(event.get("at"))
    if event.get("kind") not in KINDS:
        raise ValueError("unsupported event kind")
    tokens = event.get("tokens")
    if tokens is not None and (type(tokens) is not int or tokens < 0 or event["kind"] != "agent_turn"):
        raise ValueError("tokens must be nonnegative per-turn counts")
    if event["kind"] in {"acceptance_passed", "acceptance_failed", "deployment_verified"} and not event.get("run"):
        raise ValueError("outcome evidence requires a run ID")


def analyze(sources, start, end):
    if end <= start or end - start != timedelta(days=7) or start.weekday() != 0 or start.time() != datetime.min.time():
        raise ValueError("review requires a Monday UTC start and seven-day window")
    summaries = []
    seen_sources = set()
    for source in sources:
        if not isinstance(source, dict) or set(source) - SOURCE_FIELDS or source.get("schema") != SCHEMA:
            raise ValueError("unsupported source schema or unexpected field")
        name = identifier(source.get("source"))
        if name in seen_sources:
            raise ValueError("duplicate source identifier")
        seen_sources.add(name)
        if timestamp(source.get("window_start")) != start or timestamp(source.get("window_end")) != end:
            raise ValueError("source window does not match requested review")
        coverage = source.get("coverage")
        if coverage not in {"complete", "partial", "unavailable"}:
            raise ValueError("invalid declared coverage")
        events = source.get("events")
        expected = source.get("expected_events")
        if not isinstance(events, list) or (expected is not None and (type(expected) is not int or expected < 0)):
            raise ValueError("invalid events or expected count")
        if coverage == "unavailable" and (events or expected is not None):
            raise ValueError("unavailable sources cannot claim observed events or denominator")
        dedup = {}
        duplicate = outside = 0
        for event in events:
            validate_event(event)
            if not start <= timestamp(event["at"]) < end:
                outside += 1
                continue
            ident = event["id"]
            if ident in dedup:
                if event != dedup[ident]:
                    raise ValueError("conflicting duplicate event identifier")
                duplicate += 1
            else:
                dedup[ident] = event
        rows = list(dedup.values())
        if expected is not None and len(rows) > expected:
            raise ValueError("observed events exceed declared denominator")
        if coverage == "complete" and expected != len(rows):
            raise ValueError("complete source requires matching explicit denominator")
        turns = [e for e in rows if e["kind"] == "agent_turn"]
        token_rows = [e for e in turns if e.get("tokens") is not None]
        outcomes = {}
        for e in sorted(rows, key=lambda x: (timestamp(x["at"]), x["id"])):
            if e["kind"] in {"acceptance_passed", "acceptance_failed"}:
                old = outcomes.get(e["run"])
                outcomes[e["run"]] = e["kind"] if old in (None, e["kind"]) else "conflicting"
        summary = {"source": name, "coverage": coverage, "expected_events": expected,
                   "observed_events": None if coverage == "unavailable" else len(rows),
                   "duplicate_events": duplicate, "outside_window": outside,
                   "distinct_observed_sessions": None if coverage == "unavailable" else len({e["session"] for e in rows}),
                   "event_kinds": dict(sorted(Counter(e["kind"] for e in rows).items())),
                   "provider_events": dict(sorted(Counter(e.get("provider") or "unknown" for e in rows).items())),
                   "token_observations": len(token_rows), "agent_turn_observations": len(turns),
                   "observed_turn_tokens": sum(e["tokens"] for e in token_rows) if token_rows else None,
                   "acceptance_receipts": dict(sorted(Counter(outcomes.values()).items())),
                   "normalized_input_sha256": sha256(json.dumps(source, sort_keys=True, separators=(",", ":")).encode()).hexdigest()}
        summaries.append(summary)
    return {"schema": SCHEMA, "window_start": start.isoformat().replace("+00:00", "Z"),
            "window_end": end.isoformat().replace("+00:00", "Z"),
            "sources": sorted(summaries, key=lambda x: x["source"]),
            "limitations": ["Coverage is source-declared, not independently verified.",
                            "Do not combine counts across sources; overlap is unknown.",
                            "Observed sessions and activity are not accepted delivery.",
                            "Acceptance receipts require independent evidence outside this prototype.",
                            "Costs and human-active time are not measured."]}


def load_source(path):
    with Path(path).open("rb") as stream:
        raw = stream.read(MAX_BYTES + 1)
    if len(raw) > MAX_BYTES:
        raise ValueError("source exceeds input limit")
    try:
        return json.loads(raw)
    except (UnicodeError, ValueError):
        raise ValueError("invalid JSON source") from None


def main(argv=None):
    parser = argparse.ArgumentParser(description="Review sanitized weekly evidence offline")
    parser.add_argument("--week", required=True, help="Monday YYYY-MM-DD UTC")
    parser.add_argument("--source", action="append", required=True, help="sanitized source JSON (repeatable)")
    args = parser.parse_args(argv)
    try:
        start = timestamp(args.week + "T00:00:00Z")
        report = analyze([load_source(p) for p in args.source], start, start + timedelta(days=7))
        print(json.dumps(report, indent=2, sort_keys=True))
    except (OSError, ValueError, TypeError, KeyError):
        print("Logbook: invalid input or unavailable source; no report produced. See schema documentation.", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
