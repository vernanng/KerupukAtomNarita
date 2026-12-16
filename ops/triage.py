"""Label from trusted Actions code, or preview/sync intake on the Mac."""
import argparse
import base64
import json
import os
import re
import subprocess

REPO = "vernanng/KerupukAtomNarita"
TYPES = {
    "bug": r"^(fix|bug|regression|repair)\b",
    "documentation": r"^(docs?|document|readme)\b",
    "refactor": r"^refactor\b",
    "tests": r"^(tests?|add tests?)\b",
    "ci": r"^(ci|github actions)\b",
    "feature": r"^(add|enable|build|implement|introduce|integrate|support|allow|create)\b",
}
AREAS = {
    "area:android": r"\bandroid\b",
    "area:ios": r"\bios\b",
    "area:orders": r"\b(checkout|orders?|payments?|doku|pricing|stock|shipping|cart)\b",
    "area:messaging": r"\b(whatsapp|whatsappcampaign|inbox)\b",
    "area:workflow": r"\b(workflows?|ops|triage|github actions|ci)\b",
    "area:database": r"\b(db/schema|migrations?|sqlite)\b",
    "area:storefront": r"\b(storefront|homepage|catalog|web/templates)\b",
}
TYPE_LABELS = TYPES.keys() | {"question"}
MANUAL = {"triage:manual", "duplicate", "invalid", "wontfix"}


def classify(title, paths=()):
    title = title.lower().strip()
    kind = next((k for k, pattern in TYPES.items() if re.search(pattern, title)), None)
    text = "\n".join([title, *paths]).lower().replace("_", " ")
    areas = {k for k, pattern in AREAS.items() if re.search(pattern, text)}
    return kind, areas


def labels(item):
    return {label["name"].lower() for label in item["labels"]}


def additions(item, paths):
    current = labels(item)
    if item["state"] != "open" or current & MANUAL:
        return []
    kind, areas = classify(item["title"], paths)
    if kind and not current.intersection(TYPE_LABELS):
        areas.add(kind)
    return sorted(areas - current)


def gh(*args, payload=None):
    out = subprocess.check_output(["gh", *args], text=True,
                                  input=json.dumps(payload) if payload else None)
    return json.loads(out)


def report_advice(decision):
    # Only fixed messages here: never put titles or user input in Markdown.
    if path := os.getenv("GITHUB_STEP_SUMMARY"):
        try:
            with open(path, "a") as summary:
                print(f"Triage advice: {decision}.", file=summary)
        except OSError:
            print(f"Triage advice: {decision}.")


def advice_title(item, add):
    action = os.getenv("ACTION")
    if action == "edited" and os.getenv("TITLE_CHANGED") != "true":
        report_advice("skipped — title unchanged")
        return
    if action not in ("opened", "reopened", "edited") and os.getenv("GITHUB_EVENT_NAME") != "workflow_dispatch":
        report_advice("skipped — event is not a trigger")
        return
    if item.get("author_association") not in ("OWNER", "MEMBER", "COLLABORATOR") or item["user"]["type"] != "User":
        report_advice("skipped — author not eligible")
        return
    current = labels(item) | set(add)
    if current.intersection(TYPE_LABELS) and current.intersection(AREAS):
        report_advice("skipped — type and area already known")
        return
    return base64.b64encode(item["title"][:256].encode()).decode()


def event(number):
    if not re.fullmatch("[1-9][0-9]{0,9}", number):
        raise SystemExit("Expected a positive issue or PR number")
    base = f"repos/{REPO}"
    url = f"{base}/issues/{number}"
    item = gh("api", url)
    if item["state"] != "open" or labels(item) & MANUAL:
        report_advice("skipped — closed" if item["state"] != "open" else "skipped — manual triage label")
        return
    paths = []
    if "pull_request" in item:
        # shortcut: sample the first 100 paths, paginate if large PRs need broader coverage.
        paths = gh("api", f"{base}/pulls/{number}/files?per_page=100", "--jq", "[.[].filename]")
    add = additions(item, paths)
    if add:
        gh("api", url + "/labels", "--method", "POST", "--input", "-", payload={"labels": add})
    print(f"#{number} added {add}")
    title = advice_title(item, add)
    if title:
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            print(f"title64={title}", file=output)
        report_advice("requested — see the advice job for the outcome")
    elif title == "":
        report_advice("skipped — empty title")


def destination(issue, duplicate):
    body = (issue["body"] or "").lower().replace("\r\n", "\n")
    if len(body) > 8000:
        return
    if issue["assignees"] or labels(issue) & MANUAL or re.search(
        r"(?m)^- \*\*(?:owner / tool / model|branch / worktree):\*\* (?!unassigned|pending)\S"
        r"|^- \*\*status:\*\* (?!backlog\s*$)\S", body
    ):
        return
    cards = [p for p in issue["projectItems"] if p["title"] == "Kerupuk Atom Narita"]
    if len(cards) != 1:
        return
    status = (cards[0]["status"] or {}).get("name")
    if status not in (None, "Backlog"):
        return
    prose = re.sub(r"(?ms)^ *(~{3,}|`{3,}).*?(?:^ *\1 *$|\Z)", "", body)
    ready = (not duplicate and "observable behavior 1" not in body
             and re.search(r"(?m)^## acceptance criteria\s*\n- \[[ x]\] .{8}", prose)
             and not re.search(r"\b(blocked by|depends on)\b[^\n#]*#\d+", body))
    target = "Backlog Review" if ready else "Backlog"
    return target if target != status else None


def intake(sync):
    fields = "number,title,body,assignees,labels,projectItems,updatedAt"
    issues = gh("issue", "list", "--repo", REPO, "--state", "open", "--limit", "101", "--json", fields)
    if len(issues) > 100:
        raise SystemExit("Over 100 open issues, paginate before sorting")
    if sync:
        if os.environ.get("GITHUB_ACTIONS") or any(os.getenv("NARITA_WORK_STATUS_" + k)
                                                   for k in ("OWNER", "PROJECT")):
            raise SystemExit("Use local Narita board defaults")
        if gh("repo", "view", "--json", "nameWithOwner")["nameWithOwner"] != REPO:
            raise SystemExit("Run from Narita")
        project = gh("project", "view", "9", "--owner", "vernanng", "--format", "json")
        if project["title"] != "Kerupuk Atom Narita":
            raise SystemExit("Unexpected project")
    for issue in issues:
        n = str(issue["number"])
        same = [i["number"] for i in issues if i != issue and
                i["title"].strip().casefold() == issue["title"].strip().casefold()]
        target = destination(issue, same)
        kind, areas = classify(issue["title"])
        risk = bool(areas & {"area:orders", "area:database"})
        model = "Astra" if risk else "Luna" if kind == "documentation" else "Sol"
        priority = "review first" if risk or kind == "bug" else "normal"
        print(f"#{n} -> {target or 'keep'} | {priority} / {model} | {sorted(areas)}"
              + (f" | possible duplicates {same}" if same else ""))
        if target and sync:
            fresh = gh("issue", "view", n, "--repo", REPO, "--json", fields + ",state")
            if (fresh["state"] == "OPEN" and fresh["updatedAt"] == issue["updatedAt"]
                    and destination(fresh, same) == target):
                subprocess.run(["sh", "ops/board-status", n, target], check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--event", action="store_true", help="apply labels in Actions")
    mode.add_argument("--sync", action="store_true", help="apply local board moves")
    args = parser.parse_args()
    if args.event:
        if os.getenv("GITHUB_REPOSITORY") != REPO:
            raise SystemExit("Unexpected repository")
        event(os.environ["NUMBER"])
    else:
        intake(args.sync)
