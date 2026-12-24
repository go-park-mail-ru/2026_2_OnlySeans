#!/usr/bin/env python3
import argparse
import json
from pathlib import Path


def values(data, metric, operation):
    return data["metrics"][f"{metric}{{operation:{operation}}}"]["values"]


def row(path, operation):
    data = json.loads(path.read_text(encoding="utf-8"))
    requests = values(data, "http_reqs", operation)
    latency = values(data, "http_req_duration", operation)
    failure = values(data, "http_req_failed", operation)
    checks = values(data, "checks", operation)
    duration = data.get("state", {}).get("testRunDurationMs")
    show = lambda value: f"{value:.2f}" if isinstance(value, (int, float)) else "—"
    success = data["metrics"].get("created_films", {}).get("values", {}).get("count")
    threshold_ok = all(
        threshold.get("ok", False)
        for metric in data["metrics"].values()
        for threshold in metric.get("thresholds", {}).values()
    )
    return "| " + " | ".join([
        path.stem, str(int(requests["count"])), show(requests.get("rate")),
        show(duration / 1000 if duration is not None else None),
        show(latency.get("med")), show(latency.get("p(95)")), show(latency.get("p(99)")),
        show(failure["rate"] * 100), show(checks["rate"] * 100),
        str(int(success)) if success is not None else "—",
        "OK" if threshold_ok else "FAIL",
    ]) + " |"


def main():
    parser = argparse.ArgumentParser(description='Print a Markdown metrics table from real, saved k6 summaries.')
    parser.add_argument("run_directory", type=Path)
    args = parser.parse_args()
    root = args.run_directory
    files = [(root / "create.json", "create")] if (root / "create.json").is_file() else []
    files += [(p, "read") for p in sorted(root.glob("*-offset-*.json")) if not p.name.endswith("-parameters.json")]
    if not files:
        parser.error("No k6 summaries in this directory.")
    print("| Run | Requests | RPS | Duration, s* | p50, ms | p95, ms | p99, ms | HTTP errors, % | Checks, % | Created | Thresholds |")
    print("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|")
    for path, operation in files:
        print(row(path, operation))
    print("\n* k6 testRunDurationMs includes setup/teardown; tagged RPS is the k6 counter rate.")
    print("Verify creation using create-verification.json. A failed run is not a valid performance comparison.")


if __name__ == "__main__":
    main()
