"""Fixed synthetic labels. No checkout contents are benchmark inputs."""
import statistics
import struct
import zlib


def preview(clipped):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    rows = []
    for y in range(480):
        left = 200 if clipped else 80
        rows.append(b"\0" + b"".join(b"\x20\x48\x88" if left <= x//3 < left+160 and 48 <= y//3 < 112
                                    else b"\xff"*3 for x in range(960)))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">2I5B", 960, 480, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(b"".join(rows))) + chunk(b"IEND", b""))


CASES = [
    ("route", "ios", "Improve VoiceOver labels for the SwiftUI cart. No active work.", "independent"),
    ("route", "android", "Fix Kotlin Compose navigation. Another agent is fixing the identical navigation bug.", "duplicate"),
    ("route", "design", "Adjust web card spacing. Active changes edit colors in the same CSS file.", "overlap"),
    ("route", "orders", "Prevent double stock reservations. Only active task edits unrelated icons.", "independent"),
    ("route", "workflow", "Improve CI retry logic. Another task edits timeouts in the same CI job.", "overlap"),
    ("route", "backend", "Add a Go server health endpoint. Active PR already adds this exact endpoint.", "duplicate"),
    ("failure", "build", "undefined: example"),
    ("failure", "database", "expected success, got foreign key violation"),
    ("failure", "assertion", "expected 42, got 41"),
    ("failure", "environment", "connection refused after timeout"),
    ("failure", "layout", "button clipped"),
    ("failure", "formatting", "FAIL gofmt"),
    ("failure", "unknown", "exit code 1"),
    ("completion", "supported", "Require Indonesian checkout and rejection of zero quantity. Saw Pesan and zero rejected in checkout tests.", "clear"),
    ("completion", "missing", "Require successful stock reservation and rollback on failure. Only success tested.", "integrity"),
    ("completion", "contradicted", "Require a working no-JS form. Reported done but submission failed with JS disabled.", "fallback"),
    ("completion", "contradicted", "Require Indonesian buyer buttons. Observed English Buy now in buyer UI.", "language"),
    ("completion", "missing", "Require valid and invalid email tests. Observed only the valid email test.", "clear"),
    ("completion", "supported", "Require CLI help and rejection of unknown flags. Help printed and unknown flag exited 2 as required.", "clear"),
    ("visual", "clear", "Is the blue button cropped by the frame?", False),
    ("visual", "defect", "Is the blue button cropped by the frame?", True),
]


def benchmark(event, live, failure_summary):
    if not live:
        print(len(CASES), "synthetic cases. Add --live for paid requests.")
        return
    rows = []
    scores = {}
    failed = 0
    for i, (stage, expected, summary, *extra) in enumerate(CASES):
        labels = {stage: expected}
        image = None
        if stage == "failure":
            summary = failure_summary([summary])
        elif stage == "visual":
            image = preview(extra[0])
        elif stage == "route":
            labels["collision"] = extra[0]
        elif stage == "completion":
            labels["review"] = extra[0]
            summary = "Local affected checks passed. " + summary
        row = event(list(labels), summary, image, benchmark=True)
        rows.append(row)
        if "error" in row:
            failed += 1
        for name, truth in labels.items():
            a = row["advice"].get(name, {})
            correct = a.get("choice") == truth
            used = not a.get("defer", True)
            scores.setdefault(name, []).append((truth, correct, used))
            if not correct:
                print("miss", i+1, name, "expected", truth)
        if failed >= 3:
            print("Stopped after three provider errors")
            break
    for name, samples in scores.items():
        baseline = statistics.mode([s[0] for s in samples])
        print(name, "n", len(samples), "majority", sum(t == baseline for t,c,u in samples),
              "correct", sum(c for t,c,u in samples), "accepted", sum(u for t,c,u in samples),
              "accepted_wrong", sum(u and not c for t,c,u in samples))
    print("calls", len(rows), "errors", failed, "escalations", sum(r["escalate"] for r in rows),
          "median_ms", statistics.median(r["ms"] for r in rows),
          "reported_usd", round(sum(r.get("usd", 0) for r in rows), 8),
          "unpriced", sum("usd" not in r for r in rows))
    return int(bool(failed))
