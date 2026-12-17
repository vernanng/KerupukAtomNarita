#!/usr/bin/env python3
"""Screen proposed tasks and validate file ownership and dependencies for claims."""
import argparse
import json
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ISSUE_BRANCH = re.compile(r"issue-([1-9][0-9]*)-")
PATH = r"[^\s,`*?\[\]#(){}\\]+"
DEPENDENCIES = re.compile(r"#[1-9][0-9]*(?:\s*,\s*#[1-9][0-9]*)*")


def live_fields(issue):
    body = (issue.get("body") or "").replace("\r\n", "\n")
    match = re.search(r"(?m)^## Live State\s*$([\s\S]*?)(?=^#{1,6} |\Z)", body)
    return dict(re.findall(r"(?m)^[-*] \*\*([^*]+):\*\* *(.*)$", match[1])) if match else {}


def prose(issue):
    body = (issue.get("body") or "").replace("\r\n", "\n")
    return re.sub(r"(?ms)^ *(`{3,}|~{3,}).*?(?:^ *\1 *$|\Z)", "", body)


def directive(issue, name):
    body = prose(issue)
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


def linked_issues(pull):
    # A draft may use a custom branch. Ignore examples in fenced code blocks.
    links = set()
    owner = owner_number(pull)
    if owner:
        links.add(owner)
    for line in re.split(r"(?:[;,]\s*|\s+and\s+)(?=[a-z])|\n", prose(pull), flags=re.I):
        match = re.match(r"(?i)^\s*(?:[-*+]\s+)?(?:refs?|close[sd]?|fix(?:es|ed)?|resolve[sd]?)"
                         r":?\s+(#\d+(?:(?:,\s*|\s+(?:and\s+)?)#\d+)*)", line)
        if match:
            links.update(map(int, re.findall(r"#(\d+)", match[1])))
    return links


def matching_activation(issue, pulls):
    return [pull for pull in pulls if issue["number"] in linked_issues(pull)]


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
    return scopes


def gh(*args):
    return json.loads(subprocess.check_output(["gh", *args], text=True, stderr=subprocess.PIPE))


def read_pull_paths(pull):
    if not pull["changedFiles"]:
        return []
    # Older gh versions lack --slurp. Keep rename metadata and verify the total.
    files = []
    for offset in range(0, pull["changedFiles"] + 1, 100):
        page = gh("api", f"repos/{{owner}}/{{repo}}/pulls/{pull['number']}/files"
                  f"?per_page=100&page={offset // 100 + 1}")
        files.extend(page)
        if len(page) < 100:
            break
    if len(files) != pull["changedFiles"] or len({f["filename"] for f in files}) != len(files):
        raise ValueError(f"incomplete or changed files for PR #{pull['number']}")
    return [{"path": file[key]} for file in files
            for key in ("filename", "previous_filename") if key in file]


def open_work(screen=False):
    fields = "number,title,headRefName,changedFiles,isCrossRepository,body"
    if screen:
        fields += ",isDraft"
    with ThreadPoolExecutor(max_workers=2) as pool:
        issues_future = pool.submit(gh, "issue", "list", "--state", "open", "--limit", "1001",
                                    "--json", "number,title,state,body")
        pulls = gh("pr", "list", "--state", "open", "--limit", "1001", "--json", fields)
        issues = issues_future.result()
    if not isinstance(issues, list) or not isinstance(pulls, list):
        raise ValueError("invalid GitHub listing")
    if len(issues) > 1000 or len(pulls) > 1000:
        raise ValueError("over 1,000 open issues or PRs; narrow the workload before claiming")
    return issues, pulls


def snapshot(target=None):
    issues, pulls = open_work()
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
            pass  # The claim displays the syntax error for that issue.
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
    if any(pull.get("isCrossRepository") or pull["headRefName"] != args.branch for pull in active):
        raise ValueError(f"issue #{args.issue} has a different open feature branch")
    recorded_branch = fields.get("Branch / Worktree", "").strip().split(" @ ", 1)[0].strip("`")
    if fields.get("Status", "").strip() == "In Progress":
        owner = fields.get("Owner / Tool", fields.get("Owner / Tool / Model", "")).split(" / ")[0].strip()
        tool = os.environ.get("NARITA_AGENT", "").split(" / ")[0].strip()
        if not owner or owner.casefold() in {"unassigned", "pending", "none"}:
            raise ValueError(f"issue #{args.issue} has no verified owner; coordinate before retrying")
        if owner.casefold() != tool.casefold():
            raise ValueError(f"issue #{args.issue} is already claimed by {owner}")
        if recorded_branch not in {"", "pending", args.branch}:
            raise ValueError(f"issue #{args.issue} is already claimed on {recorded_branch}")
    retry = (active or recorded_branch == args.branch) and args.files is None
    scope = fields.get("Claimed files / areas", "") if args.files is None else args.files
    wanted, invalid = (legacy_paths if retry else paths)(scope)
    if (invalid or not wanted) and not retry:
        raise ValueError("pass --files with comma-separated repository file paths or declare scope in Live State")
    scopes = ownership(indexed, {number: live_fields(item) for number, item in indexed.items()}, pulls)
    blocked = blockers(issue, wanted, indexed, scopes)
    if blocked:
        raise ValueError("; ".join(blocked))


def terminal_line(value):
    return re.sub(r"[\x00-\x1f\x7f-\x9f]", " ", value)


# Match concrete words, not generic instructions. Similarity is advisory only.
IGNORE = set("a an and are as at be for from in is of on or the to with add fix update implement".split())


def words(text):
    return set(re.findall(r"[^\W_]+", text.casefold())) - IGNORE


def screen_task(task):
    refs = {int(n) for n in re.findall(r"#([1-9][0-9]*)\b", task)}
    wanted = words(re.sub(r"#\d+", "", task))
    if not wanted and not refs:
        raise ValueError("give a specific task or issue number")
    issues, pulls = open_work(screen=True)
    for item in issues + pulls:
        if (not isinstance(item, dict) or type(item.get("number")) is not int or
                not isinstance(item.get("title"), str) or not isinstance(item.get("body"), str)):
            raise ValueError("incomplete GitHub task metadata")
    for pull in pulls:
        if not isinstance(pull.get("headRefName"), str) or not isinstance(pull.get("isDraft"), bool):
            raise ValueError("incomplete GitHub PR metadata")
    missing = refs - {item["number"] for item in issues + pulls}
    if missing:
        raise ValueError("not found in open work: " + ", ".join(f"#{n}" for n in sorted(missing)))
    matches = []
    for item in issues + pulls:
        number, title, body = item["number"], item["title"], item["body"] or ""
        kind = "Issue"
        linked = number in refs
        if "headRefName" in item:
            kind = "Draft PR" if item["isDraft"] else "PR"
            linked = linked or bool(linked_issues(item) & refs)
        title_words = words(title)
        common = wanted & title_words
        # Require a stronger match in long descriptions than in titles.
        body_hits = len(wanted & words(body))
        title_match = wanted and len(common) >= min(2, len(wanted))
        if linked or title_match or (body_hits >= 3 and body_hits * 2 >= len(wanted)):
            blocked = linked and (kind != "Issue" or live_fields(item).get("Status", "").strip() == "In Progress")
            score = (blocked, linked, wanted == title_words, len(common), body_hits)
            matches.append((score, f"{kind} #{number}: {terminal_line(title)[:100]}"))
    if not matches:
        print(f"CLEAR: no likely matches ({len(issues)} open issues, {len(pulls)} open PRs)")
        return 0
    matches.sort(reverse=True)
    blocked = matches[0][0][0]
    print("BLOCKED: active work; coordinate with its owner" if blocked else
          "REVIEW: inspect scope and reuse existing work if equivalent")
    for _, label in matches[:5]:
        print(label)
    if len(matches) > 5:
        print(f"... {len(matches) - 5} more; narrow the task")
    return 3 if blocked else 2


def main():
    if sys.argv[1:2] == ["--task"] and len(sys.argv) == 3:
        try:
            raise SystemExit(screen_task(sys.argv[2]))
        except (subprocess.CalledProcessError, OSError, ValueError, KeyError, TypeError) as error:
            print("UNKNOWN:", terminal_line(str(error)), file=sys.stderr)
            raise SystemExit(1)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("issue", type=int)
    parser.add_argument("branch")
    parser.add_argument("--files")
    try:
        guard(parser.parse_args())
    except (subprocess.CalledProcessError, OSError, ValueError, KeyError, TypeError) as error:
        detail = getattr(error, "stderr", None) or str(error)
        print(terminal_line(f"team: {detail.strip()}"), file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
