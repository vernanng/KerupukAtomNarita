"""Offline #592. Trusted fixtures in a fresh private directory, single controller."""

import hashlib
import json
import os
import sqlite3
import subprocess
from contextlib import closing, contextmanager
from pathlib import Path
from statistics import median
from tempfile import TemporaryDirectory
from types import ModuleType

REVIEW = "83923a90845f475bb2be5ecfad841c32fbaf3d25"
REPORT = "2db7210d23a4b9a04df09a1cd87a2e34f72f7236"
REPLAY = "11deebc37afe8417148443659e09851ad0b0d62e"
CHECKS = ("test", "review", "pull_request")
# Workload, baseline and pilot (inclusive input, USD micros, lead ms, regressions).
PAIRS = (
    (297, (1200, 90, 800, 0), (600, 60, 600, 0)),
    (302, (1800, 130, 1500, 1), (1050, 85, 950, 0)),
    (304, (1000, 80, 1000, 0), (550, 50, 750, 1)),
)
RUNS = [(pr, arm, values) for pr, *arms in PAIRS
        for arm, values in zip(("baseline", "pilot"), arms)]


def source(pin, path):
    return subprocess.check_output(["git", "--no-replace-objects", "cat-file", "blob",
                                    f"{pin}:{path}"], cwd=Path(__file__).resolve().parents[2],
                                   env={**os.environ, "GIT_NO_LAZY_FETCH": "1"})


def dependency(pin, name):
    path = f"ops/autonomy/{name}.py"
    module = ModuleType(name)
    module.__file__ = str(Path(__file__).with_name(name + ".py"))
    exec(compile(source(pin, path), path, "exec"), vars(module))
    return module


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def admission(approved, tool, task_cap, daily_cap, spent, cost):
    require(approved is True, "missing fixture approval")
    require(tool == "fixture-a", "unsupported tooling")
    require(all(type(n) is int and n >= 0 for n in (task_cap, daily_cap, spent, cost))
            and cost <= task_cap and spent + cost <= daily_cap, "budget exhausted")


def shadow(raw, replay):
    data = replay.load_snapshot(raw)
    paths = {r["pr"]: set(r["files"]) for r in json.loads(raw)["tasks"]}
    schedules = {}
    for slots in (1, 3):
        for policy in ("fifo", "exclusive"):
            run = replay.simulate(paths, slots, policy)
            schedules[f"{slots} {policy}"] = (run["batch_count"], run["overlap_pairs"])
    return data["historical_claims"], schedules


def connect(folder):
    db = sqlite3.connect(folder / "autonomy.sqlite3")
    db.row_factory = sqlite3.Row
    return db


def initialize(folder):
    with closing(connect(folder)) as db, db:
        db.execute("CREATE TABLE control(mode TEXT, completed INTEGER)")
        db.execute("INSERT INTO control VALUES ('active', 0)")
        db.execute("""CREATE TABLE task_events (
            task_id INTEGER PRIMARY KEY, revision, event_id, sequence, stage, attempt, model,
            input_tokens, cached_tokens, output_tokens, charge_usd_micros, evidence_sha256)""")


def reconcile(folder, db):
    # A crash can leave the next fixture's files outside the committed SQLite prefix.
    ids = [row[0] for row in db.execute("SELECT task_id FROM task_events ORDER BY task_id")]
    completed = db.execute("SELECT completed FROM control").fetchone()[0]
    require(len(ids) == completed and ids == list(range(1, len(ids)+1))
            and len(ids) <= len(RUNS), "foreign checkpoint")
    if len(ids) < len(RUNS):
        task = len(ids)+1
        run, _, _ = fixture(task)
        (folder / f"approved-{task}").unlink(missing_ok=True)
        (folder / (run["approval"] + ".json")).unlink(missing_ok=True)


@contextmanager
def checkpoint(folder, *, pause_on_failure=False):
    with closing(connect(folder)) as db:
        reconcile(folder, db)
        try:
            with db:
                yield db
        except Exception:
            if pause_on_failure:
                with db:
                    db.execute("UPDATE control SET mode='paused' WHERE mode='active'")
            raise
        finally:
            reconcile(folder, db)


def switch(folder, mode):
    with checkpoint(folder) as db:
        old = db.execute("SELECT mode FROM control").fetchone()[0]
        require((old, mode) in {("active", "paused"), ("paused", "active"),
                               ("active", "manual"), ("paused", "manual")}, "invalid transition")
        db.execute("UPDATE control SET mode=?", (mode,))


def fixture(task):
    workload, arm, (tokens, cost, lead, bugs) = RUNS[task-1]
    head = hashlib.sha1(f"{workload}-{arm}".encode()).hexdigest()
    checks = [{"name": name, "passed": True} for name in CHECKS]
    raw = json.dumps(dict(task=task, event=task, passed=True, plan={"head": head},
                          checks=checks), sort_keys=True).encode()
    digest = hashlib.sha256(raw).hexdigest()
    event = (task, head, task, 1, "verify_passed", 1, "fixture-a", tokens, 0, 100, cost, digest)
    run = dict(task=task, pr=task, head=head, approval=digest, workload=workload, arm=arm,
               state="draft", lead_ms=lead, regressions=bugs, wait_ms=0, repairs=0,
               interventions=0, file_conflicts=0, advice_accepted=0, advice_rejected=0,
               advice_failed=0)
    return run, event, raw


def receipts(head):
    return {name: (name, head, "success") for name in CHECKS}


def advance(folder, review, report, *, approved=False, tool="fixture-a",
            task_cap=150, daily_cap=500, collect=receipts):
    """Replay the committed prefix before admitting at most one more fixture."""
    runs = []
    with checkpoint(folder, pause_on_failure=True) as db:
        require(db.execute("SELECT mode FROM control").fetchone()[0] == "active", "stopped")
        rows = db.execute("SELECT * FROM task_events ORDER BY task_id").fetchall()
        spent = 0
        for task in range(1, min(len(rows)+1, len(RUNS))+1):
            run, event, raw = fixture(task)
            runs.append(run)
            head = run["head"]
            cost = event[-2]
            admission(approved, tool, task_cap, daily_cap, spent, cost)
            spent += cost
            if task <= len(rows):
                row = rows[task-1]
                require(tuple(row) == event and report.verified(folder, run, row), "stale checkpoint")
                continue
            proof = collect(head)
            for name in CHECKS:
                review.green(proof.get(name), name, head)
            peer = review.Report("peer", "Sol", head, True)
            require(review.verdict(peer, "author", "peer", "Sol", head, None), "review failed")
            (folder / (run["approval"] + ".json")).write_bytes(raw)
            (folder / f"approved-{task}").write_text(run["approval"])
            db.execute("INSERT INTO task_events VALUES (?,?,?,?,?,?,?,?,?,?,?,?)", event)
            db.execute("UPDATE control SET completed=?", (task,))
            row = db.execute("SELECT * FROM task_events WHERE task_id=?", (task,)).fetchone()
            require(report.verified(folder, run, row), "verification failed")
    return runs


def compare(folder, review, report, replay_file):
    with closing(connect(folder)) as db:
        require(db.execute("SELECT count(*) FROM task_events").fetchone()[0] == len(RUNS),
                "incomplete comparison")
    runs = advance(folder, review, report, approved=True)
    tiers = {"fixture-a": "standard"}
    (folder / "pilot.json").write_text(json.dumps(dict(tiers=tiers, runs=runs)))
    summary = report.report(folder, replay_file)
    require(f"Matched pairs {len(PAIRS)} |" in summary, "unmatched sample")
    arms = {"baseline": [], "pilot": []}
    with closing(connect(folder)) as db:
        for run, row in zip(runs, db.execute("SELECT * FROM task_events ORDER BY task_id")):
            _, totals, _ = report.feature(folder, run, [row], tiers)
            require(totals["drafts"] and not totals["unknown"], "unverified draft or unknown cost")
            arms[run["arm"]].append(totals)
    return {arm: dict(input_tokens=sum(t["input_tokens"] for t in rows),
                      micros_per_verified_draft=sum(t["known"] for t in rows)/len(rows),
                      median_ms=median(t["lead_ms"] for t in rows),
                      regressions=sum(t["regressions"] for t in rows))
            for arm, rows in arms.items()}


def main():
    review = dependency(REVIEW, "review")
    report = dependency(REPORT, "report")
    replay = dependency(REPLAY, "replay")
    with TemporaryDirectory() as tmp:
        folder = Path(tmp)
        replay_file = folder / "replay.json"
        replay_file.write_bytes(source(REPLAY, "ops/testdata/autonomy/replay.json"))
        claims, schedules = shadow(replay_file.read_bytes(), replay)
        initialize(folder)
        for _ in RUNS:
            advance(folder, review, report, approved=True)
        result = compare(folder, review, report, replay_file)
        switch(folder, "manual")
        print(json.dumps(dict(decision="NO-GO", historical_claims=claims,
                              simulated_batches_and_overlap_pairs=schedules,
                              synthetic_only=result), indent=2))


if __name__ == "__main__":
    main()
