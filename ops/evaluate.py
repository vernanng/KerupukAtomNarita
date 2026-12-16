"""Read-only team evaluation. Compare the same completed scopes at equal capacity."""
import argparse
import json
import re
import statistics
import subprocess
from collections import Counter
from datetime import datetime
from itertools import combinations
from pathlib import Path


def fetch():
    def gh(*args):
        return json.loads(subprocess.check_output(["gh", *args]))

    return dict(
        prs=gh("pr", "list", "--state", "merged", "--base", "main", "--limit", "30",
               "--json", "number,headRefName,createdAt,mergedAt,mergeCommit,changedFiles,files"),
        runs=gh("run", "list", "--branch", "main", "--event", "push", "--limit", "150",
                "--json", "workflowName,headSha,conclusion,updatedAt"),
        issues=gh("issue", "list", "--state", "all", "--limit", "200", "--json", "number,createdAt,body",
                  "--jq", '[.[] | {number,createdAt,'
                  r'scope:([.body | split("\n")[] | select(startswith("- **Claimed files / areas:** ")) '
                  ' | ltrimstr("- **Claimed files / areas:** ")][0] // ""),events:[.body | scan("(?im)^(?:Regression|Rework) of: #[0-9]+")]}]'))


def instant(value):
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def observed(prs, runs, issues, paths):
    created = {i["number"]: i["createdAt"] for i in issues}
    events = Counter()
    for issue in issues:
        for event in set(issue["events"]):
            if int(event.split("#")[1]) in paths:
                events[event.split()[0].lower()] += 1
    latest = {}
    for run in sorted(runs, key=lambda r: r["updatedAt"]):
        latest[run["headSha"], run["workflowName"]] = run
    days, times, failed, unknown, go_only = Counter(), [], [], [], []
    native_lag = {}
    native_verified = 0
    for pr in prs:
        n = pr["number"]
        workflows = ["Go CI"]
        for platform, name in (("ios", "iOS"), ("android", "Android")):
            if any(p.startswith(platform + "/") or p == f".github/workflows/{platform}.yml"
                   for p in paths[n]):
                workflows.append(name)
        checks = [latest.get((pr["mergeCommit"]["oid"], w), {}) for w in workflows]
        results = [c.get("conclusion") for c in checks]
        if any(result != "success" for result in results):
            (failed if "failure" in results else unknown).append(n)
            if results[0] == "success":
                go_only.append(n)
            continue
        verified = max(instant(c["updatedAt"]) for c in checks)
        if len(workflows) > 1:
            native_verified += 1
            lag = (verified - instant(checks[0]["updatedAt"])).total_seconds()
            if lag > 0:
                native_lag[str(n)] = lag
        days[verified.date().isoformat()] += 1
        match = re.match(r"issue-(\d+)-", pr["headRefName"])
        if match and int(match[1]) in created:
            times.append((verified - instant(created[int(match[1])])).total_seconds() / 60)
    concurrent = [(a["number"], b["number"]) for a, b in combinations(prs, 2)
                  if max(a["createdAt"], b["createdAt"]) < min(a["mergedAt"], b["mergedAt"])]
    return dict(native_verified=native_verified, native_after_go_seconds=native_lag,
                verified_by_utc_day=days, issue_to_verified_samples=len(times),
                median_minutes=round(statistics.median(times), 1) if times else None,
                failed_push=failed, incomplete_or_cancelled=unknown, green_go_without_native_success=go_only,
                concurrent_pairs=len(concurrent),
                concurrent_overlaps_excluding_root_readme=sum(bool((paths[a] & paths[b]) - {"README.md"})
                                                               for a, b in concurrent),
                reported_rework=events["rework"], reported_regressions=events["regression"])


def replay(paths, slots, scheduler=None, share=False):
    pending = []
    for n, files in paths.items():
        body = ("## Live State\n- **Status:** Backlog\n- **Ready:** yes\n"
                "- **Claimed files / areas:** " + ", ".join(sorted(files)) +
                "\n\n## Dependencies & Shared Interfaces\n")
        if share and "README.md" in files:
            body += "Shared files: README.md\n"
        pending.append(dict(number=n, state="OPEN", title=str(n), body=body))
    batches = []
    while pending:
        if scheduler:
            batch = [r["number"] for r in scheduler(pending, [], limit=slots) if r["scheduled"]]
        else:
            batch = [i["number"] for i in pending[:slots]]
        if not 0 < len(batch) <= slots or not set(batch) <= {i["number"] for i in pending}:
            raise ValueError("scheduler stalled or returned invalid work")
        batches.append(batch)
        pending = [i for i in pending if i["number"] not in batch]
    collisions = [paths[a] & paths[b] for batch in batches for a, b in combinations(batch, 2)]
    return dict(waves=len(batches), pairs_sharing_files=sum(map(bool, collisions)),
                pairs_excluding_root_readme=sum(bool(files - {"README.md"}) for files in collisions),
                batches=batches)


def report(prs, runs, issues):
    from team import paths as parse_scope, schedule
    paths = {p["number"]: {f["path"] for f in p["files"]} for p in sorted(prs, key=lambda p: p["number"])}
    if not prs or any(not paths[p["number"]] or len(paths[p["number"]]) != p["changedFiles"] for p in prs):
        raise ValueError("empty or incomplete PR scopes")
    metrics = observed(prs, runs, issues, paths)
    scopes = {i["number"]: i["scope"] for i in issues if "scope" in i}
    sampled = valid = covered = 0
    for pr in prs:
        match = re.match(r"issue-(\d+)-", pr["headRefName"])
        if match and int(match[1]) in scopes:
            sampled += 1
            wanted, invalid = parse_scope(scopes[int(match[1])])
            if wanted and not invalid:
                valid += 1
                covered += all(any(path == claim or path.startswith(claim.rstrip("/") + "/") for claim in wanted)
                               for path in paths[pr["number"]] - {"README.md"})
    metrics["scope_audit"] = dict(sampled=sampled, parseable=valid, covered_except_root_readme=covered)
    return dict(observed=metrics,
                simulated={slots: dict(fifo=replay(paths, slots), exclusive=replay(paths, slots, schedule),
                                       shared_readme=replay(paths, slots, schedule, True))
                           for slots in (2, 3, 5)})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--save", type=Path, help="save a new GitHub snapshot for replay")
    group.add_argument("--input", type=Path, help="read a previous snapshot offline")
    args = parser.parse_args()
    data = json.loads(args.input.read_text()) if args.input else fetch()
    if args.save:
        with args.save.open("x") as out:
            json.dump(data, out)
    print(json.dumps(report(**data), indent=2))
