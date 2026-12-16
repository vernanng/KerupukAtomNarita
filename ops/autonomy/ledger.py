"""Offline controller journal. Only pass normalized event metadata."""

import re
import sqlite3
from contextlib import closing
from dataclasses import asdict, dataclass
from pathlib import Path


@dataclass(frozen=True)
class Event:
    task_id: int
    revision: str
    event_id: str
    sequence: int
    stage: str
    attempt: int
    time_ms: int
    model: str
    input_tokens: int
    cached_tokens: int
    output_tokens: int
    charge_usd_micros: int | None
    evidence_sha256: str

    def validate(self):
        for value in (self.task_id, self.sequence, self.attempt, self.time_ms,
                      self.input_tokens, self.cached_tokens, self.output_tokens):
            if type(value) is not int or not 0 <= value < 2**63:
                raise ValueError("invalid event counter")
        if not self.task_id or not self.sequence or not self.attempt:
            raise ValueError("task, sequence and attempt start at one")
        if self.cached_tokens > self.input_tokens:
            raise ValueError("cached tokens exceed input")
        price = self.charge_usd_micros
        if price is not None and (type(price) is not int or not 0 <= price < 2**63):
            raise ValueError("invalid charge")
        for value, pattern in (
            (self.revision, r"[0-9a-f]{40}"),
            (self.event_id, r"[0-9a-f]{32}"),
            (self.stage, r"(?:build|test|review|verify)(?:_failed|_passed)?"),
            (self.model, r"fixture-[a-z]"),
            (self.evidence_sha256, r"[0-9a-f]{64}"),
        ):
            if not isinstance(value, str) or not re.fullmatch(pattern, value):
                raise ValueError("invalid event identifier")


class Ledger:
    def __init__(self, directory):
        self.path = Path(directory) / "autonomy.sqlite3"
        with closing(sqlite3.connect(self.path)) as db:
            db.execute("""
                CREATE TABLE IF NOT EXISTS task_events (
                    task_id INTEGER NOT NULL, revision TEXT NOT NULL, event_id TEXT NOT NULL,
                    sequence INTEGER NOT NULL, stage TEXT NOT NULL, attempt INTEGER NOT NULL,
                    time_ms INTEGER NOT NULL, model TEXT NOT NULL,
                    input_tokens INTEGER NOT NULL, cached_tokens INTEGER NOT NULL,
                    output_tokens INTEGER NOT NULL, charge_usd_micros INTEGER,
                    evidence_sha256 TEXT NOT NULL,
                    PRIMARY KEY (task_id, revision, event_id),
                    UNIQUE (task_id, sequence)
                )
            """)

    def record(self, event: Event) -> bool:
        """Return False for exact replays. Reject conflicting history."""
        event.validate()
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            existing = db.execute("""
                SELECT * FROM task_events WHERE task_id=? AND revision=? AND event_id=?
            """, (event.task_id, event.revision, event.event_id)).fetchone()
            if existing:
                if Event(*existing) != event:
                    raise ValueError("conflicting event replay")
                return False
            db.execute("""
                INSERT INTO task_events VALUES (
                    :task_id, :revision, :event_id, :sequence, :stage, :attempt,
                    :time_ms, :model, :input_tokens, :cached_tokens, :output_tokens,
                    :charge_usd_micros, :evidence_sha256
                )
            """, asdict(event))
            return True

    def checkpoint(self, task_id: int) -> Event | None:
        with closing(sqlite3.connect(self.path)) as db:
            row = db.execute("""
                SELECT * FROM task_events WHERE task_id=? ORDER BY sequence DESC LIMIT 1
            """, (task_id,)).fetchone()
            return Event(*row) if row else None

    def summary(self, task_id: int) -> dict:
        totals = dict(input_tokens=0, cached_tokens=0, output_tokens=0,
                      known_usd_micros=0, unknown_charges=0)
        models = {}
        with closing(sqlite3.connect(self.path)) as db:
            rows = db.execute("""
                SELECT model, input_tokens, cached_tokens, output_tokens, charge_usd_micros
                FROM task_events WHERE task_id=?
            """, (task_id,))
            for model, inputs, cached, outputs, price in rows:
                usage = models.setdefault(model, dict.fromkeys(totals, 0))
                for group in (totals, usage):
                    group["input_tokens"] += inputs
                    group["cached_tokens"] += cached
                    group["output_tokens"] += outputs
                    if price is None:
                        group["unknown_charges"] += 1
                    else:
                        group["known_usd_micros"] += price
        return {**totals, "by_model": models}
