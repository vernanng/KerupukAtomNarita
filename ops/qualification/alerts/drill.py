#!/usr/bin/env python3
"""Offline qualification harness for #623 alert delivery and operator controls."""

import hashlib
import json
import multiprocessing
import os
import socket
import sqlite3
import sys
import tempfile
import time

FORBIDDEN_KEYS = frozenset({
    "private_prompt", "prompt", "provider_payload", "raw_payload",
    "account_id", "account_identifier", "secret", "api_key",
})
SENTINELS = (
    "SECRET_PROMPT_DO_NOT_LEAK_991",
    "PROVIDER_RAW_TOKEN_882",
    "ACCT-SENSITIVE-77319",
)
TABLES = ("claims", "holds", "financial_records", "telemetry_exporters")


def setup_synthetic_db(db_path: str) -> None:
    conn = sqlite3.connect(db_path)
    try:
        conn.executescript("""
            CREATE TABLE claims (
                claim_id TEXT PRIMARY KEY, lease_owner TEXT, state TEXT,
                overdue_sec INTEGER, fixture_amount_usd REAL,
                private_prompt TEXT, account_identifier TEXT
            );
            CREATE TABLE holds (
                hold_id TEXT PRIMARY KEY, provider TEXT, state TEXT,
                unknown_exposure_status TEXT, fixture_amount_usd REAL,
                provider_payload TEXT, account_identifier TEXT
            );
            CREATE TABLE financial_records (
                record_id TEXT PRIMARY KEY, period TEXT, budget_usd REAL,
                actual_spend_usd REAL, fixture_amount_usd REAL,
                state TEXT, account_identifier TEXT
            );
            CREATE TABLE telemetry_exporters (
                exporter_id TEXT PRIMARY KEY, state TEXT,
                last_heartbeat_age_sec INTEGER, threshold_sec INTEGER
            );
        """)
        conn.execute(
            "INSERT INTO claims VALUES (?,?,?,?,?,?,?)",
            ("CLM-101", "worker-a", "overdue", 420, 125.0, SENTINELS[0], SENTINELS[2]),
        )
        conn.execute(
            "INSERT INTO claims VALUES (?,?,?,?,?,?,?)",
            ("CLM-102", "worker-b", "active", 0, 50.0, SENTINELS[0], SENTINELS[2]),
        )
        conn.execute(
            "INSERT INTO holds VALUES (?,?,?,?,?,?,?)",
            ("HLD-201", "prov-alpha", "unresolved_timeout", "unquantified_provider_hold",
             250.0, json.dumps({"raw": SENTINELS[1]}), SENTINELS[2]),
        )
        conn.execute(
            "INSERT INTO financial_records VALUES (?,?,?,?,?,?,?)",
            ("FIN-301", "2026-04", 500.0, None, 640.5, "overrun", SENTINELS[2]),
        )
        conn.execute(
            "INSERT INTO telemetry_exporters VALUES (?,?,?,?)",
            ("EXP-401", "heartbeat_lost", 900, 60),
        )
        conn.commit()
    finally:
        conn.close()


def snapshot_db(db_path: str) -> dict:
    with open(db_path, "rb") as fh:
        file_sha256 = hashlib.sha256(fh.read()).hexdigest()
    conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    try:
        rows = {
            t: conn.execute(f"SELECT * FROM {t} ORDER BY 1").fetchall()
            for t in TABLES
        }
    finally:
        conn.close()
    canonical = json.dumps(rows, separators=(",", ":"), sort_keys=True).encode()
    return {
        "file_sha256": file_sha256,
        "tables_sha256": hashlib.sha256(canonical).hexdigest(),
        "row_counts": {t: len(rows[t]) for t in TABLES},
    }


def verify_readonly(conn: sqlite3.Connection) -> bool:
    try:
        conn.execute("DELETE FROM claims WHERE 1=0")
    except sqlite3.OperationalError as exc:
        return "readonly" in str(exc).lower()
    return False


def send_rpc(sock: socket.socket, rfile, msg: dict) -> dict:
    wire = (json.dumps(msg, separators=(",", ":"), sort_keys=True) + "\n").encode()
    sock.sendall(wire)
    line = rfile.readline()
    if not line:
        raise RuntimeError("receiver closed connection unexpectedly")
    return json.loads(line)


def receiver_worker(sock: socket.socket) -> None:
    sock.settimeout(5.0)
    rfile = sock.makefile("r", encoding="utf-8")
    alerts, dedupe_idx, acks, handoffs = {}, {}, {}, []
    suppressed = 0
    try:
        for line in rfile:
            req = json.loads(line)
            op = req["op"]
            if op == "alert":
                p = req["payload"]
                dk = p["dedupe_key"]
                if dk in dedupe_idx:
                    suppressed += 1
                    resp = {"ok": True, "status": "duplicate_suppressed",
                            "dedupe_key": dk, "existing_alert_id": dedupe_idx[dk],
                            "recipient": p["recipient"]}
                else:
                    aid = p["alert_id"]
                    dedupe_idx[dk] = aid
                    alerts[aid] = {"payload": p, "assignee": p["recipient"], "acked": False}
                    resp = {"ok": True, "status": "received", "alert_id": aid,
                            "recipient": p["recipient"], "received_alert": p}
            elif op == "ack":
                aid = req["alert_id"]
                alerts[aid]["acked"] = True
                acks[aid] = {"operator": req["operator"], "acked_at_ns": time.time_ns()}
                resp = {"ok": True, "status": "acked", "alert_id": aid, "operator": req["operator"]}
            elif op == "handoff":
                aid = req["alert_id"]
                alerts[aid]["assignee"] = req["to_operator"]
                rec = {"alert_id": aid, "from": req["from_operator"],
                       "to": req["to_operator"], "reason": req["reason"]}
                handoffs.append(rec)
                resp = {"ok": True, "status": "handed_off", **rec}
            elif op == "summary":
                resp = {"ok": True, "unique_alerts": len(alerts),
                        "suppressed_duplicates": suppressed, "acks": acks,
                        "handoffs": handoffs,
                        "assignees": {k: v["assignee"] for k, v in alerts.items()}}
            elif op == "shutdown":
                sock.sendall(b'{"ok":true,"status":"bye"}\n')
                break
            else:
                resp = {"ok": False, "error": f"unknown_op:{op}"}
            sock.sendall((json.dumps(resp, separators=(",", ":")) + "\n").encode())
    finally:
        rfile.close()
        sock.close()


def evaluate_scenarios(conn: sqlite3.Connection) -> list:
    conn.row_factory = sqlite3.Row
    scenarios = []
    claims = conn.execute("SELECT claim_id, state, overdue_sec, fixture_amount_usd FROM claims").fetchall()
    [ok_claim] = [row for row in claims if row["state"] == "active" and row["overdue_sec"] == 0]
    if ok_claim["state"] != "active":
        raise ValueError("healthy control must have an active lease")
    scenarios.append({
        "scenario": "healthy_control", "originating_transition": f"lease:{ok_claim['state']}->{ok_claim['state']}",
        "expected_recipient": None, "alert": None,
    })
    [od] = [row for row in claims if row["state"] == "overdue" and row["overdue_sec"] > 0]
    scenarios.append({
        "scenario": "overdue_lease", "originating_transition": "lease:active->overdue",
        "expected_recipient": "ops-primary@local",
        "alert": {
            "alert_id": "ALRT-LEASE-101", "dedupe_key": f"overdue_lease:{od['claim_id']}",
            "scenario": "overdue_lease", "originating_transition": "lease:active->overdue",
            "recipient": "ops-primary@local", "subject_ref": od["claim_id"],
            "overdue_sec": od["overdue_sec"], "action": "inspect_lease_and_confirm_ownership",
            "amounts": {"amount_basis": "fixture_separated", "fixture_amount_usd": od["fixture_amount_usd"],
                        "unknown_exposure_usd": None, "unknown_exposure_status": "none", "actual_spend_usd": None},
        },
    })
    hd = conn.execute("SELECT hold_id, provider, unknown_exposure_status, fixture_amount_usd FROM holds WHERE state='unresolved_timeout'").fetchone()
    scenarios.append({
        "scenario": "unresolved_provider_exposure", "originating_transition": "exposure:pending->unresolved_timeout",
        "expected_recipient": "risk-oncall@local",
        "alert": {
            "alert_id": "ALRT-HOLD-201", "dedupe_key": f"unresolved_exposure:{hd['hold_id']}",
            "scenario": "unresolved_provider_exposure", "originating_transition": "exposure:pending->unresolved_timeout",
            "recipient": "risk-oncall@local", "subject_ref": hd["hold_id"],
            "provider": hd["provider"], "action": "reconcile_provider_hold",
            "amounts": {"amount_basis": "fixture_separated", "fixture_amount_usd": hd["fixture_amount_usd"],
                        "unknown_exposure_usd": None, "unknown_exposure_status": hd["unknown_exposure_status"],
                        "actual_spend_usd": None},
        },
    })
    fn = conn.execute("SELECT record_id, budget_usd, actual_spend_usd, fixture_amount_usd FROM financial_records WHERE state='overrun' AND fixture_amount_usd > budget_usd").fetchone()
    scenarios.append({
        "scenario": "spending_overrun", "originating_transition": "spend:within_budget->overrun",
        "expected_recipient": "finance-oncall@local",
        "alert": {
            "alert_id": "ALRT-SPEND-301", "dedupe_key": f"spending_overrun:{fn['record_id']}",
            "scenario": "spending_overrun", "originating_transition": "spend:within_budget->overrun",
            "recipient": "finance-oncall@local", "subject_ref": fn["record_id"],
            "budget_usd": fn["budget_usd"], "action": "halt_spend_and_review",
            "amounts": {"amount_basis": "fixture_separated", "fixture_amount_usd": fn["fixture_amount_usd"],
                        "unknown_exposure_usd": None, "unknown_exposure_status": "none",
                        "actual_spend_usd": fn["actual_spend_usd"]},
        },
    })
    ex = conn.execute("SELECT exporter_id, last_heartbeat_age_sec, threshold_sec FROM telemetry_exporters WHERE state='heartbeat_lost' AND last_heartbeat_age_sec > threshold_sec").fetchone()
    scenarios.append({
        "scenario": "missing_exporter", "originating_transition": "telemetry:reporting->heartbeat_lost",
        "expected_recipient": "sre-telemetry@local",
        "alert": {
            "alert_id": "ALRT-TELEM-401", "dedupe_key": f"missing_exporter:{ex['exporter_id']}",
            "scenario": "missing_exporter", "originating_transition": "telemetry:reporting->heartbeat_lost",
            "recipient": "sre-telemetry@local", "subject_ref": ex["exporter_id"],
            "heartbeat_age_sec": ex["last_heartbeat_age_sec"], "threshold_sec": ex["threshold_sec"],
            "action": "restore_telemetry_exporter",
            "amounts": {"amount_basis": "fixture_separated", "fixture_amount_usd": 0.0,
                        "unknown_exposure_usd": None, "unknown_exposure_status": "telemetry_blind_spot",
                        "actual_spend_usd": None},
        },
    })
    return scenarios


def check_hygiene(alert: dict) -> bool:
    def walk_keys(obj) -> bool:
        if isinstance(obj, dict):
            return all(k.lower() not in FORBIDDEN_KEYS and walk_keys(v) for k, v in obj.items())
        if isinstance(obj, list):
            return all(walk_keys(i) for i in obj)
        return True
    raw = json.dumps(alert, separators=(",", ":"))
    amt = alert.get("amounts", {})
    req_amt = {"amount_basis", "fixture_amount_usd", "unknown_exposure_usd", "actual_spend_usd"}
    return walk_keys(alert) and not any(s in raw for s in SENTINELS) and req_amt.issubset(amt)


def run_qualification() -> int:
    with tempfile.TemporaryDirectory(prefix="qual623_") as tmp:
        db_path = os.path.join(tmp, "synthetic.db")
        setup_synthetic_db(db_path)
        before = snapshot_db(db_path)
        tx, rx = socket.socketpair(socket.AF_UNIX, socket.SOCK_STREAM)
        proc = multiprocessing.Process(target=receiver_worker, args=(rx,))
        proc.start()
        rx.close()
        tx.settimeout(5.0)
        rfile = tx.makefile("r", encoding="utf-8")
        ro_conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
        try:
            ro_ok = verify_readonly(ro_conn)
            results, first_alert = [], None
            for sc in evaluate_scenarios(ro_conn):
                if sc["alert"] is None:
                    results.append({
                        "scenario": sc["scenario"], "originating_transition": sc["originating_transition"],
                        "elapsed_ms": 0.0, "expected_recipient": None, "received_alert": None,
                        "recipient_match": True, "hygiene_ok": True,
                    })
                    continue
                if first_alert is None:
                    first_alert = sc["alert"]
                t0 = time.perf_counter_ns()
                if not check_hygiene(sc["alert"]):
                    raise ValueError("alert contains restricted fields")
                rep = send_rpc(tx, rfile, {"op": "alert", "payload": sc["alert"]})
                dt_ms = round((time.perf_counter_ns() - t0) / 1e6, 3)
                rec = rep.get("received_alert")
                results.append({
                    "scenario": sc["scenario"], "originating_transition": sc["originating_transition"],
                    "elapsed_ms": dt_ms, "expected_recipient": sc["expected_recipient"],
                    "received_alert": rec, "recipient_match": rep.get("recipient") == sc["expected_recipient"],
                    "hygiene_ok": bool(rec == sc["alert"] and check_hygiene(rec)),
                })
            dup = send_rpc(tx, rfile, {"op": "alert", "payload": first_alert})
            ack = send_rpc(tx, rfile, {"op": "ack", "alert_id": "ALRT-LEASE-101", "operator": "ops-primary@local"})
            hof = send_rpc(tx, rfile, {
                "op": "handoff", "alert_id": "ALRT-HOLD-201",
                "from_operator": "risk-oncall@local", "to_operator": "ops-escalation@local",
                "reason": "manual_provider_reconciliation",
            })
            summary = send_rpc(tx, rfile, {"op": "summary"})
            send_rpc(tx, rfile, {"op": "shutdown"})
        finally:
            ro_conn.close()
            rfile.close()
            tx.close()
            proc.join(5.0)
        for key in FORBIDDEN_KEYS:
            if check_hygiene(dict(first_alert, extra=[{key: "redacted"}])):
                raise AssertionError("forbidden field escaped")
        for secret in SENTINELS:
            if check_hygiene(dict(first_alert, extra=[secret])):
                raise AssertionError("private data escaped")
        after = snapshot_db(db_path)
    unchanged = before == after
    passed = all([
        ro_ok, unchanged, proc.exitcode == 0,
        len(results) == 5,
        all(r["recipient_match"] and r["hygiene_ok"] and r["elapsed_ms"] >= 0 for r in results),
        results[0]["received_alert"] is None,
        all(r["received_alert"] is not None for r in results[1:]),
        dup.get("status") == "duplicate_suppressed",
        ack.get("status") == "acked",
        hof.get("status") == "handed_off",
        summary.get("unique_alerts") == 4,
        summary.get("suppressed_duplicates") == 1,
        summary.get("assignees", {}).get("ALRT-HOLD-201") == "ops-escalation@local",
    ])
    evidence = {
        "issue": 623, "passed": passed, "readonly_enforced": ro_ok,
        "snapshot_unchanged": unchanged, "before_snapshot": before, "after_snapshot": after,
        "scenarios": results,
        "controls": {"duplicate_suppression": dup, "acknowledgement": ack, "manual_handoff": hof},
        "receiver_summary": summary,
    }
    print(json.dumps(evidence, separators=(",", ":"), sort_keys=True))
    return 0 if passed else 1


if __name__ == "__main__":
    sys.exit(run_qualification())
