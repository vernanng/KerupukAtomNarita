"""One offline shadow scheduling decision per ordered snapshot. See dispatch.md."""

import json
import re
import sqlite3
from contextlib import closing
from dataclasses import dataclass
from pathlib import Path

DAY = 86400
REQUIRED = {"issue list --json", "issue view --json", "pr list --json",
            "pr view --json", "api --paginate", "api --slurp"}


@dataclass(frozen=True)
class Observation:
    """Normalized complete GitHub fixture. Held includes open PRs."""
    status: str  # ready, blocked, held, done
    revision: str
    heartbeat: int | None = None


def paths(items):
    if not isinstance(items, (list, tuple)) or not items:
        raise ValueError("missing ownership paths")
    for item in items:
        if (not isinstance(item, str) or not re.fullmatch(r"[A-Za-z0-9_.+/-]+", item)
                or {"", ".", "..", ".git"} & set(item.lower().removesuffix("/").split("/"))):
            raise ValueError("invalid ownership path")
    return sorted(set(items))


def overlap(a, b):
    a, b = a.lower().rstrip("/") + "/", b.lower().rstrip("/") + "/"
    return a.startswith(b) or b.startswith(a)


def queue(issues):
    tasks = {}
    for issue in issues:
        n, packet = issue["number"], issue["packet"]
        deps = packet["dependencies"]
        if (type(n) is not int or n <= 0 or n in tasks or not isinstance(deps, list)
                or any(type(d) is not int or d <= 0 for d in deps)):
            raise ValueError("invalid intake identifiers")
        tasks[n] = (paths(packet["allowed_paths"]), deps)
    return tasks


def reconcile(state, tasks, github, held, events, now, serial, release, blockers):
    """Keep observed claims and proposals reserved until completion or handoff."""
    leases, resolved = state["leases"], state["resolved"]
    completed = set()
    for n in held.keys() - tasks.keys():
        leases.setdefault(str(n), dict(id=f"{serial}:{n}", external=True,
                                      reserved=[], uncertain=False))
    for key, lease in list(leases.items()):
        if not lease.get("external"):
            continue
        n = int(key)
        if n in held:
            lease["reserved"] = sorted(set(lease["reserved"] + held[n]))
        elif release and release.get(n) == (lease["id"], 0):
            del leases[key]
        else:
            lease["uncertain"] = True
            blockers[n] = "resolve vanished external owner"
    for n, (files, _) in tasks.items():
        obs = github[n]
        event = events[n]
        key = str(n)
        lease = leases.get(key)
        seq = event.sequence if event else 0
        regressed = seq < state["seen"].get(key, 0)
        if not regressed:
            state["seen"][key] = seq
        matched = event and event.task_id == n and event.revision == obs.revision
        verified = not regressed and obs.status == "done" and matched and event.stage == "verify_passed"
        claimed = obs.status == "held" or n in held
        if lease:
            lease["reserved"] = sorted(set(lease["reserved"] + files + held.get(n, [])))
            if (lease.get("active") or now >= lease["expires"] or lease["paths"] != files
                    or lease["revision"] != obs.revision or obs.status != "ready"
                    or claimed or (event and not matched) or seq < lease["sequence"]):
                lease["uncertain"] = True

        # Only explicit handoff can retire an uncertain, unverified owner.
        if (lease and lease["uncertain"] and not claimed and not regressed and release
                and release.get(n) == (lease["id"], seq)
                and (obs.status in ("ready", "blocked") or verified)):
            del leases[key]
            resolved[key] = [obs.revision, seq]
            lease = None
        if (verified and not claimed and
                (not lease or (lease["revision"] == obs.revision and lease["paths"] == files
                               and seq > lease["sequence"]))):
            leases.pop(key, None)
            resolved.pop(key, None)
            completed.add(n)
            continue

        beat = obs.heartbeat
        fresh = (not regressed and obs.status == "held" and type(beat) is int
                 and 0 <= beat <= now < beat + DAY and (not event or matched)
                 and (not lease or (lease.get("active") and lease["revision"] == obs.revision)))
        if regressed:
            blockers[n] = "restore journal checkpoint"
            if lease:
                lease["uncertain"] = True
        elif claimed:
            if lease:
                lease["uncertain"] = not fresh
                if fresh:
                    lease["expires"] = beat + DAY
            blockers[n] = "active owner" if fresh else "resolve stale or unknown owner"
        elif lease and not lease["uncertain"]:
            blockers[n] = "already proposed"
            continue
        elif lease or obs.status == "done" or (event and resolved.get(key) != [obs.revision, seq]):
            blockers[n] = "reconcile ownership or checkpoint"
        elif obs.status == "blocked":
            blockers[n] = "not ready"
            continue
        else:
            continue

        if lease and lease.get("active") and not fresh:
            lease["active"] = False
        if not lease:
            leases[key] = dict(id=f"{serial}:{n}", paths=files, revision=obs.revision,
                               reserved=files + held.get(n, []), expires=beat + DAY if fresh else now,
                               sequence=0, active=fresh, uncertain=not fresh)

    return completed


def wake(directory, issues, github, ledger, *, serial, now, capabilities, external,
         slots=1, control=None, release=None):
    """Process a complete fixture snapshot under a single SQLite writer lock."""
    if (type(slots) is not int or not 1 <= slots <= 3 or type(serial) is not int
            or serial <= 0 or type(now) is not int or now < 0
            or control not in (None, "pause", "resume")):
        raise ValueError("invalid wake parameters")
    tasks = queue(issues)
    with closing(sqlite3.connect(Path(directory) / "dispatch.sqlite3")) as db, db:
        db.execute("BEGIN IMMEDIATE")
        db.execute("CREATE TABLE IF NOT EXISTS controller (id INTEGER PRIMARY KEY, data TEXT)")
        row = db.execute("SELECT data FROM controller WHERE id=1").fetchone()
        state = json.loads(row[0]) if row else dict(serial=0, now=0, paused=False, leases={}, resolved={}, seen={})
        leases = state["leases"]
        resolved = state["resolved"]
        blockers, proposed = {}, []

        def result():
            return dict(proposed=proposed, blocked=blockers, paused=state["paused"],
                        outstanding={int(k): v for k, v in leases.items()})

        if serial <= state["serial"]:
            blockers.update(dict.fromkeys(tasks, "duplicate or stale delivery"))
            return result()
        if now < state["now"]:
            raise ValueError("clock moved backwards")
        state.update(serial=serial, now=now)
        if control == "pause":
            state["paused"] = True

        missing = REQUIRED.difference(capabilities or ())
        problem = ""
        if missing:
            problem = "unsupported gh: " + ", ".join(sorted(missing))
        elif external is None or any(type(n) is not int or n <= 0 for n in external):
            problem = "incomplete ownership snapshot"
        elif set(github) != tasks.keys() or any(
                not isinstance(obs, Observation) or obs.status not in ("ready", "blocked", "held", "done")
                or not isinstance(obs.revision, str)
                or not re.fullmatch("[0-9a-f]{40}", obs.revision) for obs in github.values()):
            problem = "incomplete GitHub snapshot"
        elif any(int(k) not in tasks and not v.get("external") for k, v in leases.items()):
            problem = "restore missing leased task"
        elif any(int(k) in tasks and v.get("external") for k, v in leases.items()):
            problem = "resolve external owner before adding to intake"
        if problem:
            blockers.update(dict.fromkeys(tasks, problem))
            blockers.update(dict.fromkeys(map(int, leases), problem))
        else:
            held = {n: paths(items) for n, items in external.items()}
            events = {n: ledger.checkpoint(n) for n in tasks}
            completed = reconcile(state, tasks, github, held, events, now, serial, release, blockers)
            if control == "resume" and not any(v["uncertain"] for v in leases.values()):
                state["paused"] = False
            locked = [p for lease in leases.values() for p in lease["reserved"]]
            for n in sorted(tasks.keys() - completed - blockers.keys()):
                files, deps = tasks[n]
                waiting = sorted(set(deps) - completed)
                if state["paused"]:
                    blockers[n] = "paused"
                elif waiting:
                    blockers[n] = f"unresolved dependencies: {waiting}"
                elif any(p.split("/")[0].lower() in ("ios", "android") for p in files):
                    blockers[n] = "native task excluded"
                elif any(overlap(p, q) for p in files for q in locked):
                    blockers[n] = "path collision"
                elif len(leases) >= slots:
                    blockers[n] = "no free slot"
                else:
                    event = events[n]
                    resolved.pop(str(n), None)
                    lease = dict(id=f"{serial}:{n}", paths=files, reserved=files, revision=github[n].revision,
                                 sequence=event.sequence if event else 0, expires=now + DAY,
                                 uncertain=False)
                    leases[str(n)] = lease
                    proposed.append(n)
                    locked.extend(files)
        db.execute("INSERT OR REPLACE INTO controller VALUES (1, ?)", (json.dumps(state),))
        return result()
