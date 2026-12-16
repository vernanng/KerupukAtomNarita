"""Offline #584 pilot. Run sh ops/test-autonomy-intake for an executable example.

The controller authenticates the owner, approves the exact structured request
and supplies a separate file allowlist. No parsing of issue text or dispatch.
Packet inputs stop before revision, checks and budget binding (#582).
"""

from __future__ import annotations

from copy import deepcopy
from dataclasses import dataclass
from graphlib import TopologicalSorter, CycleError
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]


@dataclass(frozen=True)
class Task:
    name: str
    objective: str
    acceptance: tuple[str, ...]
    paths: tuple[str, ...]
    depends: tuple[str, ...] = ()
    provides: tuple[str, ...] = ()
    consumes: tuple[str, ...] = ()


@dataclass(frozen=True)
class Request:
    key: str
    objective: str
    tasks: tuple[Task, ...]
    discounts: bool
    stacking: str | None = None


class Blocked(ValueError):
    """A decision needed before any issues can be created."""


def line(value):
    if not isinstance(value, str) or not value or value.strip() != value or not value.isprintable():
        raise Blocked("Supply a nonempty single line without surrounding whitespace.")
    return value


def path(value, *, claim=False):
    raw = line(value)
    item = Path(raw)
    if (not re.fullmatch(r"[a-zA-Z0-9_.+/-]+", raw) or item.is_absolute()
            or not item.parts or ".." in item.parts or ".git" in raw.lower().split("/")):
        raise Blocked(f"Specify an exact repository path for {raw}.")
    target = ROOT
    for part in item.parts:
        target /= part
        if target.is_symlink() or (target != ROOT / item and target.is_file()):
            raise Blocked(f"Use a direct repository path for {raw}.")
    if not claim:
        if str(item).lower() == "readme.md" and str(item) != "README.md":
            raise Blocked("Use README.md for root documentation.")
        if item.parts[0].lower() in {"ios", "android"}:
            raise Blocked(f"Exclude native scope {raw}.")
        if raw.endswith(("/", "/.")) or target.is_dir():
            raise Blocked(f"List individual files under {raw}.")
    return str(item)


def reserve(files, owner, held):
    for file in files:
        key = Path(file.lower())
        for other, source in held.items():
            if key == other or key in other.parents or other in key.parents:
                raise Blocked(f"Resolve ownership of {file} between {owner} and {source}.")
        held[key] = owner


def plan(request, allowed, open_work):
    line(request.objective)
    if request.discounts is True:
        if request.stacking not in ("allow", "forbid"):
            raise Blocked("May the voucher stack with other discounts?")
    elif request.discounts is not False or request.stacking is not None:
        raise Blocked("Clarify whether this request changes discounts.")
    if not isinstance(request.tasks, tuple) or not request.tasks:
        raise Blocked("Supply at least one task.")
    held = {Path(path(f, claim=True).lower()): "open work" for f in open_work}
    tasks, providers, docs = {}, {}, []
    for task in request.tasks:
        if not isinstance(task, Task) or not re.fullmatch("[a-z][a-z0-9-]*", line(task.name)):
            raise Blocked("Use a lowercase task slug.")
        name = task.name
        if name in tasks or name == "integration":
            raise Blocked(f"Choose a unique task name for {name}.")
        line(task.objective)
        for values in (task.paths, task.acceptance, task.depends, task.provides, task.consumes):
            if not isinstance(values, tuple):
                raise Blocked(f"Supply tuple fields for {name}.")
            for value in values:
                line(value)
        files = sorted(set(map(path, task.paths)))
        if not set(files) <= allowed:
            raise Blocked(f"Approve the exact files for {name}.")
        if "README.md" in files:
            docs.append(name)
            files.remove("README.md")
        if not files or not task.acceptance:
            raise Blocked(f"Specify owned files and acceptance cases for {name}.")
        reserve(files, name, held)
        for contract in task.provides:
            if contract in providers:
                raise Blocked(f"Choose one owner for {contract}.")
            providers[contract] = name
        tasks[name] = dict(objective=task.objective, acceptance=task.acceptance,
                           allowed_paths=files, stacking=request.stacking,
                           provides=task.provides, consumes=task.consumes)
    edges = {}
    for task in request.tasks:
        deps = set(task.depends)
        for contract in task.consumes:
            if contract not in providers:
                raise Blocked(f"Who provides {contract}?")
            deps.add(providers[contract])
        if not deps <= tasks.keys():
            raise Blocked(f"Resolve missing dependencies for {task.name}.")
        edges[task.name] = sorted(deps)
    if docs:
        reserve(["README.md"], "integration", held)
        tasks["integration"] = dict(objective="Integrate README changes for " + request.objective,
                                    acceptance=("README covers " + ", ".join(docs),),
                                    allowed_paths=["README.md"], stacking=request.stacking,
                                    provides=(), consumes=())
        edges["integration"] = docs
    try:
        order = list(TopologicalSorter(edges).static_order())
    except CycleError as error:
        raise Blocked("Break dependency cycle: " + " -> ".join(error.args[1])) from error
    return tasks, edges, order


class FakeGitHub:
    """Single-process fixture. One parent and one issue per task per delivery key."""

    def __init__(self, open_work=()):
        self.open_work = list(open_work)
        self.graphs = {}
        self.next_number = 1

    def intake(self, request, *, owner_approved, allowed_paths):
        if owner_approved is not True or not isinstance(request, Request):
            raise Blocked("Obtain approval from the authenticated owner.")
        allowed = set(map(path, allowed_paths))
        line(request.key)
        if request.key in self.graphs:
            original, graph = self.graphs[request.key]
            if original != request or not set(graph["files"]) <= allowed:
                raise Blocked("Reconcile changed request or approval before replay.")
            return deepcopy(graph)

        packets, edges, order = plan(request, allowed, self.open_work)
        parent = self.next_number
        numbers = {name: parent + i for i, name in enumerate(order, 1)}
        issues, files = [], []
        for name in order:
            packet = packets[name]
            deps = [numbers[d] for d in edges[name]]
            packet["dependencies"] = deps
            refs = ", ".join(f"#{n}" for n in deps) or "none"
            paths = packet["allowed_paths"]
            files.extend(paths)
            cases = "".join(f"- [ ] {case}\n" for case in packet["acceptance"])
            body = (
                "## Live State\n- **Status:** Backlog\n- **Ready:** yes\n"
                f"- **Claimed files / areas:** {', '.join(paths)}\n"
                f"- **Next step / Blockers:** {'Wait for ' + refs if deps else 'Claim'}\n\n"
                f"## Scope\nParent #{parent} · Stacking {request.stacking or 'unrelated'}\n"
                f"Depends on: {refs}\n\n## Acceptance Criteria\n{cases}"
                "\n— Codex / GPT-6"
            )
            issues.append(dict(number=numbers[name], state="OPEN", title=packet["objective"],
                               body=body, name=name, packet=packet))
        graph = dict(parent=parent, title=request.objective, issues=issues, files=files)
        self.graphs[request.key] = (request, graph)
        self.open_work.extend(files)
        self.next_number += len(issues) + 1
        return deepcopy(graph)
