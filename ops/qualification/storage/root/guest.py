"""Guest only. Stop at named serial markers on the host."""
import os
import sqlite3
import sys
import time
from dataclasses import replace
from pathlib import Path

sys.path.insert(0, "/")
from autonomy.budget import Budget, Capability
from autonomy.dispatch import Observation, REQUIRED, wake
from autonomy.ledger import Event, Ledger

root = Path("/case")
revision = "a" * 40
ledger = Ledger(root)
budget = Budget(ledger, task_limit=1000, daily_limit=1000, approved=True,
                allowlist={("fake", "fixture-a", "build"): Capability((1000000, 0, 1000000), True)})
task = dict(number=621, packet=dict(dependencies=[], allowed_paths=["docs/test"]))
result = wake(root, [task], {621: Observation("ready", revision)}, ledger,
              serial=7, now=7, capabilities=REQUIRED, external={})
assert result["proposed"] == [621]
job = Event(621, revision, "b"*32, 1, "build", 1, 7000, "fixture-a",
            500, 0, 500, None, "c"*64)
assert budget.reserve("fake", job).reserved == 1000


def checkpoint(stage, name, data):
    with (root / name).open("x") as output:
        output.write(data)
        output.flush()
        os.fsync(output.fileno())
    fd = os.open(root, os.O_RDONLY)
    os.fsync(fd)
    os.close(fd)
    print("CUT", stage, flush=True)
    time.sleep(2)


checkpoint("claim", "claim.tmp", "7:")
(root / "claim.tmp").unlink()
checkpoint("worker", "claim", "7:621 completed")
assert budget.complete(replace(job, output_tokens=150, charge_usd_micros=650))
assert ledger.record(replace(job, event_id="d"*32, sequence=2, stage="review_passed",
                             input_tokens=0, output_tokens=0, charge_usd_micros=0))
checkpoint("review", "review", "7:621 reviewed")

# Apply the page limit to the connection used by Ledger.record. The TEMP
# trigger forces that specific INSERT to allocate pages in the main file.
connect = sqlite3.connect


def limited(path):
    db = connect(path)
    pages = db.execute("PRAGMA page_count").fetchone()[0]
    db.execute(f"PRAGMA max_page_count={pages}")
    db.execute("""CREATE TEMP TRIGGER pressure BEFORE INSERT ON task_events
                  BEGIN INSERT INTO task_events SELECT 622,NEW.revision,NEW.event_id,
                      NEW.sequence,NEW.stage,1,1,NEW.model,0,0,0,0,zeroblob(1048576); END""")
    return db


sqlite3.connect = limited
try:
    ledger.record(replace(job, event_id="e"*32, sequence=3, stage="verify_passed",
                          input_tokens=0, output_tokens=0, charge_usd_micros=0))
except sqlite3.OperationalError as error:
    assert error.sqlite_errorcode == sqlite3.SQLITE_FULL
    print("CUT full", flush=True)
else:
    raise AssertionError("write failure was not exercised")
