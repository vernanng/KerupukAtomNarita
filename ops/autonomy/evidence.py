"""Offline evidence for trusted fixture controllers. Never execute packet text."""

import hashlib
import json
import os
import re
import shlex
import subprocess
import time
from dataclasses import replace
from pathlib import Path

CASES = {
    "fix": ("regression",),
    "feature": ("success", "failure"),
    "performance": ("benchmark",),
    "interface": ("htmx", "no_js"),
    "money": ("money_expected", "money_committed_sql"),
    "stock": ("stock_expected", "stock_committed_sql"),
    "migration": ("previous_binary",),
}
CHECK = ("sh", "ops/check")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def run(root, argv):
    try:
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        result = subprocess.run(argv, cwd=root, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                timeout=300, check=False)
        return result.returncode, result.stdout
    except OSError:
        return 127, b""
    except subprocess.TimeoutExpired:
        return 124, b""


def clean(root, revision):
    return (run(root, ("git", "rev-parse", "--verify", "HEAD")) == (0, (revision + "\n").encode())
            and run(root, ("git", "status", "--porcelain", "--untracked-files=all")) == (0, b""))


class Evidence:
    def __init__(self, packet, scopes, proofs, steps, *, inputs=()):
        data = json.loads(packet.text)
        if data["version"] != 1 or data["role"] != "worker":
            raise ValueError("expected worker packet v1")
        self.head, self.base = data["head"], data["base"]
        if self.head == self.base or not all(re.fullmatch("[0-9a-f]{40}", sha)
                                             for sha in (self.head, self.base)):
            raise ValueError("invalid revisions")
        scopes = set(scopes)
        if not scopes & {"feature", "fix", "performance"} or not scopes <= CASES.keys():
            raise ValueError("missing or unknown scope")
        names = {name for scope in scopes for name in CASES[scope]}
        if not steps or any(not s.strip() for s in steps) or names != proofs.keys():
            raise ValueError("missing or unexpected mandatory checks")
        self.proofs = {name: tuple(argv) for name, argv in proofs.items()}
        if any(not argv or not Path(argv[0]).is_absolute() for argv in self.proofs.values()):
            raise ValueError("use absolute controller adapters")
        commands = {name: shlex.join(argv) for name, argv in self.proofs.items()}
        if set(data["checks"]) != {"sh ops/check", *commands.values()}:
            raise ValueError("packet checks differ from trusted commands")
        self.inputs = tuple(Path(p).absolute() for p in inputs)
        self.plan = dict(packet=digest(packet.text.encode()), base=self.base, head=self.head,
                         criteria=data["acceptance"], scopes=sorted(scopes), steps=sorted(steps),
                         commands=commands, adapters=self.adapters(), inputs=self.input_hashes())

    def input_hashes(self):
        return [dict(path_sha256=digest(os.fsencode(p.resolve(strict=True))),
                     content_sha256=digest(p.read_bytes())) for p in self.inputs]

    @property
    def receipt(self):
        return f"check: verified head and base\n{self.head}\n{self.base}\n".encode()

    def adapters(self):
        return {name: digest(Path(argv[0]).read_bytes()) if Path(argv[0]).is_file() else None
                for name, argv in self.proofs.items()}

    def trusted(self, root, baseline=None):
        code, script = run(root, ("git", "show", self.base + ":ops/check"))
        check = Path(root) / "ops/check"
        paths = [Path(argv[0]) for argv in self.proofs.values()]
        for path in paths + list(self.inputs):
            if any(d and path.resolve().is_relative_to(Path(d).resolve()) for d in (root, baseline)):
                return False
        try:
            return (code == 0 and check.is_file() and not check.is_symlink()
                    and check.read_bytes() == script and self.plan["adapters"] == self.adapters()
                    and self.plan["inputs"] == self.input_hashes())
        except OSError:
            return False

    def affected(self, output):
        lines = output.decode(errors="replace").splitlines()
        if lines and lines[0].startswith("Review hints:"):
            lines.pop(0)
        if lines[-3:] != ["check: PASS", self.head, self.base]:
            return False
        rows = [re.fullmatch(r"PASS (.+) \([0-9]+s\)", line) for line in lines[:-3]]
        return all(rows) and sorted(row[1] for row in rows) == self.plan["steps"]

    def capture(self, cwd, name, argv, before=False):
        revision = self.base if before else self.head
        if not clean(cwd, revision):
            raise ValueError("dirty or stale fixture")
        start = time.monotonic_ns()
        code, raw = run(cwd, argv)
        row = dict(case=name, revision=revision, command=shlex.join(argv), exit=code,
                   elapsed_ns=time.monotonic_ns() - start, output_sha256=digest(raw))
        ok = code == 0
        if name == "affected":
            ok &= self.affected(raw)
        elif name == "receipt":
            ok &= raw == self.receipt
        elif before and name == "regression":
            ok = code == 1 and raw == b"FAIL regression\n"
        elif name == "benchmark" or name.endswith(("_expected", "_committed_sql")):
            match = re.fullmatch(rb"PASS " + name.encode() + rb" (-?[0-9]{1,20})\n", raw)
            ok &= match is not None
            if match:
                row["value"] = int(match[1])
                if name == "benchmark":
                    ok &= row["value"] > 0
        else:
            ok &= raw == f"PASS {name}\n".encode()
        row["passed"] = ok and clean(cwd, revision)
        if not row["passed"]:
            row["failure"] = f"{name} exit {code} [REDACTED]"
        return row

    def collect(self, root, baseline, directory, ledger, event):
        """Run approved adapters, save one manifest and anchor its digest in #581."""
        # Invalidate even on an aborted rerun, before starting any subprocess.
        current = Path(directory) / f"approved-{event.task_id}"
        current.unlink(missing_ok=True)
        if baseline is None and ("regression" in self.proofs or "benchmark" in self.proofs):
            raise ValueError("baseline required for comparison")
        if not self.trusted(root, baseline):
            raise ValueError("untrusted runner or changed adapter")
        if event.revision != self.head:
            raise ValueError("wrong verification revision")
        rows = [self.capture(baseline, name, self.proofs[name], before=True)
                for name in ("regression", "benchmark") if name in self.proofs]
        rows.append(self.capture(root, "affected", (*CHECK, "--record")))
        for name in sorted(self.proofs):
            rows.append(self.capture(root, name, self.proofs[name]))
        rows.append(self.capture(root, "receipt", (*CHECK, "--evidence", self.head)))
        passed = all(row["passed"] for row in rows) and self.trusted(root, baseline)
        values = {row["case"]: row.get("value") for row in rows}
        for scope in ("money", "stock"):
            if scope in self.plan["scopes"]:
                expected, actual = CASES[scope]
                passed &= values[expected] == values[actual]
        manifest = dict(task=event.task_id, event=event.event_id, plan=self.plan,
                        checks=rows, passed=passed)
        encoded = json.dumps(manifest, sort_keys=True, separators=(",", ":")).encode()
        sha = digest(encoded)
        (Path(directory) / (sha + ".json")).write_bytes(encoded)
        result = replace(event, stage="verify_passed" if passed else "verify_failed", evidence_sha256=sha)
        ledger.record(result)
        if passed and ledger.checkpoint(event.task_id) == result:
            current.write_text(sha)
        return result

    def approved(self, root, directory, ledger, task_id):
        """Only the current private journal checkpoint can authorize this packet."""
        event = ledger.checkpoint(task_id)
        if not event or event.stage != "verify_passed" or event.revision != self.head:
            return False
        try:
            if (Path(directory) / f"approved-{task_id}").read_bytes() != event.evidence_sha256.encode():
                return False
            encoded = (Path(directory) / (event.evidence_sha256 + ".json")).read_bytes()
        except OSError:
            return False
        if digest(encoded) != event.evidence_sha256:
            return False
        manifest = json.loads(encoded)
        return (manifest["passed"] is True and manifest["plan"] == self.plan
                and manifest["task"] == task_id and manifest["event"] == event.event_id
                and clean(root, self.head) and self.trusted(root)
                and run(root, (*CHECK, "--evidence", self.head)) == (0, self.receipt)
                and clean(root, self.head))
