"""Offline shadow admission for one pinned synthetic issue. Read a JSON batch on stdin."""
import hashlib
import json
import re
import sqlite3
import sys
import time
from contextlib import closing

REPO, ISSUE = "synthetic/narita", 622
WORKER = "shadow-1"
MAX_AGE = 60
# Synthetic RSA-2048 public moduli (exponent 65537), pinned by role.
OBSERVER = int(
    "9ec19573ec7a315ece59409e8ce219a6491dc627685f52062bbedd6ea05c40143952ecacdc36f52b"
    "7bcde1e7d7e7939258611f88f144f0cb8284cf9e7c9e0540a66bb26ad78568e4f53f2330dad46941"
    "152d0e1fb42a73bd47c7b2ccdafb1820998e786a509d10a0d226d3aa25c17c16b311a2e15d680eff"
    "d420cfe800e0ca8eaa89bcf2b4aa86375972fefbe9b5f60c61a18843f1231d0ff183fcee8b224f8d"
    "220ee2a01c3851af7799792472312bc189711684f19ae5d701ec6dddf6d20f369ea13c632976a64e"
    "fa280c2679aceb153205b6826c5f092264903b70302dd23b95381c0228e831fda38222bd77f53501"
    "82a7325ce4bb490ff63d017137064029",
    16,
)
AUTHORITY = int(
    "a332d44c084f65cde2a45becde2bfaf628032b70a917b8ec00d78447b3599de646c88d835f0cad40"
    "b4c91e3722ba04033b9f8e3b16d1158b13907a49caeba4d9ca8e7c14c930797541b448f2abfec549"
    "5871e4d54503ce01db5ac44e1968295c22df07151c408bd31a14ddde7bfecb7da771612275c72b7b"
    "006dc7018ddfc6207e6f4cf728144ef9797ef55277ae370079efb2a62d8184f92239719b06dc6c42"
    "8c9ba40445df6e80fecd678daf7b5e91131c422a10c9cd9b81ec0f971b5183834036a78248996bf5"
    "99e53231887cd05980264165a954b46d57be98be4031012a5612f7ad0d07ae2153991d66faf0a0ec"
    "39116d79a5f82701558665c6d5469a4d",
    16,
)

SCHEMA = """
CREATE TABLE authority (slot INTEGER PRIMARY KEY CHECK(slot=1), signed TEXT NOT NULL);
CREATE TABLE proposals (
    id INTEGER PRIMARY KEY, repo TEXT NOT NULL, issue INTEGER NOT NULL,
    revision TEXT NOT NULL, generation INTEGER NOT NULL,
    observation TEXT NOT NULL, authority TEXT NOT NULL, UNIQUE(repo,issue));
CREATE TABLE reservations (
    proposal INTEGER PRIMARY KEY REFERENCES proposals(id), worker TEXT NOT NULL UNIQUE);
"""


class Refused(ValueError):
    pass


def unique_fields(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise Refused("duplicate field")
    return obj


def signature_block(record):
    # Exact RSA PKCS#1 v1.5 SHA-256 encoding, for these offline fixtures only.
    data = json.dumps(record, sort_keys=True, separators=(",", ":")).encode()
    prefix = bytes.fromhex("3031300d060960864801650304020105000420")
    return b"\x00\x01" + b"\xff" * 202 + b"\x00" + prefix + hashlib.sha256(data).digest()


def verify(signed, source, modulus):
    fields = {"source", "repo", "issue", "revision", "generation", "owner", "observed_at", "sig"}
    if not isinstance(signed, dict) or signed.keys() != fields:
        raise Refused("schema")
    record = signed.copy()
    sig = record.pop("sig")
    if not isinstance(sig, str) or not re.fullmatch("[0-9a-f]{512}", sig):
        raise Refused("signature")
    n = int(sig, 16)
    if n >= modulus or pow(n, 65537, modulus).to_bytes(256, "big") != signature_block(record):
        raise Refused("signature")
    if record["source"] != source or record["repo"] != REPO or record["issue"] != ISSUE:
        raise Refused("scope")
    for field in ("issue", "generation", "observed_at"):
        if type(record[field]) is not int or not 0 < record[field] < 2**63:
            raise Refused("schema")
    rev = record["revision"]
    if not isinstance(rev, str) or not re.fullmatch("[0-9a-f]{40}", rev):
        raise Refused("revision")
    if record["owner"] is not None and not isinstance(record["owner"], str):
        raise Refused("owner")
    return record


def check_age(records):
    now = int(time.time())
    for record in records:
        if not 0 <= now - record["observed_at"] <= MAX_AGE:
            raise Refused("freshness: " + record["source"])


def read_authority(db):
    row = db.execute("SELECT signed FROM authority WHERE slot=1").fetchone()
    if not row:
        raise Refused("missing authority")
    signed = json.loads(row[0], object_pairs_hook=unique_fields)
    return verify(signed, "fixture-reader", AUTHORITY), signed


def admit(db, batch):
    if not isinstance(batch, list) or not batch:
        raise Refused("batch")
    events = [verify(item, "fixture-observer", OBSERVER) for item in batch]
    check_age(events)
    with db:
        db.execute("BEGIN IMMEDIATE")
        # A writer may have refreshed the head while we waited. Even replays recheck it.
        head, proof = read_authority(db)
        check_age([head, *events])
        if any(e["observed_at"] > head["observed_at"] for e in events):
            raise Refused("authority predates observation")
        fields = ("revision", "generation", "owner")
        conflicts = [i for i, e in enumerate(events) if any(e[k] != head[k] for k in fields)]
        if conflicts:
            return dict(status="refused", reason="conflict", authority=head, conflicts=conflicts)
        if head["owner"] is not None:
            raise Refused("owned")
        status = reserve(db, head, batch[0], proof)
        return dict(status=status, observation=events[0], worker=WORKER)


def reserve(db, head, observation, proof):
    row = db.execute("""
        SELECT revision,generation,worker FROM proposals p
        JOIN reservations r ON p.id=r.proposal WHERE repo=? AND issue=?
    """, (REPO, ISSUE)).fetchone()
    revision, generation = head["revision"], head["generation"]
    if row:
        if row != (revision, generation, WORKER):
            raise Refused("already reserved")
        return "replay"
    cur = db.execute("""
        INSERT INTO proposals (repo,issue,revision,generation,observation,authority)
        VALUES (?,?,?,?,?,?)
    """, (REPO, ISSUE, revision, generation, json.dumps(observation), json.dumps(proof)))
    db.execute("INSERT INTO reservations VALUES (?,?)", (cur.lastrowid, WORKER))
    return "proposed"


def main():
    try:
        batch = json.load(sys.stdin, object_pairs_hook=unique_fields)
        with closing(sqlite3.connect("file:shadow.db?mode=rw", uri=True)) as db:
            db.execute("PRAGMA foreign_keys=ON")
            result = admit(db, batch)
    except Refused as error:
        result = dict(status="refused", reason=str(error))
    except (ValueError, RecursionError):
        result = dict(status="refused", reason="invalid input")
    except sqlite3.Error:
        result = dict(status="refused", reason="storage failure")
    print(json.dumps(result, sort_keys=True))
    return 2 if result["status"] == "refused" else 0


if __name__ == "__main__":
    sys.exit(main())
