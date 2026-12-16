"""Disposable fixture producer and black-box admission tests."""
import json
import sqlite3
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import patch

import scheduler as s

# Synthetic private exponents for the two fixture producers. Never use as real keys.
OBSERVER_D = int(
    "05e10f62d2a017d1f5fc522b4cf65692d4e458613f394075600b5a71ed585d3b228052a9782244e4"
    "0e5aaa820679d9fa3271ae5448f30fa3c9ba9761bc25b1f619f3a510d5d867f10ab002e29d47fe79"
    "dd89e49b01f60c8136f64b45d0da39a3836c464351a6ef65b542a0d60d3de415871e21150d7b7c0a"
    "b7555bbdb0c2a25da53e09fbb04f539511a0109e8d1ebc7557f78da72a937c3ea56e0200f6f1775e"
    "f91d8fc85131d111ce5181207f8fcc8210181f4788ab54b08daae1539d908bba5b363f223b2e092c"
    "5b7e8ca69ac29226dd3197035b608e3dba54445c5570f51538be08651b73334b5912f9f82d85c093"
    "8d63df417342b128df4e588073f5e431",
    16,
)
AUTHORITY_D = int(
    "135db7c5a202d200e191417b554e00c4ef30991a1066c941f043a2e5e349922c3e601432efb79063"
    "aa50676e8187736c72c9d755f9ba2c0549f80e1aeda292f8694a093d6a367f6343bdc21e51fcb4aa"
    "a47d377b7b6a1d2b293d9727f169e3e69418c53d6311e1c5d6457da2a6323131a30a184dbf8e3801"
    "aba65b443af2c00ef0889e37c883f6c511fa0a047e80dc54e84ccfe0f95bb9413b34c7234485318a"
    "899029733d62b12b8319de3da562991a43375591b0dbfceee3877c28f1bc32ca28fc1e0cd6e921d3"
    "482c32936bf50968a92cac74ec5a38ca391dedf807b5582495f4ff74f83163327c941cdd935b6964"
    "221599351a37f72501975337ae67a4dd",
    16,
)


def sign(record, key):
    modulus, private = key
    message = int.from_bytes(s.signature_block(record), 'big')
    return dict(record, sig=f"{pow(message, private, modulus):0512x}")


OBSERVER = s.OBSERVER, OBSERVER_D
READER = s.AUTHORITY, AUTHORITY_D


class Qualification(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(dir=Path.cwd())
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.saved = self.root / "events.json"
        self.db = sqlite3.connect(self.root / "shadow.db")
        self.addCleanup(self.db.close)
        self.db.executescript(s.SCHEMA)
        self.now = int(time.time())
        self.event = dict(repo="synthetic/narita", issue=622, revision="a" * 40, generation=7,
                          owner=None, source="fixture-observer", observed_at=self.now - 5)
        self.head = dict(repo="synthetic/narita", issue=622, revision="a" * 40, generation=7,
                         owner=None, source="fixture-reader", observed_at=self.now)
        self.good = sign(self.event, OBSERVER)
        self.proof = sign(self.head, READER)
        self.publish(self.proof)

    def publish(self, signed):
        with self.db:
            self.db.execute("INSERT OR REPLACE INTO authority VALUES(1,?)", (json.dumps(signed),))

    def snapshot(self):
        return tuple(self.db.iterdump())

    def start(self):
        with self.saved.open() as stream:
            return subprocess.Popen([sys.executable, "-B", s.__file__], cwd=self.root,
                                    stdin=stream, stdout=subprocess.PIPE, text=True)

    def result(self, process, code):
        with process:
            stdout, _ = process.communicate(timeout=10)
        self.assertEqual(process.returncode, code, stdout)
        return json.loads(stdout)

    def invoke(self, batch=None, code=0):
        if batch is not None:
            self.saved.write_text(json.dumps(batch))
        return self.result(self.start(), code)

    def refuse(self, batch, reason):
        before = self.snapshot()
        result = self.invoke(batch, 2)
        self.assertEqual((result["status"], result["reason"]), ("refused", reason))
        self.assertEqual(self.snapshot(), before)
        return result

    def test_saved_event_process_restart_and_replay(self):
        expected = dict(status="proposed", observation=self.event, worker="shadow-1")
        self.assertEqual(self.invoke([self.good]), expected)
        before = self.snapshot()
        # The first interpreter has exited. Reopen the same file in a new interpreter.
        self.assertEqual(self.invoke(), dict(expected, status="replay"))
        self.assertEqual(self.snapshot(), before)
        rows = self.db.execute("SELECT * FROM proposals").fetchall()
        self.assertEqual(rows, [(1, "synthetic/narita", 622, "a" * 40, 7,
                                 json.dumps(self.good), json.dumps(self.proof))])
        self.assertEqual(self.db.execute("SELECT * FROM reservations").fetchall(), [(1, "shadow-1")])

    def test_concurrent_duplicate(self):
        self.saved.write_text(json.dumps([self.good]))
        children = [self.start(), self.start()]
        self.assertCountEqual([self.result(p, 0)["status"] for p in children], ["replay", "proposed"])
        for table in ("proposals", "reservations"):
            self.assertEqual(self.db.execute(f"SELECT count(*) FROM {table}").fetchone(), (1,))

    def test_substitutions_and_scope(self):
        for field, value in dict(source="other", repo="other/repo", issue=623, revision="b" * 40,
                                 generation=8, observed_at=self.now, owner="other").items():
            with self.subTest(field=field):
                self.refuse([dict(self.good, **{field: value})], "signature")
                if field in ("source", "repo", "issue"):
                    self.refuse([sign(dict(self.event, **{field: value}), OBSERVER)], "scope")

    def test_untrusted_keys_and_malformed_input(self):
        self.refuse([sign(self.event, READER)], "signature")
        self.refuse([dict(self.good, trusted_key="mine")], "schema")
        self.refuse([dict(self.good, authority=self.proof)], "schema")
        self.refuse([self.event], "schema")
        self.refuse([sign(dict(self.event, generation=True), OBSERVER)], "schema")
        self.refuse([], "batch")
        self.saved.write_text('[{"issue":622,"issue":623}]')
        self.refuse(None, "duplicate field")

    def test_independent_authority_required(self):
        self.publish(sign(self.head, OBSERVER))
        self.refuse([self.good], "signature")
        self.publish(dict(self.proof, generation=8))
        self.refuse([self.good], "signature")
        for change in (dict(source="fixture-observer"), dict(repo="other/repo"), dict(issue=623)):
            self.publish(sign(dict(self.head, **change), READER))
            self.refuse([self.good], "scope")
        with self.db:
            self.db.execute("DELETE FROM authority")
        self.refuse([self.good], "missing authority")

    def test_conflict_reconciled_not_first_or_last_wins(self):
        for change in (dict(revision="b" * 40), dict(generation=8), dict(owner="busy")):
            other = sign(dict(self.event, **change), OBSERVER)
            self.refuse([other], "conflict")
            for index in (0, 1):
                batch = [self.good]
                batch.insert(index, other)
                result = self.refuse(batch, "conflict")
                self.assertEqual(result["authority"], self.head)
                self.assertEqual(result["conflicts"], [index])
        self.assertEqual(self.invoke([self.good])["status"], "proposed")

    def test_owned_even_when_both_agree(self):
        self.publish(sign(dict(self.head, owner="busy"), READER))
        self.refuse([sign(dict(self.event, owner="busy"), OBSERVER)], "owned")

    def test_stale_future_and_older_authority(self):
        for delta in (-120, 120):
            event = sign(dict(self.event, observed_at=self.now + delta), OBSERVER)
            self.refuse([self.good, event], "freshness: fixture-observer")
        for delta in (-120, 120, -10):
            self.publish(sign(dict(self.head, observed_at=self.now + delta), READER))
            reason = "authority predates observation" if delta == -10 else "freshness: fixture-reader"
            self.refuse([self.good], reason)

    def test_head_changes_between_validation_and_lock(self):
        # Commit a new signed head from another connection exactly at BEGIN, before lock acquisition.
        changed = dict(self.head, generation=8)
        signed = sign(changed, READER)
        snapshots = []

        def refresh(sql):
            if sql == "BEGIN IMMEDIATE":
                self.publish(signed)
                snapshots.append(self.snapshot())

        reader = sqlite3.connect(self.root / "shadow.db")
        self.addCleanup(reader.close)
        reader.set_trace_callback(refresh)
        result = s.admit(reader, [self.good])
        self.assertEqual(result, dict(status="refused", reason="conflict", authority=changed,
                                      conflicts=[0]))
        self.assertEqual(snapshots, [self.snapshot()])

    def test_freshness_rechecked_under_lock(self):
        before = self.snapshot()
        def clock():
            return self.now + 58 if self.db.in_transaction else self.now

        with patch.object(s.time, "time", clock):
            with self.assertRaisesRegex(s.Refused, "freshness: fixture-observer"):
                s.admit(self.db, [self.good])
        self.assertFalse(self.db.in_transaction)
        self.assertEqual(self.snapshot(), before)

    def test_authority_rechecked_even_on_replay(self):
        self.invoke([self.good])
        self.publish(sign(dict(self.head, generation=8), READER))
        self.refuse(None, "conflict")
        self.refuse([sign(dict(self.event, generation=8), OBSERVER)], "already reserved")

    def test_atomic_rollback_on_second_insert_failure(self):
        self.db.execute("""CREATE TRIGGER inject BEFORE INSERT ON reservations
            BEGIN SELECT RAISE(ABORT,'injected reservation failure'); END""")
        self.refuse([self.good], "storage failure")
        self.db.execute("DROP TRIGGER inject")
        self.assertEqual(self.invoke()["status"], "proposed")


if __name__ == "__main__":
    unittest.main()
