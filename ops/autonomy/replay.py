"""Offline #555 replay. All tasks are ready in ascending PR order.

files are final GitHub paths. claims are #559-style parsed issue scopes
from issue-N-* branches, never assumed available at intake. An empty list
means sampled but unusable, an absent key means no sample.
"""
import hashlib
import json
from itertools import combinations
from pathlib import Path

FIXTURE = Path(__file__).resolve().parents[1] / "testdata/autonomy/replay.json"
README = {"README.md"}


def simulate(paths, slots, policy):
    pending = list(paths)
    batches = []
    pairs = other = 0
    while pending:
        batch, locked = [], set()
        for pr in pending:
            if policy != "fifo" and locked.intersection(paths[pr]):
                continue
            batch.append(pr)
            locked.update(paths[pr])
            if policy == "serialized_readme":
                locked -= README
            if len(batch) == slots:
                break
        for a, b in combinations(batch, 2):
            common = paths[a] & paths[b]
            pairs += bool(common)
            other += bool(common - README)
        batches.append(batch)
        pending = [pr for pr in pending if pr not in batch]

    if sorted(pr for batch in batches for pr in batch) != sorted(paths):
        raise ValueError("expected every PR exactly once")
    return dict(batches=batches, batch_count=len(batches), overlap_pairs=pairs,
                pairs_except_root_readme=other, utilization=len(paths) / (slots * len(batches)))


def validate_paths(items, pr):
    if (not isinstance(items, list) or
            any(not isinstance(p, str) or not p.strip() or
                set(p.rstrip("/").split("/")) & {"", ".", ".."} for p in items)
            or len(items) != len(set(items))):
        raise ValueError(f"invalid or duplicate paths for #{pr}")


def report(data):
    tasks = data["tasks"]
    ids = [row["pr"] for row in tasks] + data["native"] + [356]
    if (data["cutoff"] != "2026-12-13T21:31:31Z" or
            data["truncated"] != {"pr": 356, "returned": 100, "changed": 111} or
            len(tasks) != 82 or len(ids) != 120 or len(set(ids)) != len(ids) or
            any(type(n) is not int or not 297 <= n <= 574 for n in ids)):
        raise ValueError("expected 120 unique PRs through #574 including 82 tasks")

    paths = {}
    sampled = parseable = covered = 0
    for row in sorted(tasks, key=lambda r: r["pr"]):
        pr, files = row["pr"], row["files"]
        validate_paths(files, pr)
        if not files or len(files) != row["changed"] or any(
                p.startswith(("android/", "ios/")) or p.endswith("/") for p in files):
            raise ValueError(f"incomplete or ineligible file list for #{pr}")
        paths[pr] = set(files)
        if "claims" in row:
            sampled += 1
            claims = row["claims"]
            validate_paths(claims, pr)
            if claims:
                parseable += 1
                covered += all(any(p == c or p.startswith(c.rstrip("/") + "/") for c in claims)
                               for p in paths[pr] - README)
    if sampled != 76:
        raise ValueError("expected 76 historical claim samples")
    return dict(cutoff=data["cutoff"], tasks=len(paths), intake_paths="unknown",
                historical_claims=dict(sampled=sampled, parseable=parseable,
                                       covered_except_root_readme=covered),
                model="Equal batches using final paths. One owner serializes root README "
                      "integration outside worker batches. No elapsed time estimate.",
                simulated={s: {p: simulate(paths, s, p)
                               for p in ("fifo", "exclusive", "serialized_readme")}
                           for s in (2, 3, 5)})


def load_snapshot(raw):
    result = report(json.loads(raw))
    if hashlib.sha256(raw).hexdigest() != "9c01029cfedf76d655ceea4230a1aeaef893cf7087f78b940f074e1f6054d59e":
        raise ValueError("frozen #574 workload changed")
    return result


if __name__ == "__main__":
    print(json.dumps(load_snapshot(FIXTURE.read_bytes()), indent=2))
