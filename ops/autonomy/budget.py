"""Offline admission control for fixture attempts in the controller journal."""

import sqlite3
import time
from contextlib import closing
from dataclasses import dataclass

from .ledger import Event, Ledger


@dataclass(frozen=True)
class Capability:
    # USD micros per million tokens, in uncached input, cached input, output order.
    rates: tuple[int, int, int] | None = None
    available: bool = False


@dataclass(frozen=True)
class Decision:
    allowed: bool
    reason: str
    task_remaining: int
    daily_remaining: int
    reserved: int = 0


def valid_amount(value):
    return type(value) is int and 0 <= value < 2**63


class Budget:
    def __init__(self, ledger: Ledger, *, task_limit=0, daily_limit=0,
                 allowlist=None, approved=False, clock=time.time):
        if not valid_amount(task_limit) or not valid_amount(daily_limit):
            raise ValueError("invalid budget")
        self.ledger = ledger
        self.task_limit = task_limit
        self.daily_limit = daily_limit
        self.allowlist = allowlist or {}
        self.approved = approved
        self.clock = clock
        with closing(sqlite3.connect(ledger.path)) as db:
            db.executescript("""
                CREATE TABLE IF NOT EXISTS budget_stop (id INTEGER PRIMARY KEY);
                CREATE TABLE IF NOT EXISTS reservations (
                    task_id INTEGER NOT NULL, revision TEXT NOT NULL, event_id TEXT NOT NULL,
                    sequence INTEGER NOT NULL, attempt INTEGER NOT NULL, stage TEXT NOT NULL,
                    provider TEXT NOT NULL, model TEXT NOT NULL, day INTEGER NOT NULL,
                    amount INTEGER NOT NULL,
                    PRIMARY KEY (task_id, revision, event_id), UNIQUE (task_id, sequence)
                );
            """)

    def set_stopped(self, stopped: bool):
        if type(stopped) is not bool:
            raise ValueError("expected boolean")
        with closing(sqlite3.connect(self.ledger.path)) as db, db:
            if stopped:
                db.execute("INSERT OR IGNORE INTO budget_stop VALUES (1)")
            else:
                db.execute("DELETE FROM budget_stop")

    def reserve(self, provider: str, request: Event) -> Decision:
        """Request counters bound total input and output. Only a fresh grant may dispatch."""
        request.validate()
        with closing(sqlite3.connect(self.ledger.path)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            day = int(self.clock() // 86400)
            task = self.task_limit
            daily = self.daily_limit
            unknown = False
            # A confirmed journal row replaces its hold. Include pre-gate history once.
            rows = db.execute("""
                WITH events AS (
                    SELECT task_id, revision, event_id, sequence, attempt, model,
                           replace(replace(stage, '_failed', ''), '_passed', '') AS stage,
                           time_ms, charge_usd_micros FROM task_events
                )
                SELECT r.task_id, r.day, r.amount, e.charge_usd_micros
                FROM reservations r LEFT JOIN events e
                  USING (task_id, revision, event_id, sequence, attempt, model, stage)
                UNION ALL
                SELECT e.task_id, e.time_ms / 86400000, NULL, e.charge_usd_micros
                FROM events e LEFT JOIN reservations r
                  USING (task_id, revision, event_id, sequence, attempt, model, stage)
                WHERE r.amount IS NULL
            """)
            for owner, booked, hold, actual in rows:
                amount = actual if actual is not None else hold
                if amount is None:
                    unknown = True
                    continue
                if owner == request.task_id:
                    task -= amount
                if booked == day or actual is None:
                    daily -= amount

            def deny(reason):
                return Decision(False, reason, max(task, 0), max(daily, 0))

            if db.execute("SELECT 1 FROM budget_stop").fetchone():
                return deny("stopped")
            if self.approved is not True:
                return deny("offline")
            if unknown:
                return deny("unbounded charge")
            if request.charge_usd_micros is not None or "_" in request.stage:
                return deny("invalid request")
            capability = self.allowlist.get((provider, request.model, request.stage))
            if not capability:
                return deny("not allowed")
            if capability.available is not True:
                return deny("unavailable")
            rates = capability.rates
            if not isinstance(rates, tuple) or len(rates) != 3 or not all(map(valid_amount, rates)):
                return deny("unknown rates")
            if db.execute("""
                SELECT 1 FROM reservations WHERE task_id=?1 AND
                    (sequence=?2 OR (revision=?3 AND event_id=?4))
                UNION ALL
                SELECT 1 FROM task_events WHERE task_id=?1 AND
                    (sequence=?2 OR (revision=?3 AND event_id=?4))
            """, (request.task_id, request.sequence, request.revision, request.event_id)).fetchone():
                return deny("duplicate")
            # Cache hits are uncertain. Round the worst case up to a whole microdollar.
            cost = (request.input_tokens * max(rates[:2]) + request.output_tokens * rates[2]
                    + 999999) // 1000000
            if not cost:
                return deny("empty bound")
            if cost > task:
                return deny("task exhausted")
            if cost > daily:
                return deny("daily exhausted")
            db.execute("INSERT INTO reservations VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                       (request.task_id, request.revision, request.event_id, request.sequence,
                        request.attempt, request.stage, provider, request.model, day, cost))
            return Decision(True, "reserved", task - cost, daily - cost, cost)

    def complete(self, event: Event) -> bool:
        """Immutable reservations let Ledger.record atomically publish the settlement."""
        event.validate()
        with closing(sqlite3.connect(self.ledger.path)) as db:
            row = db.execute("""
                SELECT stage FROM reservations WHERE task_id=? AND revision=? AND event_id=?
                    AND sequence=? AND attempt=? AND model=?
            """, (event.task_id, event.revision, event.event_id, event.sequence,
                  event.attempt, event.model)).fetchone()
        if not row or row[0] != event.stage.split("_")[0]:
            raise ValueError("no matching reservation")
        # A NULL journal entry would prevent a late invoice from settling this key.
        if event.charge_usd_micros is None:
            return False
        return self.ledger.record(event)
