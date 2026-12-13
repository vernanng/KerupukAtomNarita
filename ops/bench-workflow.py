#!/usr/bin/env python3
"""Benchmark the Narita agent workflow: instruction load, preflight cost,
local checks, hygiene, CI and PR shape.

Usage: python3 ops/bench-workflow.py [REPO] [OUT.json]
Instruction scenarios count only files an agent is told to read for that task:
the design catalog and Ask Emil count for every UI task only while narita-design
mandates them, and daisyUI counts only while it is an auto-discovered skill."""
import json, os, re, statistics, subprocess, sys, time
from datetime import datetime

repo = sys.argv[1] if len(sys.argv) > 1 else "."
out = sys.argv[2] if len(sys.argv) > 2 else None
os.chdir(repo)
R = {"revision": subprocess.run(["git", "rev-parse", "--short", "HEAD"], capture_output=True, text=True).stdout.strip(),
     "taken_at": datetime.now().isoformat(timespec="seconds")}

def size(p):
    return os.path.getsize(p) if os.path.exists(p) else 0

def tok(b):
    return round(b / 4)

# 1. Instruction load per scenario (bytes an agent must read before working)
S = ".agents/skills"
D = ".agents/design-library"
always = ["AGENTS.md"]
backend = always + [f"{S}/feature/SKILL.md", f"{S}/feature/references/narita-orders.md"]
ui = always + [f"{S}/feature/SKILL.md", f"{S}/narita-design/SKILL.md"]
design_text = open(f"{S}/narita-design/SKILL.md").read() if os.path.exists(f"{S}/narita-design/SKILL.md") else ""
if re.search(r"Consult the \[guide catalog\]", design_text):  # mandatory for every UI task
    ui += [f"{D}/CATALOG.md", f"{D}/ask-emil/SKILL.md"]
daisy = [f"{S}/daisyui/SKILL.md", f"{S}/daisyui/usage/SKILL.md", f"{S}/daisyui/colors/SKILL.md",
         f"{S}/daisyui/components/button.md", f"{S}/daisyui/components/card.md"]
if os.path.exists(f"{S}/daisyui/SKILL.md"):
    ui += daisy  # auto-discovered skill that says "must use" for any HTML
multi = backend + [f"{S}/codex-collab/SKILL.md"]
R["instructions"] = {}
for name, files in [("always_loaded", always), ("backend_feature", backend), ("ui_feature", ui), ("multi_model_feature", multi)]:
    b = sum(size(f) for f in files)
    R["instructions"][name] = {"files": len([f for f in files if os.path.exists(f)]), "bytes": b, "approx_tokens": tok(b)}

# Duplication of workflow rules across the four core instruction files
core = ["AGENTS.md", f"{S}/feature/SKILL.md", f"{S}/narita-design/SKILL.md", f"{S}/codex-collab/SKILL.md"]
rules = {"work-status preflight": r"ops/work-status", "Live State": r"Live State", "worktree remove": r"git worktree remove",
         "fresh-context peer review": r"fresh-context", "Refs/Closes switch": r"Closes #", "tool/model attribution": r"model-name|human-readable model"}
texts = {f: open(f).read() if os.path.exists(f) else "" for f in core}
R["duplication"] = {k: sum(1 for t in texts.values() if re.search(v, t)) for k, v in rules.items()}
R["duplication_total_restatements"] = sum(R["duplication"].values())

# 2. Timed commands
def timed(cmd, runs=1, env=None):
    times, outb, ok = [], 0, True
    for _ in range(runs):
        t = time.perf_counter()
        p = subprocess.run(cmd, shell=True, capture_output=True, env={**os.environ, **(env or {})})
        times.append(time.perf_counter() - t)
        outb = len(p.stdout) + len(p.stderr)
        ok = ok and p.returncode == 0
    return {"median_s": round(statistics.median(times), 2), "runs": runs, "output_bytes": outb,
            "output_tokens": tok(outb), "ok": ok}

R["preflight"] = {
    "work_status_online": timed("sh ops/work-status", 3),
    "work_status_offline": timed("sh ops/work-status --offline", 3),
}
ws = subprocess.run("sh ops/work-status --offline", shell=True, capture_output=True, text=True).stdout
R["preflight"]["work_status_offline"]["lines"] = ws.count("\n")

checks = {} if os.environ.get("BENCH_SKIP_CHECKS") else {
    "gofmt": "test -z \"$(gofmt -l .)\"",
    "go_vet": "go vet ./...",
    "go_test_uncached": "go test -count=1 ./...",
    "go_test_cached": "go test ./...",
    "ops_shell_tests": "bash ops/test-activate && sh ops/test-work-status && sh ops/test-codex-run && sh ops/test-local-preview",
    "ops_node_tests": "for f in ops/test-*.cjs; do node \"$f\" || exit 1; done",
}
R["local_checks"] = {k: timed(v) for k, v in checks.items()}
if os.path.exists("ops/check") and not os.environ.get("BENCH_SKIP_CHECKS"):
    R["local_checks"]["ops_check_all"] = timed("sh ops/check --all")
parts = [v for k, v in R["local_checks"].items() if k not in ("go_test_cached", "ops_check_all")]
R["local_checks_total_s"] = round(sum(v["median_s"] for v in parts), 1)
R["local_checks_total_output_tokens"] = sum(v["output_tokens"] for v in parts)

# 3. Hygiene
wt = subprocess.run("git worktree list --porcelain", shell=True, capture_output=True, text=True).stdout
R["hygiene"] = {
    "worktrees": wt.count("worktree "),
    "stale_merged_clean_worktrees": ws.count("[merged stale-candidate]"),
    "local_branches": len(subprocess.run("git branch", shell=True, capture_output=True, text=True).stdout.splitlines()),
    "preview_listeners": int(subprocess.run(
        "lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null | awk 'NR>1 && tolower($1) ~ /(narita|preview)/' | wc -l",
        shell=True, capture_output=True, text=True).stdout.strip() or 0),
}

# 4. CI coverage + duration
ci = open(".github/workflows/go-ci.yml").read()
optests = sorted(f for f in os.listdir("ops") if f.startswith("test-"))
R["ci"] = {"ops_tests_total": len(optests), "ops_tests_in_ci": [f for f in optests if f in ci],
           "ops_tests_not_in_ci": [f for f in optests if f not in ci],
           "ios_in_ci": "xcodebuild" in ci, "android_in_ci": "gradlew" in ci}
try:
    runs = json.loads(subprocess.run("gh run list --workflow go-ci.yml --status success --limit 30 --json event,startedAt,updatedAt",
                                     shell=True, capture_output=True, text=True).stdout)
    d = lambda r: (datetime.fromisoformat(r["updatedAt"].replace("Z", "+00:00")) - datetime.fromisoformat(r["startedAt"].replace("Z", "+00:00"))).total_seconds()
    for ev in ("pull_request", "push"):
        xs = [d(r) for r in runs if r["event"] == ev]
        R["ci"][f"{ev}_median_s"] = round(statistics.median(xs)) if xs else None
except Exception as e:
    R["ci"]["error"] = str(e)

# 5. PR shape (last 30 merged)
try:
    prs = json.loads(subprocess.run("gh pr list --state merged --limit 30 --json additions,deletions,changedFiles,createdAt,mergedAt,reviews",
                                    shell=True, capture_output=True, text=True).stdout)
    lines = [p["additions"] + p["deletions"] for p in prs]
    ttm = [(datetime.fromisoformat(p["mergedAt"].replace("Z", "+00:00")) - datetime.fromisoformat(p["createdAt"].replace("Z", "+00:00"))).total_seconds() / 60 for p in prs]
    R["prs"] = {"sample": len(prs), "median_changed_lines": statistics.median(lines), "median_files": statistics.median(p["changedFiles"] for p in prs),
                "pct_over_600_lines": round(100 * sum(l > 600 for l in lines) / len(lines)),
                "median_minutes_to_merge": round(statistics.median(ttm)),
                "pct_with_github_review": round(100 * sum(bool(p["reviews"]) for p in prs) / len(prs))}
except Exception as e:
    R["prs"] = {"error": str(e)}

# 6. Ritual cost: manual commands an agent issues (static count of documented steps)
R["ritual_commands"] = {
    "claim": {"steps": ["ops/work-status", "gh issue create/view", "gh project item-add", "gh project field-list (status ids)",
                        "gh project item-edit In Progress", "git worktree add -b", "git commit --allow-empty", "git push -u",
                        "gh pr create --draft", "gh issue view (body)", "gh issue edit (Live State)"],
              "scripted": os.path.exists("ops/claim")},
    "finish": {"steps": ["gh pr ready", "gh pr checks --watch", "gh pr merge", "gh run list main", "gh run watch",
                         "gh issue view (body)", "gh issue edit (Live State)", "gh project item-edit Done", "git worktree remove",
                         "git branch -d", "kill preview"],
               "scripted": os.path.exists("ops/finish")},
}
# Scripted claim still needs the preflight and the issue lookup or creation before ops/claim.
R["ritual_commands"]["claim"]["agent_commands"] = 3 if R["ritual_commands"]["claim"]["scripted"] else 11
R["ritual_commands"]["finish"]["agent_commands"] = 1 if R["ritual_commands"]["finish"]["scripted"] else 11

if out:
    json.dump(R, open(out, "w"), indent=2)
print(json.dumps(R, indent=2))
