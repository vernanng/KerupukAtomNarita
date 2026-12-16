"""Recover only disposable copies. Verify the fixture by querying committed rows."""
import hashlib
import json
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from contextlib import closing
from pathlib import Path

if not __debug__:
    raise RuntimeError("assertions required")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def inspect(root):
    def read(name):
        db = sqlite3.connect((root / name).as_uri() + "?mode=ro", uri=True)
        assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        assert not db.execute("PRAGMA foreign_key_check").fetchall()
        return db

    with closing(read("dispatch.sqlite3")) as db:
        [(raw,)] = db.execute("SELECT data FROM controller")
        state = json.loads(raw)
        assert state["serial"] == 7 and list(state["leases"]) == ["621"]
        lease = state["leases"]["621"]
        assert lease["id"] == "7:621" and lease["revision"] == "a"*40
        assert not lease["uncertain"] and lease["reserved"] == ["docs/test"]
    with closing(read("autonomy.sqlite3")) as db:
        assert not db.execute("SELECT 1 FROM sqlite_master WHERE name='pressure'").fetchall()
        rows = db.execute("SELECT task_id,revision,event_id,sequence,attempt,stage,amount FROM reservations")
        assert rows.fetchall() == [(621, "a"*40, "b"*32, 1, 1, "build", 1000)]
        events = db.execute("SELECT task_id,revision,event_id,sequence,attempt,stage,"
                            "charge_usd_micros FROM task_events ORDER BY sequence").fetchall()
        if events:
            assert events == [(621, "a"*40, "b"*32, 1, 1, "build", 650),
                              (621, "a"*40, "d"*32, 2, 1, "review_passed", 0)]
    files = {name: (root / name).read_text() for name in ("claim.tmp", "claim", "review")
             if (root / name).is_file()}
    decision = "quarantine"
    if events and files == {"claim": "7:621 completed", "review": "7:621 reviewed"}:
        decision = "inspection only"
    return [files, len(events), 0 if events else 1000, 650 if events else 0, decision]


def quarantine(root):
    # This inspection process can open only the two recovered stores, read-only.
    sys.path.insert(0, str(Path("root").resolve()))
    from autonomy.dispatch import wake, REQUIRED, Observation
    from autonomy.ledger import Ledger, Event
    from autonomy.budget import Budget
    connect = sqlite3.connect

    def readonly(path):
        path = Path(path).resolve()
        assert path.parent == root and path.name in ("dispatch.sqlite3", "autonomy.sqlite3")
        return connect(path.as_uri() + "?mode=ro", uri=True)

    sqlite3.connect = readonly
    ledger = Ledger(root)
    budget = Budget(ledger)
    task = dict(number=621, packet=dict(dependencies=[], allowed_paths=["docs/test"]))
    receipt = Event(621, "a"*40, "b"*32, 1, "build", 1, 7000, "fixture-a",
                    500, 0, 150, 650, "c"*64)
    for action in (lambda: wake(root, [task], {621: Observation("ready", "a"*40)},
                                ledger, serial=8, now=8, capabilities=REQUIRED, external={}),
                   lambda: budget.complete(receipt)):
        try:
            action()
        except sqlite3.OperationalError as error:
            assert error.sqlite_errorcode == sqlite3.SQLITE_READONLY
        else:
            raise AssertionError("quarantine allowed a writer")


def check(stage, expected):
    disk = Path(stage + ".raw")
    original = digest(disk)
    with tempfile.TemporaryDirectory(dir=".") as td:
        root = Path(td).resolve()
        image = root / "copy.raw"
        shutil.copyfile(disk, image)
        subprocess.run(["e2fsck", "-p", "-E", "journal_only", image], check=True)
        subprocess.run(["debugfs", "-R", "rdump / " + td, image], check=True)
        for name in ("dispatch.sqlite3", "autonomy.sqlite3"):
            with closing(sqlite3.connect((root / name).as_uri() + "?mode=rw", uri=True)) as db:
                db.execute("PRAGMA schema_version").fetchone()  # Recover hot journals here only.

        def snapshot():
            return {p.name: digest(p) for p in root.iterdir() if p.is_file()}

        saved = snapshot()
        for iteration in range(2):
            observed = json.loads(subprocess.check_output([sys.executable, "-IB", __file__, str(root)]))
            assert observed == expected, (stage, observed)
            if iteration == 0:
                if observed[-1] == "quarantine":
                    subprocess.run([sys.executable, "-IB", __file__, str(root), "quarantine"], check=True)
                # Real stale serial through the dispatcher, on the recovered copy only.
                sys.path.insert(0, str(Path("root").resolve()))
                from autonomy.dispatch import wake, REQUIRED, Observation
                from autonomy.ledger import Ledger
                task = dict(number=621, packet=dict(dependencies=[], allowed_paths=["docs/test"]))
                result = wake(root, [task], {621: Observation("ready", "a"*40)}, Ledger(root),
                              serial=6, now=8, capabilities=REQUIRED, external={})
                assert not result["proposed"] and result["blocked"][621] == "duplicate or stale delivery"
        assert snapshot() == saved and digest(disk) == original
        print(stage, original, observed)


if len(sys.argv) == 3 and sys.argv[2] == "quarantine":
    quarantine(Path(sys.argv[1]))
elif len(sys.argv) == 2:
    print(json.dumps(inspect(Path(sys.argv[1]))))
else:
    check("claim", [{"claim.tmp": "7:"}, 0, 1000, 0, "quarantine"])
    check("worker", [{"claim": "7:621 completed"}, 0, 1000, 0, "quarantine"])
    for step in ("review", "full"):
        check(step, [{"claim": "7:621 completed", "review": "7:621 reviewed"},
                     2, 0, 650, "inspection only"])
