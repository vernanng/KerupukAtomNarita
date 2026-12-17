"""Select native checks and validate the direct dependencies of Narita verification."""
import json
import os
import subprocess
import sys

PLATFORMS = ("android", "ios")


def select(base):
    # Dispatches and initial pushes have no comparison point.
    if not base or base == "0" * 40:
        return set(PLATFORMS)
    # HEAD is the tested merge tree on PRs. Include both sides of moves.
    diff = subprocess.check_output(
        ["git", "diff", "--no-renames", "--name-only", "-z", base, "HEAD"]
    )
    required = set()
    for path in os.fsdecode(diff).split("\0"):
        # These contracts apply to both clients regardless of their directory.
        if path in ("ios/docs/api-contract.md", "docs/order-invariants.md"):
            return set(PLATFORMS)
        if not path or path.startswith(("web/", "docs/")) or path in (
            "README.md", "AGENTS.md", "CONTRIBUTING.md", ".gitignore"
        ):
            continue
        for platform in PLATFORMS:
            if path.startswith(platform + "/") or path == f".github/workflows/{platform}.yml":
                required.add(platform)
                break
        else:
            # Shared backend, verification infrastructure and unknown paths.
            return set(PLATFORMS)
    return required


def verify(jobs):
    for job in ("select", "go-ci"):
        if jobs[job]["result"] != "success":
            raise SystemExit(f"{job} did not succeed")
    for platform in PLATFORMS:
        selected = jobs["select"]["outputs"][platform]
        job = jobs[platform]
        print(f"{platform} selected={selected} result={job['result']}")
        if selected == "false" and job["result"] == "skipped":
            continue
        if selected != "true" or job["result"] != "success" or job["outputs"].get("verified") != "true":
            raise SystemExit(f"Missing or inconsistent verification for {platform}")


if __name__ == "__main__":
    if sys.argv[1] == "select":
        required = select(sys.argv[2])
        for platform in PLATFORMS:
            print(f"{platform}={str(platform in required).lower()}")
    elif sys.argv[1] == "verify":
        verify(json.loads(os.environ["JOBS"]))
    else:
        raise SystemExit("Expected select or verify")
