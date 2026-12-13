#!/usr/bin/env python3
"""Show a ready batch or check one proposed Feature claim."""
import argparse
import json
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ISSUE_BRANCH = re.compile(r"issue-([1-9][0-9]*)-")
PATH = r"[^\s,`*?\[\]#(){}\\]+"
DEPENDENCIES = re.compile(r"#[1-9][0-9]*(?:\s*,\s*#[1-9][0-9]*)*")


def live_fields(issue):
    body = issue.get("body") or ""
    match = re.search(r"(?m)^## Live State\s*$([\s\S]*?)(?=^#{1,6} |\Z)", body)
    return dict(re.findall(r"(?m)^[-*] \*\*([^*]+):\*\* *(.*)$", match[1])) if match else {}


def directive(issue, name):
    body = issue.get("body") or ""
    body = re.sub(r"(?ms)^ *(`{3,}|~{3,}).*?(?:^ *\1 *$|\Z)", "", body)
    matches = re.findall(rf"(?im)^[ \t]*(?:[-*] )?{name}: *(.*)$", body)
    return ", ".join(m.strip() for m in matches) if matches else ""


def paths(scope):
    if scope.strip().lower() in {"", "none"}:
        return set(), []
    clean, ambiguous = set(), []
    for item in scope.split(","):
        path = item.strip().strip("`")
        base = path.rstrip("/")
        if re.fullmatch(PATH, path) and not set(base.split("/")) & {"", ".", ".."}:
            clean.add(path)
        else:
            ambiguous.append(item.strip())
    return clean, ambiguous


def legacy_paths(scope):
    # Older claims permit notes after a path. Keep concrete scopes and flag text we cannot use.
    return paths(re.sub(r"(?<=\S) +\([^,()]*\)(?=\s*(?:,|$))", "", scope))


def overlap(first, second):
    a, b = first.rstrip("/"), second.rstrip("/")
    return a == b or b.startswith(a + "/") or a.startswith(b + "/")


def dependencies(issue):
    value = directive(issue, "Depends on")
    if value.lower() in {"", "none"}:
        return set()
    if not DEPENDENCIES.fullmatch(value):
        raise ValueError("use Depends on: #N, #M")
    return set(map(int, re.findall(r"#(\d+)", value)))


def owner_number(pull):
    if pull.get("isCrossRepository"):
        return None
    match = ISSUE_BRANCH.match(pull["headRefName"])
    return int(match[1]) if match else None


def conflicts(wanted, shared, scopes, issue_number):
    ordered = sorted(wanted)
    for owner, label, held, other_shared in scopes:
        if owner == issue_number:
            continue
        shared_with_owner = shared & other_shared
        for a in ordered:
            for b in held:
                if overlap(a, b) and not (a == b and a in shared_with_owner):
                    yield f"{a} overlaps {label} ({b})"


def matching_activation(issue, pulls):
    return [pull for pull in pulls if owner_number(pull) == issue["number"]]


def completed(dependency):
    fields = live_fields(dependency)
    tracked = re.search(r"(?m)^## Live State\s*$", dependency.get("body") or "")
    return (dependency.get("state", "").upper() == "CLOSED"
            and dependency.get("stateReason", "COMPLETED") == "COMPLETED"
            and (not tracked or fields.get("Status", "").strip() == "Done"))


def shared_paths(issue):
    shared, invalid = paths(directive(issue, "Shared files"))
    if invalid or any(path.endswith("/") or Path(path).is_dir() for path in shared):
        return None
    return shared


def blockers(issue, wanted, issues, scopes):
    number = issue["number"]
    try:
        blocked = [
            f"dependency #{dep} is not completed" for dep in sorted(dependencies(issue))
            if not completed(issues.get(dep, {}))
        ]
    except ValueError as error:
        blocked = [str(error)]
    shared = shared_paths(issue)
    if shared is None:
        blocked.append("Shared files must list exact repository file paths")
    return blocked + list(dict.fromkeys(conflicts(wanted, shared or set(), scopes, number)))


def ownership(issues, fields, pulls):
    shared = {n: shared_paths(issue) or set() for n, issue in issues.items()}
    scopes = []
    for number, data in fields.items():
        if issues[number]["state"].upper() == "OPEN" and data.get("Status", "").strip() == "In Progress":
            held, _ = legacy_paths(data.get("Claimed files / areas", ""))
            if held:
                scopes.append((number, f"claim #{number}", sorted(held), shared[number]))
    for pull in pulls:
        owner = owner_number(pull)
        scopes.append((owner, f"PR #{pull['number']}", sorted(f["path"] for f in pull["files"]),
                       shared.get(owner, set())))
    return shared, scopes


def schedule(issues, pulls, limit=3):
    """Return dashboard rows and a greedy, deterministic batch."""
    by_number = {issue["number"]: issue for issue in issues}
    issue_fields = {number: live_fields(issue) for number, issue in by_number.items()}
    shared_files, scopes = ownership(by_number, issue_fields, pulls)
    owners = {owner_number(pull) for pull in pulls}
    batch = []
    rows = []
    for issue in sorted(issues, key=lambda row: row["number"]):
        if issue["state"].upper() != "OPEN":
            continue
        number = issue["number"]
        fields = issue_fields[number]
        status = fields.get("Status", "Backlog").strip()
        scope = fields.get("Claimed files / areas", "")
        wanted, invalid = paths(scope)
        _, ambiguous = legacy_paths(scope)
        blocked = blockers(issue, wanted, by_number, scopes)
        shared = shared_files[number]
        if status in {"Backlog", "Backlog Review"}:
            if fields.get("Ready", "").strip().lower() != "yes":
                blocked.append("ready marker missing")
            if not wanted or invalid:
                blocked.append("declare repository file paths")
            if number in owners:
                blocked.append("already has an open feature PR")
        eligible = status in {"Backlog", "Backlog Review"} and not blocked
        if eligible:
            blocked.extend(conflicts(wanted, shared, batch, number))
        scheduled = eligible and not blocked and len(batch) < limit
        if scheduled:
            batch.append((number, f"selected issue #{number}", sorted(wanted), shared))
        rows.append(dict(number=issue["number"], title=issue["title"], status=status,
                         owner=fields.get("Owner / Tool / Model", "unassigned"),
                         checkpoint=fields.get("Last checkpoint", ""),
                         next=fields.get("Next step / Blockers", ""),
                         heartbeat=fields.get("Heartbeat", ""),
                         files=sorted(wanted), scope_warning=ambiguous,
                         blocked_by=blocked, scheduled=scheduled))
    return rows


def gh(*args):
    return json.loads(subprocess.check_output(["gh", *args], text=True, stderr=subprocess.PIPE))


def read_pull_paths(pull):
    if not pull["changedFiles"]:
        return []
    pages = gh("api", "--paginate", "--slurp",
               f"repos/{{owner}}/{{repo}}/pulls/{pull['number']}/files?per_page=100")
    files = [file for page in pages for file in page]
    if len(files) != pull["changedFiles"]:
        raise ValueError(f"incomplete or changed files for PR #{pull['number']}")
    return [{"path": file[key]} for file in files
            for key in ("filename", "previous_filename") if key in file]


def snapshot(target=None):
    issues = gh("issue", "list", "--state", "open", "--limit", "1001", "--json",
                "number,title,state,body")
    pulls = gh("pr", "list", "--state", "open", "--limit", "1001", "--json",
               "number,title,headRefName,changedFiles,isCrossRepository")
    if len(issues) > 1000 or len(pulls) > 1000:
        raise ValueError("over 1,000 open issues or PRs; narrow the workload before claiming")
    # Use the REST file list to reserve both names when a PR renames a file.
    with ThreadPoolExecutor(max_workers=6) as pool:
        for pull, paths_from_pr in zip(pulls, pool.map(read_pull_paths, pulls)):
            pull["files"] = paths_from_pr
    missing = set()
    for issue in issues:
        if target is not None and issue["number"] != target:
            continue
        try:
            missing.update(dependencies(issue))
        except ValueError:
            pass  # The dashboard or claim displays the syntax error for that issue.
    for dependency in sorted(missing - {issue["number"] for issue in issues}):
        try:
            issues.append(gh("issue", "view", str(dependency), "--json", "number,state,stateReason,body"))
        except subprocess.CalledProcessError:
            continue  # The affected row stays blocked by the unresolved dependency.
    return issues, pulls


def guard(args):
    issues, pulls = snapshot(args.issue)
    indexed = {issue["number"]: issue for issue in issues}
    issue = indexed.get(args.issue)
    if issue is None or issue["state"].upper() != "OPEN":
        raise ValueError(f"issue #{args.issue} is not open or could not be read")
    fields = live_fields(issue)
    active = matching_activation(issue, pulls)
    if any(pull["headRefName"] != args.branch for pull in active):
        raise ValueError(f"issue #{args.issue} has a different open feature branch")
    recorded_branch = fields.get("Branch / Worktree", "").strip().split(" @ ", 1)[0].strip("`")
    if fields.get("Status", "").strip() == "In Progress" and recorded_branch not in {"", "pending", args.branch}:
        raise ValueError(f"issue #{args.issue} is already claimed on {recorded_branch}")
    retry = (active or recorded_branch == args.branch) and args.files is None
    scope = fields.get("Claimed files / areas", "") if args.files is None else args.files
    wanted, invalid = (legacy_paths if retry else paths)(scope)
    if (invalid or not wanted) and not retry:
        raise ValueError("pass --files with comma-separated repository file paths or declare scope in Live State")
    _, scopes = ownership(indexed, {number: live_fields(item) for number, item in indexed.items()}, pulls)
    blocked = blockers(issue, wanted, indexed, scopes)
    if blocked:
        raise ValueError("; ".join(blocked))


def terminal_line(value):
    return re.sub(r"[\x00-\x1f\x7f-\x9f]", " ", value)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--limit", type=int, default=3)
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--check-claim", nargs=2, metavar=("ISSUE", "BRANCH"), help=argparse.SUPPRESS)
    parser.add_argument("--files", help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.limit < 1:
        parser.error("--limit must be positive")
    try:
        if args.check_claim:
            number, args.branch = args.check_claim
            args.issue = int(number)
            guard(args)
            return
        rows = schedule(*snapshot(), limit=args.limit)
        if args.json:
            print(json.dumps(rows, indent=2))
            return
        print("Ready batch:", ", ".join(f"#{r['number']}" for r in rows if r["scheduled"]) or "none")
        for row in rows:
            print(terminal_line(f"#{row['number']} [{row['status']}] {row['title']} | {row['owner']}"))
            for label, key in (("checkpoint", "checkpoint"), ("next", "next"), ("heartbeat", "heartbeat")):
                if row[key]:
                    print(terminal_line(f"  {label}: {row[key]}"))
            for blocker in row["blocked_by"]:
                print(terminal_line(f"  blocked: {blocker}"))
            if row["scope_warning"]:
                print(terminal_line("  ambiguous scope: " + ", ".join(row["scope_warning"])))
    except (subprocess.CalledProcessError, OSError, ValueError, KeyError, TypeError) as error:
        detail = getattr(error, "stderr", None) or str(error)
        print(terminal_line(f"team: {detail.strip()}"), file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
