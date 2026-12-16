"""One read-only owner summary for an offline #579 pilot snapshot."""

import argparse
import hashlib
import json
import re
import sqlite3
import sys
from collections import Counter, defaultdict
from contextlib import closing
from decimal import Decimal
from pathlib import Path

REPLAY_SHA = "9c01029cfedf76d655ceea4230a1aeaef893cf7087f78b940f074e1f6054d59e"
COUNTS = ("lead_ms", "wait_ms", "repairs", "interventions", "regressions", "file_conflicts",
          "advice_accepted", "advice_rejected", "advice_failed")


def require(condition):
    if not condition:
        raise ValueError("invalid snapshot")


def number(n):
    return type(n) is int and 0 <= n < 2**63


def verified(directory, run, event):
    sha = event["evidence_sha256"]
    if (event["stage"] != "verify_passed" or event["revision"] != run["head"]
            or run["approval"] != sha):
        return False
    try:
        marker = directory / f"approved-{run['task']}"
        raw = (directory / (sha + ".json")).read_bytes()
        if marker.read_bytes() != sha.encode() or hashlib.sha256(raw).hexdigest() != sha:
            return False
        manifest = json.loads(raw)
        return (manifest["passed"] is True and manifest["task"] == run["task"]
                and manifest["event"] == event["event_id"]
                and manifest["plan"]["head"] == run["head"]
                and bool(manifest["checks"]) and all(c["passed"] is True for c in manifest["checks"]))
    except (OSError, ValueError, KeyError, TypeError):
        return False


def feature(directory, run, events, tiers):
    require(all(number(run[k]) for k in COUNTS) and run["wait_ms"] <= run["lead_ms"])
    require(run["arm"] in ("baseline", "pilot") and run["state"] in ("draft", "merged"))
    require(all(number(run[k]) and run[k] for k in ("task", "pr", "workload")))
    require(re.fullmatch("[0-9a-f]{40}", run["head"]))
    totals = Counter({k: run[k] for k in COUNTS})
    totals["n"] = 1
    models = set()
    attempts = set()
    failures = []
    for event in events:
        charge = event["charge_usd_micros"]
        require(charge is None or number(charge))
        require(re.fullmatch("fixture-[a-z]", event["model"]))
        models.add(tiers[event["model"]])
        require(number(event["attempt"]) and event["attempt"] > 0)
        attempts.add(event["attempt"])
        for key in ("input_tokens", "cached_tokens", "output_tokens"):
            require(number(event[key]))
            totals[key] += event[key]
        require(event["cached_tokens"] <= event["input_tokens"])
        require(re.fullmatch("(build|test|review|verify)(_failed|_passed)?", event["stage"]))
        failed = event["stage"].endswith("_failed")
        if failed:
            failures.append(f"{event['stage']} attempt {event['attempt']}")
        totals["failures"] += failed
        if charge is None:
            totals["unknown"] += 1
            totals["failed_unknown"] += failed
        else:
            totals["known"] += charge
            if failed:
                totals["failed_known"] += charge
    require(models <= {"small", "standard", "premium"})
    totals["retries"] = len(attempts) - 1
    last = events[-1]
    sha = last["evidence_sha256"]
    require(re.fullmatch("[0-9a-f]{64}", sha))
    outcome, decision = "unverified", "refresh evidence"
    require(re.fullmatch("[0-9a-f]{40}", last["revision"]))
    if last["revision"] == run["head"] and last["stage"].endswith("_failed"):
        outcome, decision = "failed", "review failure"
    require(run.get("merge") is None or isinstance(run["merge"], dict))
    merge = run.get("merge") or {}
    if verified(directory, run, last):
        if run["state"] == "draft":
            outcome, decision = "verified draft", "hold for review"
            totals["drafts"] = 1
        elif (number(merge.get("pr")) and merge["pr"] == run["pr"] and merge.get("head") == run["head"]
              and re.fullmatch("[0-9a-f]{40}", merge.get("main") or "")
              and merge["main"] == merge.get("push_ci_passed_sha")):
            outcome, decision = f"verified release at {merge['main']}", "complete"
            totals["releases"] = 1
        else:
            decision = "confirm main and push CI"
    if totals["unknown"]:
        decision += ", reconcile pricing"
    tier = next(iter(models)) if len(models) == 1 else "mixed"
    history = " | " + ", ".join(failures) if failures else ""
    origin = f" at {last['revision']}" if last["revision"] != run["head"] else ""
    detail = (f"Task #{run['task']} PR #{run['pr']} {run['head']} | {run['arm']} "
              f"workload #{run['workload']} {tier} | {outcome} | {last['stage']} "
              f"evidence {sha}{origin}{history} | {decision}\n  {metrics(totals)}")
    return tier, totals, detail


def spend(known, unknown):
    return f"unknown ({known} known, {unknown} unpriced)" if unknown else str(known)


def metrics(t):
    return (f"spend {spend(t['known'], t['unknown'])}, failed spend "
            f"{spend(t['failed_known'], t['failed_unknown'])} | tokens in {t['input_tokens']} "
            f"(cached {t['cached_tokens']}), out {t['output_tokens']} | failures {t['failures']}, "
            f"retries {t['retries']}, repairs {t['repairs']} | lead {t['lead_ms']} ms, "
            f"wait {t['wait_ms']} ms | interventions {t['interventions']}, "
            f"regressions {t['regressions']}, file conflicts {t['file_conflicts']} | "
            f"advice accepted/rejected/failed {t['advice_accepted']}/{t['advice_rejected']}/{t['advice_failed']}")


def summary(label, t):
    count = t["drafts"] + t["releases"]
    rate = "n/a"
    if count:
        rate = "unknown" if t["unknown"] else str(Decimal(t["known"]) / count)
    return (f"{label} n={t['n']} | verified drafts {t['drafts']}, verified releases {t['releases']} "
            f"| cost per verified feature {rate}\n  {metrics(t)}")


def report(directory, replay=None):
    snapshot = json.loads((directory / "pilot.json").read_bytes())
    workloads = None
    if replay:
        raw = replay.read_bytes()
        require(hashlib.sha256(raw).hexdigest() == REPLAY_SHA)
        workloads = {task["pr"] for task in json.loads(raw)["tasks"]}

    events = defaultdict(list)
    database = (directory / "autonomy.sqlite3").resolve()
    # Immutable SQLite reads ignore recovery files. Require a closed snapshot.
    for suffix in ("-wal", "-journal"):
        sidecar = database.with_name(database.name + suffix)
        require(not sidecar.exists() or not sidecar.stat().st_size)
    uri = database.as_uri() + "?mode=ro&immutable=1"
    with closing(sqlite3.connect(uri, uri=True)) as db:
        db.row_factory = sqlite3.Row
        for row in db.execute("SELECT * FROM task_events ORDER BY task_id, sequence"):
            events[row["task_id"]].append(row)
    arms = {"baseline": Counter(), "pilot": Counter()}
    pairs = defaultdict(dict)
    details = []
    exclusions = Counter()
    runs = snapshot["runs"]
    require(len(runs) == len(events) and {r["task"] for r in runs} == events.keys())
    for run in sorted(runs, key=lambda r: r["task"]):
        tier, totals, detail = feature(directory, run, events[run["task"]], snapshot["tiers"])
        details.append(detail)
        arm = run["arm"]
        arms[arm].update(totals)
        if workloads is not None and run["workload"] not in workloads:
            exclusions["outside replay"] += 1
        elif tier == "mixed":
            exclusions["mixed tiers"] += 1
        else:
            pair = pairs[run["workload"], tier]
            require(arm not in pair)
            pair[arm] = totals

    matched = defaultdict(Counter)
    for (_, tier), pair in pairs.items():
        if len(pair) != 2:
            exclusions["unpaired"] += 1
            continue
        for arm, totals in pair.items():
            matched[tier, arm].update(totals)
    source = "#583 replay" if replay else "synthetic workloads"
    lines = [f"Offline owner report | {source} | USD microdollars",
             summary("All", arms["baseline"] + arms["pilot"])]
    lines.extend(summary(arm.title(), totals) for arm, totals in arms.items())
    lines.append(f"Matched pairs {sum(t['n'] for t in matched.values()) // 2} | excluded runs "
                 f"unpaired {exclusions['unpaired']}, mixed tiers {exclusions['mixed tiers']}, "
                 f"outside replay {exclusions['outside replay']}")
    lines.extend(summary(f"Matched {tier} {arm}", t) for (tier, arm), t in sorted(matched.items()))
    return "\n".join(lines + details)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--replay", type=Path)
    args = parser.parse_args()
    try:
        print(report(args.directory, args.replay))
    except (OSError, ValueError, TypeError, KeyError, IndexError, RecursionError, sqlite3.Error):
        sys.exit("Report unavailable. Check the offline journal, pilot metadata and workload.")
