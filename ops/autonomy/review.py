"""One offline rehearsal per private fixture. All adapters are trusted test doubles."""

import hashlib
import json
from dataclasses import dataclass
from threading import Lock


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


@dataclass(frozen=True)
class Report:
    reviewer: str
    model: str
    head: str
    approved: bool
    severity: str = ""
    finding: str = ""
    resolution: str = ""


def verdict(report, author, reviewer, model, head, rejected):
    require(isinstance(report, Report) and report.head == head, "stale review")
    require(all(isinstance(s, str) and s.strip() for s in (author, reviewer))
            and author.strip().casefold() != reviewer.strip().casefold()
            and report.reviewer == reviewer and model in ("Sol", "Astra")
            and report.model == model, "independent reviewer required")
    if report.approved is False:
        require(report.severity in ("blocker", "major", "minor")
                and report.finding.strip() and not report.resolution, "invalid finding")
        return False
    require(report.approved is True and not report.severity and not report.finding,
            "unresolved review")
    if rejected:
        require(rejected.head != head and report.resolution.strip(), "edit and recheck")
    return True


def green(receipt, event, revision):
    require(receipt == (event, revision, "success"), "missing, stale or failed CI")


class Rehearsal:
    def __init__(self, directory, files, *, author, reviewer, model, retry=None):
        from .worker import Fixtures, git, head

        require(model in ("Astra", "Sol"), "unauthorized reviewer")
        require(author.strip() and reviewer.strip()
                and author.strip().casefold() != reviewer.strip().casefold(), "self review")
        self.author, self.reviewer, self.model = author, reviewer, model
        if retry:
            require((author, reviewer, model) == (retry.author, retry.reviewer, retry.model),
                    "retry cannot change identities")
            with retry.lock:
                require(retry.pending is None, "inspect incomplete integration")
                source = retry.workers.repo
                base = head(source)
                require(git(source, "rev-parse", "origin/main") == (base + "\n").encode()
                        and not git(source, "remote"), "main drift")
                self.workers = Fixtures.create(directory, files)
                repo = self.workers.repo
                # Transfer the exact accepted base between private fixtures, without a remote.
                git(repo, "-c", "protocol.allow=never", "-c", "protocol.file.allow=always",
                    "fetch", "-q", "--no-tags", str(source), base)
                git(repo, "switch", "--detach", "-q", base)
                retry.pending = ("superseded",)
        else:
            self.workers = Fixtures.create(directory, files)
        self.lock = Lock()
        self.history = list(retry.history) if retry else []
        self.assignments = dict(retry.assignments) if retry else {}
        self.retry = retry is not None
        self.rejected = dict(retry.rejected) if retry else {}
        self.ready = {}
        self.pending = None
        repo = self.workers.repo
        git(repo, "update-ref", "refs/remotes/origin/main", head(repo))

    def current(self, task, base, revision):
        from .worker import git, head, overlaps

        f = self.workers
        tree = f.root / str(task)
        state = f.live_state(task)
        require(state.get("next") == "review" and state.get("checkpoint") == "passed"
                and state["draft"] == task and state["head"] == revision
                and f.clean(tree, revision) and state["review"] == f.review(tree, base),
                "moved or unreviewable worker")
        require(not git(f.repo, "status", "--porcelain", "--ignored", "-uall")
                and git(f.repo, "rev-parse", "origin/main") == git(f.repo, "rev-parse", "HEAD"),
                "main drift")
        if head(f.repo) != base:
            paths = git(f.repo, "diff", "--no-renames", "--name-only", "-z", base, "HEAD")
            require(not overlaps(paths.decode().split("\0")[:-1], state["identity"]["paths"]),
                    "overlapping main edits")
            raise ValueError("rebuild and reverify on new main")
        return tree, state

    def review(self, task, assignment, inspect, proofs, steps, *, scopes=("feature",),
               inputs=()):
        """Consume a #588 checkpoint and return the #589 plan to collect externally."""
        from .worker import git
        from .packet import build, FIELDS
        from .evidence import Evidence

        with self.lock:
            require(self.pending is None, "inspect incomplete integration")
            self.ready.pop(task, None)
            data = json.loads(assignment.text)
            base = data["head"]
            revision = self.workers.live_state(task)["head"]
            tree, state = self.current(task, base, revision)
            require(state["identity"]["packet"] == hashlib.sha256(assignment.text.encode()).hexdigest()
                    and state["identity"]["model"] in ("Luna", "Terra"), "wrong assignment")
            patch = git(tree, "diff", "--binary", "--no-ext-diff", "--no-textconv", base, revision, "--")
            fields = dict(task={k: data[k] for k in FIELDS}, instructions=data["instructions"],
                          checks=data["checks"], base=base, head=revision, sanitized=True, count=len)
            packet = build(**fields, role="reviewer", diff=patch.decode())
            worker = build(**fields, role="worker")
            require(packet.action == worker.action == "within target", "split oversized packet")
            gate = Evidence(worker, scopes, proofs, steps, inputs=inputs)
            policy = {k: v for k, v in gate.plan.items() if k not in ("head", "base", "packet")}
            identity = json.dumps([fields["task"], fields["instructions"], state["identity"]["model"],
                                   policy], sort_keys=True)
            if self.retry or task in self.assignments:
                require(self.assignments.get(task) == identity, "retry changed assignment")
            old_diffs, prior = set(), None
            digest = state["review"]["digest"]
            if task in self.rejected:
                old_diffs, prior = self.rejected[task]
                require(digest not in old_diffs, "edit and recheck")
            report = inspect(packet.text)
            self.current(task, base, revision)
            approved = verdict(report, self.author, self.reviewer, self.model, revision, prior)
            self.assignments[task] = identity
            self.history.append((task, base, digest, self.author, report))
            if not approved:
                self.rejected[task] = (old_diffs | {digest}, report)
                return None
            verification = self.workers.root / f"verify-{task}"
            if not verification.exists():
                git(tree, "worktree", "add", "--detach", "-q", str(verification), revision)
            self.ready[task] = (base, revision, gate, json.dumps(gate.plan, sort_keys=True))
            return gate, verification

    def integrate(self, task, ledger, directory, checks, push_ci):
        """Serialize through synthetic push CI. Any error after admission stops the lane."""
        from .worker import git, head

        with self.lock:
            require(self.pending is None, "inspect incomplete integration")
            require(task in self.ready, "fresh approval required")
            base, revision, gate, plan = self.ready.pop(task)
            tree, _ = self.current(task, base, revision)
            green(checks, "pull_request", revision)
            verification = self.workers.root / f"verify-{task}"

            checkpoint = ledger.checkpoint(task)

            def verified():
                return ((gate.base, gate.head) == (base, revision)
                        and json.dumps(gate.plan, sort_keys=True) == plan
                        and gate.approved(verification, directory, ledger, task) is True
                        and ledger.checkpoint(task) == checkpoint)

            require(verified(), "missing evidence")
            self.current(task, base, revision)
            repo = self.workers.repo
            git(repo, "merge-base", "--is-ancestor", base, revision)
            self.pending = (task, revision)
            merged = git(repo, "commit-tree", revision + "^{tree}", "-p", base, "-p", revision,
                         "-m", "Offline integration").decode().strip()
            git(repo, "switch", "--detach", "-q", merged)
            self.pending = (task, revision, merged)
            receipt = push_ci(merged)
            self.history.append((task, revision, merged, receipt, checkpoint))
            green(receipt, "push", merged)
            require(verified()
                    and head(repo) == merged and not git(repo, "status", "--porcelain", "--ignored", "-uall")
                    and self.workers.clean(tree, revision), "moved during CI")
            git(repo, "update-ref", "refs/remotes/origin/main", merged, base)
            self.pending = None
            return ("simulated_done", task, revision, merged)
