#!/usr/bin/env python3
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent
RESULTS = ROOT / "results" / "films-baseline-01"


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def require(condition, label):
    if not condition:
        raise ValueError(f"Evidence check failed: {label}")


def main():
    require(read(RESULTS / "create-verification.json") == {
        "run_rows_and_distinct_titles": "100000|100000", "end_total": 100000, "exit_code": 0
    }, "100000 unique films")
    require(read(RESULTS / "create-parameters.json") == {
        "start_total": 0, "expected_created": 100000, "vus": 20, "max_duration": "2h"
    }, "create parameters")
    phases = ("baseline", "indexes-restored", "optimized")
    runs = [("create", "create")] + [(f"{p}-offset-{o}", "read") for p in phases for o in (0, 90000)]
    for name, operation in runs:
        summary = read(RESULTS / f"{name}.json")
        metrics = summary["metrics"]
        def values(metric):
            return metrics[f"{metric}{{operation:{operation}}}"]["values"]
        require(values("http_req_failed")["rate"] == 0, name + " HTTP errors")
        require(values("checks")["rate"] == 1, name + " checks")
        require(values("http_reqs")["count"] > 0, name + " requests")
        thresholds = [t for metric in metrics.values() for t in metric.get("thresholds", {}).values()]
        require(bool(thresholds) and all(t["ok"] for t in thresholds), name + " thresholds")
        if operation == "create":
            require(values("http_reqs")["count"] == metrics["created_films"]["values"]["count"] == 100000,
                    "create count")
        else:
            offset = int(name.rsplit("-", 1)[-1])
            require(read(RESULTS / f"{name}-parameters.json") == dict(
                offset=offset, limit=20, expected_total=100000, vus=20, duration="60s"
            ), name + " read parameters")
            require((RESULTS / f"{name}-plan.txt").is_file(), name + " plan")
        print(f"OK {name}")
    base = ROOT / "baseline"
    before, dropped, restored = (read(base / f"indexes-{suffix}.json")
                                 for suffix in ("before", "after-drop", "after-restore"))
    require(before == restored, "identical original/restored index definitions")
    names = {i["indexname"] for i in before if i not in dropped}
    require(names == {"film_russia_premiere_idx", "film_search_original_title_idx", "film_search_title_idx"}
            and all(i in before for i in dropped), "only three intended indexes removed")
    print("OK original index set restored")
    contract = read(RESULTS / "contract-before.txt")
    require(contract == read(RESULTS / "contract-indexes-restored.txt") ==
            read(RESULTS / "contract-optimized.txt"), "identical API results")
    for offset in (0, 90000, 99999, 100000):
        page = contract[str(offset)]
        require(page["total"] == 100000 and page["limit"] == 20 and page["offset"] == offset and
                len(page["films"]) == max(0, min(20, 100000 - offset)), "contract pagination")
    print("OK identical first, deep, partial and empty pages")
    require((ROOT / "init.sql").stat().st_size > 0 and (ROOT / "optimization.patch").stat().st_size > 0,
            "initial schema and optimization patch")
    print("ALL EVIDENCE CHECKS PASSED")


if __name__ == "__main__":
    main()
