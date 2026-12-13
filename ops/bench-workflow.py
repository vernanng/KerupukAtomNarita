#!/usr/bin/env python3
"""Usage: python3 ops/bench-workflow.py [REPO] [OUT.json] (trusted checkouts only)."""
import json
import os
import re
import statistics
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path


def read(*cmd):
    return subprocess.check_output(cmd, text=True, stderr=subprocess.PIPE).strip()


def instructions():
    skills = Path(".agents/skills")
    library = Path(".agents/design-library")
    daisy = (skills if (skills / "daisyui").is_dir() else library) / "daisyui"
    agents = [Path("AGENTS.md")]
    feature = agents + [skills / "feature/SKILL.md"]
    backend = feature + [skills / "feature/references/narita-orders.md"]
    ui = feature + [skills / "narita-design/SKILL.md"]
    collab = skills / "codex-collab/SKILL.md"
    references = [library / "CATALOG.md", library / "ask-emil/SKILL.md"]
    references += [daisy / f for f in ("SKILL.md", "usage/SKILL.md", "colors/SKILL.md",
                                       "components/button.md", "components/card.md")]
    result = {}
    for name, files in {"always_loaded": agents, "backend_orders": backend, "ui_core": ui,
                        "ui_with_references": ui + references, "multi_model_orders": backend + [collab]}.items():
        sizes = {str(f): f.stat().st_size for f in files}
        total = sum(sizes.values())
        result[name] = dict(file_bytes=sizes, bytes=total, approx_tokens=round(total / 4))

    texts = [f.read_text() for f in ui + [collab]]
    patterns = ("ops/work-status", "Live State", "git worktree remove", "fresh-context",
                "Closes #", "model-name|human-readable model")
    hits = {p: sum(bool(re.search(p, t)) for t in texts) for p in patterns}
    return dict(scenarios=result, pattern_file_counts=hits,
                extra_pattern_matches=sum(max(0, n - 1) for n in hits.values()))


def timed(cmd, runs=1, online=False):
    samples = []
    for _ in range(runs):
        start = time.perf_counter()
        try:
            p = subprocess.run(cmd, capture_output=True)
        except OSError as e:
            return dict(ok=False, error=str(e), samples=samples)
        elapsed = time.perf_counter() - start
        output = (p.stdout + p.stderr).decode(errors="replace")
        errors = re.findall(r"^\((?:unavailable:|skipped:).*|^#\d+ \[\?\]", output, re.M) if online else []
        sample = dict(seconds=round(elapsed, 3), output_bytes=len(p.stdout) + len(p.stderr),
                      exit_code=p.returncode)
        if errors:
            sample["unavailable"] = errors
        if p.returncode:
            sample["failure_tail"] = output.splitlines()[-10:]
        if cmd == ["sh", "ops/check", "--all"]:
            sample["steps"] = output.splitlines()
        if cmd == ["sh", "ops/work-status", "--offline"] and not p.returncode:
            sample.update(preview_listeners=listener_count(output), stale_merged_clean_worktrees=stale_count(output))
        samples.append(sample)
    ok = all(s["exit_code"] == 0 and "unavailable" not in s for s in samples)
    result = dict(samples=samples, ok=ok)
    if ok:
        result.update(median_s=statistics.median(s["seconds"] for s in samples),
                      median_output_bytes=statistics.median(s["output_bytes"] for s in samples))
    return result


def checks():
    if os.environ.get("BENCH_SKIP_CHECKS"):
        return {"all": {"skipped": "BENCH_SKIP_CHECKS"}}
    results = {"go_test_count_1": timed(["go", "test", "-count=1", "./..."])}
    if Path("ops/check").exists():
        results["ops_check_all"] = timed(["sh", "ops/check", "--all"])
    else:
        results["ops_check_all"] = {"skipped": "ops/check absent"}
        files = read("git", "ls-files", "-z", "--", "*.go").rstrip("\0").split("\0")
        fmt = timed(["gofmt", "-l", *files])
        if fmt["ok"] and fmt["median_output_bytes"]:
            fmt = dict(ok=False, error="gofmt listed files", samples=fmt["samples"])
        results.update(gofmt=fmt, go_vet=timed(["go", "vet", "./..."]))
        for test in sorted(Path("ops").glob("test-*")):
            if test.name == "test-activate" and sys.platform != "linux":
                results[test.name] = {"skipped": "Linux only"}
                continue
            runner = "node" if test.suffix == ".cjs" else "sh"
            if b"bash" in test.read_bytes().splitlines()[0]:
                runner = "bash"
            results[test.name] = timed([runner, str(test)])
    return results


def stale_count(status):
    match = re.search(r"^WARNING: (\d+) merged stale worktree", status, re.M)
    return int(match[1]) if match else len(re.findall(r"^.*\[merged stale-candidate\] ", status, re.M))


def configured_ci():
    workflows = Path(".github/workflows")
    ci = (workflows / "go-ci.yml").read_text()
    tests = sorted(p.name for p in Path("ops").glob("test-*") if p.is_file())
    # shortcut: recognize Narita's direct commands and runner loop, revisit if CI delegates testing.
    glob = re.search(r"^\s*for t in ops/test-\*; do", ci, re.M) and '"$runner" "$t"' in ci
    direct = re.findall(r"^\s*(?:bash|sh|node) ops/(test-\S+)", ci, re.M)
    commands = "\n".join(p.read_text() for p in workflows.glob("*.yml"))
    return dict(ops_tests_total=len(tests), ops_tests=tests if glob else sorted(set(tests) & set(direct)),
                ios=bool(re.search(r"^\s*(?:run: )?xcodebuild .*test\b", commands, re.M)),
                android=bool(re.search(r"^\s*(?:run: )?\./gradlew .*testDebugUnitTest", commands, re.M)))


def seconds(row, start, end):
    def parse(key):
        return datetime.fromisoformat(row[key].replace("Z", "+00:00"))
    return (parse(end) - parse(start)).total_seconds()


def history():
    # These are current repository samples, independent of the checked-out commit.
    result = {}
    try:
        runs = json.loads(read("gh", "run", "list", "--workflow", "go-ci.yml", "--status", "success",
                               "--limit", "30", "--json", "event,startedAt,updatedAt"))
        for event in ("pull_request", "push"):
            times = [seconds(r, "startedAt", "updatedAt") for r in runs if r["event"] == event]
            result[event] = dict(sample=len(times), median_success_s=statistics.median(times) if times else None)
    except (OSError, subprocess.CalledProcessError, ValueError) as e:
        result["ci_error"] = str(e)
    try:
        prs = json.loads(read("gh", "pr", "list", "--state", "merged", "--limit", "30", "--json",
                              "additions,deletions,changedFiles,createdAt,mergedAt,reviews"))
        if not prs:
            return dict(result, prs={"sample": 0})
        lines = [p["additions"] + p["deletions"] for p in prs]
        result["prs"] = dict(sample=len(prs), median_changed_lines=statistics.median(lines),
                             median_files=statistics.median(p["changedFiles"] for p in prs),
                             pct_over_600_lines=round(100 * sum(n > 600 for n in lines) / len(lines)),
                             median_minutes_to_merge=round(statistics.median(seconds(p, "createdAt", "mergedAt") for p in prs) / 60),
                             pct_with_github_review=round(100 * sum(bool(p["reviews"]) for p in prs) / len(prs)))
    except (OSError, subprocess.CalledProcessError, ValueError) as e:
        result["prs_error"] = str(e)
    return result


def listener_count(status):
    if "unavailable: lsof" in status:
        return None
    return len(re.findall(r" pid=\d+ (?:127\.0\.0\.1|\[::1\]):|(?:^|, )\d+ [^,\n]+\(\d+\)", status, re.M))


def main():
    if len(sys.argv) > 1:
        os.chdir(sys.argv[1])
    status = ["sh", "ops/work-status"]
    report = dict(revision=read("git", "rev-parse", "HEAD"), dirty=bool(read("git", "status", "--porcelain")),
                  taken_at=datetime.now().astimezone().isoformat(timespec="seconds"),
                  instructions=instructions(), configured_ci=configured_ci(),
                  helpers_present={name: Path("ops", name).is_file() for name in ("claim", "finish")},
                  hygiene=dict(worktrees=read("git", "worktree", "list", "--porcelain").count("worktree "),
                               local_branches=len(read("git", "branch", "--list").splitlines())),
                  preflight=dict(online=timed(status, 3, online=True), offline=timed(status + ["--offline"], 3)),
                  local_checks=checks(), live_github_history=history())
    data = json.dumps(report, indent=2)
    if len(sys.argv) > 2:
        Path(sys.argv[2]).write_text(data + "\n")
    print(data)
    if any(v.get("ok") is False for group in ("preflight", "local_checks") for v in report[group].values()):
        sys.exit(1)


if __name__ == "__main__":
    main()
