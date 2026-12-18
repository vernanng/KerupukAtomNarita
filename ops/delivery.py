"""Read-only PR review and delivery evidence. Run from the repository root."""
import argparse
from datetime import datetime, timezone
import json
from pathlib import PurePosixPath
import re
import subprocess
from urllib.parse import urlencode


def api(path, items=None):
    cmd = ["gh", "api", "repos/{owner}/{repo}/" + path]
    if items:
        cmd.extend(["--paginate", "--jq", items + " | @json"])
    raw = subprocess.check_output(cmd, text=True)
    return [json.loads(line) for line in raw.splitlines()] if items else json.loads(raw)


def git(*args):
    return subprocess.check_output(["git", *args], encoding="utf-8", errors="surrogateescape").rstrip("\n")


def overlaps(paths, branch):
    shared, own = [], None
    for pr in api("pulls?state=open&base=main&per_page=100", ".[]"):
        number = pr["number"]
        head = pr["head"]
        if (head["ref"] == branch and head["repo"] and
                head["repo"]["id"] == pr["base"]["repo"]["id"]):
            own = pr
            continue
        files = api(f"pulls/{number}/files?per_page=100", ".[]")
        current = api(f"pulls/{number}")
        if (current["state"] != "open" or current["head"]["sha"] != head["sha"] or
                current["base"]["sha"] != pr["base"]["sha"] or len(files) != current["changed_files"]):
            raise ValueError(f"Incomplete or changing file list for #{number}. Repeat the plan.")
        matches = paths.intersection(f.get(key) for f in files for key in ("filename", "previous_filename"))
        if matches:
            shared.append(dict(pr=number, author=pr["user"]["login"], files=sorted(matches)))
    return shared, own


def plan(planned):
    branch = git("symbolic-ref", "--short", "HEAD")
    head = git("rev-parse", "HEAD")
    main = git("rev-parse", "origin/main")
    base = git("merge-base", main, head)

    def changed(*refs):
        return set(git("diff", "--name-only", "--no-renames", "-z", *refs, "--").split("\0")) - {""}

    paths = changed(base, head) | changed("HEAD") | changed("--cached", "HEAD")
    for name in planned:
        path = PurePosixPath(name)
        if path.is_absolute() or ".." in path.parts or not path.parts or name.endswith("/"):
            raise ValueError("Use repository-relative file names")
        paths.add(str(path))
    paths.update(filter(None, git("ls-files", "--others", "--exclude-standard", "-z").split("\0")))
    shared, own = overlaps(paths, branch)
    active = []
    if own:
        query = urlencode(dict(branch=branch, event="pull_request", per_page=100))
        runs = api("actions/workflows/go-ci.yml/runs?" + query, ".workflow_runs[]")
        active = [r["html_url"] for r in runs if r["status"] != "completed"
                  and r["head_sha"] == own["head"]["sha"]
                  and (not r["pull_requests"] or any(p["number"] == own["number"] for p in r["pull_requests"]))]
        current = api(f"pulls/{own['number']}")
        if current["state"] != "open" or current["head"]["sha"] != own["head"]["sha"]:
            raise ValueError("Published revision changed. Repeat the plan.")
    if api("commits/main")["sha"] != main:
        raise ValueError("origin/main is stale. Run git fetch origin main and repeat the plan.")
    return dict(branch=branch, local_head=head, main=main, main_included=base == main,
                changed_on_main=sorted(paths & changed(base, main)), overlaps=shared,
                current_pr=own["number"] if own else None, published_head=own["head"]["sha"] if own else None,
                active_ci=active)


def review(pr, routine=False):
    if pr["state"] != "open" or pr["base"]["ref"] != "main":
        raise ValueError("Expected an open PR targeting main")
    body = re.sub(r"<!--.*?-->", "", pr["body"] or "", flags=re.S)

    def field(name):
        values = re.findall(r"^- " + name + r":[ \t]*(.*)$", body, re.M)
        if len(values) != 1 or not values[0].strip():
            raise ValueError(f"Expected one populated {name} field")
        return values[0].strip()

    risk = field("Risk")
    if risk not in ("routine", "sensitive", "cross-platform"):
        raise ValueError("Specify routine, sensitive or cross-platform risk")
    allowed = ("independent", "self") if routine and risk == "routine" else ("independent",)
    review_type = field("Review type")
    if review_type not in allowed or field("Decision") != "pass":
        raise ValueError("Review incomplete or independent review required")
    reviewer = field("Reviewer")
    identity = reviewer.lstrip("@").strip().lower()
    if identity in ("", "pending", "unknown", "tbd", "none", "n/a", "-") or (
        review_type == "independent" and identity in ("self", "author", pr["user"]["login"].lower())
    ):
        raise ValueError("Identify the reviewer")
    sha = pr["head"]["sha"]
    if field("Reviewed SHA") != sha:
        raise ValueError("Review is stale or missing the full head SHA")
    return {"reviewed_head": sha, "reviewer": reviewer, "draft": pr["draft"]}


def seconds(start, end):
    def parse(value):
        return datetime.fromisoformat(value.replace("Z", "+00:00"))
    return int((parse(end) - parse(start)).total_seconds())


def owner_wait(pr):
    """Measure only an explicitly recorded request and response on this head."""
    body = re.sub(r"<!--.*?-->", "", pr["body"] or "", flags=re.S)
    entries = re.findall(r"^- Owner decision timing:[ \t]*(.*)$", body, re.M)
    if len(entries) != 1:
        return None
    fields = entries[0].split()
    if len(fields) != 3 or fields[0] != pr["head"]["sha"]:
        return None
    try:
        for value in fields[1:]:
            datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ")
        limit = pr.get("merged_at") or pr["updated_at"]
        if seconds(pr["created_at"], fields[1]) < 0 or seconds(*fields[1:]) < 0 or seconds(fields[2], limit) < 0:
            return None
    except (ValueError, OverflowError):
        return None
    return seconds(*fields[1:])


def handoff(pr, main):
    number, head = pr["number"], pr["head"]["sha"]
    behind = api(f"compare/{main}...{head}?per_page=1")["behind_by"]
    blockers = []
    if behind:
        blockers.append("Coordinate merge order and integrate current main")
    try:
        review(pr, routine=True)
    except ValueError as error:
        blockers.append(str(error))

    query = urlencode(dict(event="pull_request", head_sha=head, per_page=100))
    runs = api("actions/workflows/go-ci.yml/runs?" + query, ".workflow_runs[]")
    run = max((r for r in runs if r["head_sha"] == head and
               any(p["number"] == number for p in r["pull_requests"])), key=lambda r: r["id"], default=None)
    passed_at = None
    if not run or run["status"] != "completed" or run["conclusion"] != "success":
        blockers.append("Check the current Go CI run")
    else:
        jobs = api(f"actions/runs/{run['id']}/jobs?per_page=100", ".jobs[]")
        missing = []
        for name in ("go-ci", "Narita verification"):
            matches = [j for j in jobs if j["name"] == name and j["head_sha"] == head]
            if len(matches) != 1 or matches[0]["conclusion"] != "success":
                missing.append(f"Verify {name}")
        blockers.extend(missing)
        if not missing:
            passed_at = run["updated_at"]

    current = api(f"pulls/{number}")
    if (current["state"] != "open" or current["base"]["ref"] != "main" or
            current["head"]["sha"] != head or current["body"] != pr["body"] or current["draft"] != pr["draft"]):
        raise ValueError(f"PR #{number} changed. Refresh the queue.")
    return dict(pr=number, url=pr["html_url"], draft=pr["draft"], head=head, behind_by=behind,
                ci=run["html_url"] if run else None, ci_passed_at=passed_at, blockers=blockers,
                owner_response_seconds=owner_wait(pr))


def queue():
    main = api("commits/main")["sha"]
    rows = [handoff(pr, main) for pr in api("pulls?state=open&base=main&per_page=100", ".[]")]
    if api("commits/main")["sha"] != main:
        raise ValueError("Main changed. Refresh the queue.")
    rows.sort(key=lambda row: (bool(row["blockers"]), row["ci_passed_at"] or "z", row["pr"]))
    return dict(main=main, observed_at=datetime.now(timezone.utc).isoformat(),
                advisory="Confirm dependencies, live required checks and owner authorization.", prs=rows)


def report(pr):
    number = pr["number"]
    commits = api(f"pulls/{number}/commits?per_page=100", ".[]")
    revisions = {c["sha"] for c in commits}
    if len(revisions) != pr["commits"] or pr["head"]["sha"] not in revisions:
        raise ValueError("Incomplete or changing PR history")
    opened, merged = pr["created_at"], pr["merged_at"]
    query = urlencode(dict(branch=pr["head"]["ref"], event="pull_request", per_page=100))
    runs = api("actions/workflows/go-ci.yml/runs?" + query, ".workflow_runs[]")
    runs = [r for r in runs if r["head_sha"] in revisions and r["created_at"] >= opened
            and (not merged or r["created_at"] <= merged)
            and (not r["pull_requests"] or any(p["number"] == number for p in r["pull_requests"]))]
    if not runs:
        raise ValueError("No matching PR runs found")
    head_runs = [r for r in runs if r["head_sha"] == pr["head"]["sha"]]
    last = max(head_runs, key=lambda r: r["id"], default=None)
    post_ci = None
    if merged and last and last["conclusion"] == "success" and last["updated_at"] <= merged:
        post_ci = seconds(last["updated_at"], merged)
    total = cancelled = 0
    for run in runs:
        # A retry can carry successful jobs forward. Count each execution once.
        seen = set()
        jobs = api(f"actions/runs/{run['id']}/jobs?filter=all&per_page=100", ".jobs[]")
        for job in jobs:
            key = (job["name"], job["started_at"], job["completed_at"])
            if not job["runner_id"] or not job["completed_at"] or key in seen:
                continue
            seen.add(key)
            duration = seconds(job["started_at"], job["completed_at"])
            total += duration
            if run["conclusion"] == "cancelled":
                cancelled += duration
    return {
        "pr": number, "head": pr["head"]["sha"],
        "delivery_seconds": seconds(opened, merged) if merged else None,
        "owner_response_seconds": owner_wait(pr),
        "post_ci_seconds": post_ci,
        "post_open_edits": sum(len(c["parents"]) == 1 and c["commit"]["committer"]["date"] > opened
                               for c in commits),
        "merge_commits": sum(len(c["parents"]) > 1 for c in commits),
        "runs": len(runs), "reruns": sum(r["run_attempt"] - 1 for r in runs),
        "cancelled_runs": sum(r["conclusion"] == "cancelled" for r in runs),
        "failed_runs": sum(r["conclusion"] == "failure" for r in runs),
        "head_run": last["html_url"] if last else None,
        "head_result": last["conclusion"] if last else None,
        "head_ci_seconds": seconds(last["created_at"], last["updated_at"]) if last and last["conclusion"] else None,
        "job_seconds": total, "cancelled_job_seconds": cancelled,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("queue", help="List open PRs by review and CI evidence, oldest passing CI first")
    planning = commands.add_parser("plan", help="Check shared files, main and active PR runs")
    planning.add_argument("paths", nargs="*", help="Planned repository-relative file names")
    checking = commands.add_parser("review")
    checking.add_argument("pr", type=int)
    checking.add_argument("--routine", action="store_true", help="Allow self-review on a routine PR")
    commands.add_parser("report").add_argument("pr", type=int)
    args = parser.parse_args()
    try:
        if args.action == "queue":
            result = queue()
        elif args.action == "plan":
            result = plan(args.paths)
        else:
            pull = api(f"pulls/{args.pr}")
            result = review(pull, args.routine) if args.action == "review" else report(pull)
        print(json.dumps(result, indent=2))
    except (ValueError, subprocess.CalledProcessError) as exc:
        raise SystemExit(str(exc))
