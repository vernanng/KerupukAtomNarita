"""Offline packet v1 for approved #595 issue["packet"] inputs. See packet.md."""

import json
import re
from dataclasses import dataclass

TARGET = {"worker": 8000, "reviewer": 5000}
FIELDS = {"objective", "acceptance", "allowed_paths", "dependencies",
          "stacking", "provides", "consumes"}
SECRET = re.compile(
    r"-----BEGIN [^-]*PRIVATE KEY-----|\b(?:github_pat_|gh[pousr]_|sk-|AKIA|ASIA)[\w-]{8,}"
    r"|\beyJ[\w-]+\.[\w-]+\.[\w-]+|://[^/\s]+@"
    r"|::add-mask::|[?&](?:code|sig|signature|credential|key)="
    r"|--(?:password|passwd|token|api[-_]key|secret)\s+\S+"
    r"|\b(?:bearer|basic)\s+\S+"
    r"|(?:password|passwd|secret|token|api[-_ ]?key|authorization|cookie|private[-_ ]?key)"
    r"""['"]?\s*(?::|=(?!>))""", re.I)


def required(value):
    if not isinstance(value, str) or not value.strip() or SECRET.search(value):
        raise ValueError("Supply nonempty sanitized context before building a packet.")
    return value


def strings(items, *, optional=False):
    if not isinstance(items, (list, tuple)) or (not items and not optional):
        raise ValueError("Expected a list of packet fields.")
    return [required(item) for item in items]


@dataclass(frozen=True)
class Packet:
    text: str
    tokens: int
    action: str
    # Path, rationale and marginal input tokens, outside the measured payload.
    costs: tuple


def build(task, *, role, base, head, instructions, checks, count,
          sanitized=False, diff="", last_failure="", expansions=()):
    """Bind one approved intake task. Expansions are (path, reason, excerpt) triples."""
    if sanitized is not True:
        raise ValueError("Approve sanitized fixture inputs before building a packet.")
    if set(task) != FIELDS or role not in TARGET:
        raise ValueError("Unknown intake fields or role.")
    if not all(re.fullmatch("[0-9a-f]{40}", sha) for sha in (base, head)):
        raise ValueError("Supply full base and head SHAs.")
    deps = task["dependencies"]
    if (not isinstance(deps, (tuple, list)) or any(type(d) != int or d <= 0 for d in deps)
            or task["stacking"] not in (None, "allow", "forbid")):
        raise ValueError("Invalid dependencies or stacking.")
    paths = strings(task["allowed_paths"])
    for path in paths:
        if (not re.fullmatch(r"[a-zA-Z0-9_.+/-]+", path)
                or set(path.lower().split("/")) & {"", ".", "..", ".git"}
                or path.lower().split("/")[0] in {"ios", "android"}):
            raise ValueError("Expected approved non-native file paths.")
    data = dict(version=1, role=role, objective=required(task["objective"]),
                acceptance=strings(task["acceptance"]), instructions=required(instructions),
                allowed_paths=paths, dependencies=deps, stacking=task["stacking"],
                provides=strings(task["provides"], optional=True),
                consumes=strings(task["consumes"], optional=True),
                base=base, head=head, checks=strings(checks),
                budget={"soft_input_tokens": TARGET[role]})
    if diff or role == "reviewer":
        data["diff"] = required(diff)
        old = {"a/" + p for p in paths}
        new = {"b/" + p for p in paths}
        if not diff.startswith("diff --git "):
            raise ValueError("Supply a Git patch.")
        for line in diff.splitlines():
            if line.startswith("diff "):
                parts = line.split()
                if (len(parts) != 4 or parts[1] != "--git"
                        or parts[2] not in old or parts[3] not in new):
                    raise ValueError("Patch outside approved files.")
            elif ((line.startswith("--- ") and line[4:] not in old and line[4:] != "/dev/null")
                  or (line.startswith("+++ ") and line[4:] not in new and line[4:] != "/dev/null")):
                raise ValueError("Patch outside approved files.")
    # Withhold the entire excerpt before slicing, including multiline credentials.
    data["last_failure"] = "[REDACTED]" if SECRET.search(last_failure) else last_failure[-1000:]

    def measure():
        text = json.dumps(data, ensure_ascii=False, separators=(",", ":"))
        tokens = count(text)
        if type(tokens) != int or tokens <= 0:
            raise ValueError("Invalid token count.")
        return text, tokens

    text, tokens = measure()
    costs = []
    for path, reason, excerpt in expansions:
        if path not in paths:
            raise ValueError("Request approval for additional context.")
        entry = dict(path=path, reason=required(reason), excerpt=required(excerpt))
        data.setdefault("context", []).append(entry)
        text, total = measure()
        costs.append((path, reason, total - tokens))
        tokens = total
    action = "split or request narrower context" if tokens > TARGET[role] else "within target"
    return Packet(text, tokens, action, tuple(costs))
