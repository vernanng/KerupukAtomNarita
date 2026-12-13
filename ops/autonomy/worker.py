"""Disposable #588 fixtures only. No remote, shell executor or model client."""

import hashlib
import json
import os
import re
import sqlite3
import subprocess
from contextlib import closing, contextmanager
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Result:
    status: str  # passed, failed or cancelled
    edits: dict  # exact path -> bytes, or None to delete
    failure: str = ""


def git(root, *args):
    env = dict(PATH=os.environ["PATH"], GIT_CONFIG_NOSYSTEM="1",
               GIT_CONFIG_GLOBAL=os.devnull, GIT_TERMINAL_PROMPT="0")
    return subprocess.check_output(
        ["git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
         "-c", "core.hooksPath=/dev/null", "--literal-pathspecs", *args],
        cwd=root, env=env, stderr=subprocess.PIPE)


def head(root):
    return git(root, "rev-parse", "HEAD").decode().strip()


def safe(path):
    return (isinstance(path, str) and re.fullmatch(r"[a-zA-Z0-9_.+/-]+", path)
            and not set(path.lower().split("/")) & {"", ".", "..", ".git"}
            and path.split("/")[0].lower() not in {"ios", "android"})


def overlaps(paths, reserved):
    return any((p.lower() + "/").startswith(q.lower().rstrip("/") + "/")
               or (q.lower().rstrip("/") + "/").startswith(p.lower() + "/")
               for p in paths for q in reserved)


def validate(task, snapshot, packet, route, now):
    lease = snapshot["outstanding"].get(task)
    data = json.loads(packet.text)
    paths = data["allowed_paths"]
    if (type(task) is not int or task <= 0 or type(now) is not int or now < 0
            or snapshot["paused"] is not False or not lease or lease.get("external")
            or lease.get("active") or lease["uncertain"] is not False or now >= lease["expires"]
            or not re.fullmatch(rf"[1-9][0-9]*:{task}", lease["id"])
            or snapshot["blocked"].get(task) not in (None, "already proposed", "duplicate or stale delivery")
            or type(data["version"]) is not int or data["version"] != 1
            or data["role"] != "worker" or packet.action != "within target"
            or not re.fullmatch("[0-9a-f]{40}", data["head"]) or lease["revision"] != data["head"]
            or not isinstance(paths, list) or not paths or not all(map(safe, paths))
            or lease.get("reserved") != lease["paths"] or len(set(p.lower() for p in paths)) != len(paths)
            or sorted(paths) != lease["paths"] or route["next"] != "check"
            or route.get("candidate") not in ("Luna", "Terra")):
        raise ValueError("inspect assignment")
    for other in snapshot["outstanding"].values():
        if other["id"] != lease["id"] and overlaps(lease["paths"], other["reserved"]):
            raise ValueError("conflicting reservation")
    return lease


def check_names(tree, paths):
    # On case-insensitive volumes resolving the path alone can expose another file.
    names = {}
    for name in paths:
        parent = tree
        for part in name.split("/"):
            if parent not in names:
                names[parent] = {p.name.casefold(): p.name for p in parent.iterdir()} if parent.is_dir() else {}
            if names[parent].setdefault(part.casefold(), part) != part:
                raise ValueError("case alias")
            parent /= part
            if parent.is_symlink():
                raise ValueError("indirect path")


def checkout_files(tree, paths):
    check_names(tree, paths)
    files = {}
    for name in paths:
        path = tree / name
        if path.resolve() != path:
            raise ValueError("indirect path")
        if path.exists() and (not path.is_file() or path.stat().st_nlink != 1):
            raise ValueError("not a private regular file")
        files[name] = path.read_bytes() if path.exists() else None
    return files


def apply(tree, paths, result):
    if not isinstance(result.edits, dict) or not result.edits.keys() <= set(paths):
        return "ownership"
    if any(value is not None and not isinstance(value, bytes) for value in result.edits.values()):
        return "unknown"
    before = checkout_files(tree, paths)
    for name, content in result.edits.items():
        path = tree / name
        if content is None:
            path.unlink(missing_ok=True)
        else:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(content)
    edits = [name for name, data in result.edits.items() if before[name] != data]
    if edits:
        git(tree, "add", "-f", "-A", "--", *edits)
    # Disabling rename detection exposes both endpoints, including case-only changes.
    changed = git(tree, "diff", "--cached", "--no-renames", "--name-only", "-z", "HEAD")
    if not set(changed.split(b"\0")[:-1]) <= {p.encode() for p in paths}:
        return "ownership"
    if changed:
        git(tree, "commit", "-qm", "Offline worker checkpoint")
    return result.status


class Fixtures:
    """Local stand-ins for claim, live-state, budget, and read-only review."""

    @classmethod
    def create(cls, directory, files):
        root = Path(directory).resolve()
        root.mkdir()
        repo = root / "repo"
        repo.mkdir()
        git(repo, "init", "-q", "-b", "main", "--template=")
        if not all(map(safe, files)):
            raise ValueError("invalid fixture paths")
        check_names(repo, files)
        for name, data in files.items():
            (repo / name).parent.mkdir(parents=True, exist_ok=True)
            (repo / name).write_bytes(data)
        git(repo, "add", "-f", ".")
        git(repo, "commit", "-qm", "Fixture base")
        with closing(sqlite3.connect(root / "worker.sqlite3")) as db:
            db.execute("CREATE TABLE tasks (task INTEGER PRIMARY KEY, state TEXT NOT NULL)")
        return cls(root)

    def __init__(self, directory):
        self.root = Path(directory).resolve(strict=True)
        self.repo = self.root / "repo"
        self.db = (self.root / "worker.sqlite3").as_uri() + "?mode=rw"

    @contextmanager
    def transaction(self, task):
        with closing(sqlite3.connect(self.db, uri=True)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            row = db.execute("SELECT state FROM tasks WHERE task=?", (task,)).fetchone()
            state = json.loads(row[0]) if row else {}
            yield db, state
            if state:
                db.execute("INSERT OR REPLACE INTO tasks VALUES (?,?)", (task, json.dumps(state)))

    def claim(self, task, snapshot, packet, route, *, now, budget, cost):
        lease = validate(task, snapshot, packet, route, now)
        if (type(budget) is not int or budget < 0 or type(cost) is not int or cost <= 0
                or cost > budget or head(self.repo) != lease["revision"] or git(self.repo, "remote")):
            raise ValueError("invalid budget or fixture")
        with self.transaction(task) as (db, state):
            identity = dict(lease=lease["id"], paths=lease["paths"],
                            packet=hashlib.sha256(packet.text.encode()).hexdigest(),
                            model=route["candidate"], budget=budget, cost=cost)
            if state:
                if state["identity"] != identity:
                    raise ValueError("conflicting claim")
                return state
            if task not in snapshot["proposed"] or task in snapshot["blocked"]:
                raise ValueError("new proposal required")
            for row, in db.execute("SELECT state FROM tasks"):
                reserved = json.loads(row)["identity"]["paths"]
                if overlaps(lease["paths"], reserved):
                    raise ValueError("path already claimed")
            tree = self.root / str(task)
            if tree.exists() or tree.is_symlink():
                raise ValueError("unrecorded worktree")
            check_names(self.repo, lease["paths"])
            git(self.repo, "worktree", "add", "--detach", "-q", str(tree), lease["revision"])
            state.update(identity=identity, draft=task, head=head(tree), heartbeat=now,
                         checkpoint="claimed", next="execute", attempts=[])
            return state

    def live_state(self, task):
        with self.transaction(task) as (_, state):
            return state

    def cancel(self, task):
        with self.transaction(task) as (_, state):
            if state.get("next") in ("execute", "repair") or state.get("checkpoint") == "pending":
                state.update(checkpoint="cancelled", next="stop")
            return state

    def step(self, task, snapshot, packet, route, execute, *, clock, attempt):
        """One numbered delivery. Unknown in-flight results require inspection."""
        now = clock()
        lease = validate(task, snapshot, packet, route, now)
        tree = self.root / str(task)
        with self.transaction(task) as (_, state):
            identity = state["identity"]
            if (identity["lease"] != lease["id"] or identity["model"] != route["candidate"]
                    or identity["packet"] != hashlib.sha256(packet.text.encode()).hexdigest()
                    or now < state["heartbeat"] or type(attempt) is not int):
                raise ValueError("stale delivery")
            history = state["attempts"]
            if state["next"] not in ("execute", "repair") or attempt <= len(history):
                return state
            if snapshot["blocked"].get(task) == "duplicate or stale delivery":
                raise ValueError("refresh snapshot before executing")
            if attempt != len(history) + 1 or attempt > 3:
                raise ValueError("unexpected attempt")
            if attempt * identity["cost"] > identity["budget"]:
                state.update(checkpoint="budget", next="stop")
                return state
            if not self.clean(tree, state["head"]):
                state.update(checkpoint="unknown", next="inspect")
                return state
            files = checkout_files(tree, identity["paths"])
            previous = history[-1]["failure"] if history else None
            history.append(dict(attempt=attempt, charge=identity["cost"], status="pending"))
            state.update(heartbeat=now, checkpoint="pending", next="inspect")
        # A crash after reservation must never trigger a second execution or charge.
        result = execute(packet, files, previous)
        with self.transaction(task) as (_, state):
            if state["checkpoint"] != "pending":
                return state
            history = state["attempts"]
            row = history[-1]
            status = "unknown"
            finished = clock()
            if type(finished) is int and finished >= now:
                state["heartbeat"] = finished
            if (type(finished) is int and now <= finished < lease["expires"]
                    and isinstance(result, Result) and self.clean(tree, state["head"])):
                if result.status == "cancelled":
                    status = "cancelled"
                elif ((result.status == "passed" and result.failure == "")
                      or (result.status == "failed" and isinstance(result.failure, str) and result.failure.strip())):
                    status = apply(tree, identity["paths"], result)
                    if status in ("passed", "failed") and not self.clean(tree, head(tree)):
                        status = "unknown"
            action = "stop"
            if status == "failed":
                row["failure"] = hashlib.sha256(result.failure.strip().encode()).hexdigest()
                if any(r.get("failure") == row["failure"] for r in history[:-1]):
                    status = "repeated"
                elif attempt < 3:
                    action = "repair"
            elif status == "passed":
                state["review"] = self.review(tree, lease["revision"])
                action = "review"
            elif status == "unknown":
                action = "inspect"
            updated = status in ("passed", "failed", "repeated")
            row.update(status=status, head=head(tree) if updated else state["head"])
            state.update(head=row["head"], checkpoint=status, next=action)
            return state

    def review(self, tree, base):
        revision = head(tree)
        diff = git(tree, "diff", "--binary", "--no-ext-diff", "--no-textconv", base, revision, "--")
        return dict(mode="read-only", base=base, head=revision, digest=hashlib.sha256(diff).hexdigest())

    def clean(self, tree, revision):
        if not tree.is_dir() or tree.resolve() != tree or not (tree / ".git").is_file():
            return False
        try:
            return (not (tree / ".git").is_symlink()
                    and git(tree, "rev-parse", "--show-toplevel").rstrip() == os.fsencode(tree)
                    and git(tree, "rev-parse", "--git-common-dir").rstrip() == os.fsencode(self.repo / ".git")
                    and head(tree) == revision
                    and git(tree, "rev-parse", "--abbrev-ref", "HEAD") == b"HEAD\n"
                    and not git(tree, "status", "--porcelain", "--ignored", "-uall")
                    and not git(self.repo, "remote"))
        except (OSError, subprocess.CalledProcessError):
            return False
