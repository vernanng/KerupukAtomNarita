"""Read-only PR review and delivery evidence. Run from the repository root."""
import argparse
from datetime import datetime
import json
import re
import subprocess
from urllib.parse import urlencode


def api(path, items=None):
    cmd = ["gh", "api", "repos/{owner}/{repo}/" + path]
    if items:
        cmd.extend(["--paginate", "--jq", items + " | @json"])
    raw = subprocess.check_output(cmd, text=True)
    return [json.loads(line) for line in raw.splitlines()] if items else json.loads(raw)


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
    parser.add_argument("action", choices=["review", "report"])
    parser.add_argument("pr", type=int)
    parser.add_argument("--routine", action="store_true", help="Allow self-review on a routine PR")
    args = parser.parse_args()
    try:
        pull = api(f"pulls/{args.pr}")
        result = review(pull, args.routine) if args.action == "review" else report(pull)
        print(json.dumps(result, indent=2))
    except (ValueError, subprocess.CalledProcessError) as exc:
        raise SystemExit(str(exc))
