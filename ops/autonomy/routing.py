"""Offline advisory routing for approved Packet v1 fixtures. No worker dispatch."""
from dataclasses import dataclass, replace
from hashlib import sha256
import json
import re

# Configurable scenario names, ledger aliases and synthetic input/output USD micros per token.
MODELS = {"Luna": ("fixture-a", 1, 2), "Terra": ("fixture-b", 2, 4),
          "Sol": ("fixture-c", 4, 8), "Astra": ("fixture-d", 8, 16)}
CHOICES = {
    "route": ("workflow", "design", "backend", "orders"),
    "failure": ("build", "assertion", "database", "environment", "layout", "formatting"),
    "collision": ("independent", "duplicate", "overlap"),
    "completion": ("supported", "missing", "contradicted"),
}
FAILURES = {
    "database": r"sqlite|no such table|constraint failed",
    "build": r"undefined:|cannot compile|syntaxerror",
    "assertion": r"assertionerror|expected .* got",
    "environment": r"timed? ?out|permission denied|connection refused",
    "formatting": r"gofmt|lint error",
    "layout": r"visual mismatch|clipped text",
}
SENSITIVE = re.compile(r"stock|inventory|money|price|amount|payment|checkout|order|refund|"
                       r"tax|ledger|balance|migrat|schema|doku|xendit|harga|stok|bayar|saldo|\bdb/", re.I)


@dataclass(frozen=True)
class Policy:
    worker: str = "Terra"
    reviewer: str = "Astra"
    jev: str = "Luna"
    strong: str = "Astra"
    threshold: float = .80
    prompt: str = "v1"
    version: str = "v1"

    def __post_init__(self):
        if not (type(self.threshold) in (float, int) and 0 < self.threshold <= 1 and self.jev in MODELS and self.strong in MODELS
                and self.worker in ("Luna", "Terra") and self.reviewer in ("Sol", "Astra")):
            raise ValueError("invalid routing policy")


def encode(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":"))


def tokens(text):
    return (len(text.encode()) + 3) // 4


def signals(data, collision, completion):
    paths = data["allowed_paths"]
    areas = {{"ops": "workflow", "web": "design", "internal": "backend", "db": "backend"}
             .get(p.split("/")[0], "unknown") for p in paths}
    sensitive = bool(SENSITIVE.search(encode(data)))
    facts = {"route": tuple(sorted(areas))}
    if data["last_failure"]:
        facts["failure"] = tuple(k for k, pattern in FAILURES.items()
                                 if re.search(pattern, data["last_failure"], re.I)) or ("unknown",)
    for key, value in (("collision", collision), ("completion", completion)):
        if value is not None:
            if value not in (*CHOICES[key], "unknown"):
                raise ValueError("expected normalized evidence")
            facts[key] = (value,)
    return facts, sensitive


def validate(reply, questions, threshold):
    answers = reply["answers"]
    if not isinstance(answers, dict) or answers.keys() != questions.keys():
        raise ValueError
    result = {}
    for key, answer in answers.items():
        choice, score = answer["choice"], answer["confidence"]
        if type(score) not in (float, int) or not 0 <= score <= 1:
            raise ValueError
        if choice == "unknown" or score < threshold:
            return {}, "uncertain"
        if choice not in CHOICES[key]:
            raise ValueError
        result[key] = choice
    return result, ""


class Router:
    def __init__(self, budget, fixture):
        self.budget = budget
        self.fixture = fixture
        self.cache = {}
        self.log = []

    def decide(self, packet, event, *, trusted=False, mode="hybrid", policy=Policy(),
               collision=None, completion=None, sensitive=False):
        def inspect(reason):
            self.log.append(("skipped", reason))
            return dict(next="inspect", reason=reason)

        if trusted is not True or packet.action != "within target":
            return inspect("unapproved")
        data = json.loads(packet.text)
        if data["version"] != 1 or data["head"] != event.revision:
            return inspect("stale")
        facts, risk = signals(data, collision, completion)
        risk = risk or sensitive or data["role"] == "reviewer"
        local = {k: v[0] for k, v in facts.items() if len(v) == 1 and v[0] != "unknown"}
        if mode not in ("hybrid", "strong", "deterministic"):
            raise ValueError("unknown mode")
        safeguards = local.copy()
        if mode == "strong":
            local = {}
        pending = {k: CHOICES[k] + ("unknown",) for k in facts if k not in local}
        if not pending:
            self.log.append(("skipped", "resolved"))
        elif mode == "deterministic":
            return inspect("unresolved")
        else:
            model = policy.strong if mode == "strong" else policy.jev
            # Expose only predefined labels, even for trusted fixtures.
            hints = [word for word in ("style", "template", "delivery", "workflow", "database")
                     if word in data["objective"].lower()]
            payload = encode(dict(questions=pending, evidence=facts, sensitive=bool(risk), hints=hints))
            key = sha256(encode([event.task_id, event.revision, payload, policy.prompt,
                                 model, policy.version, policy.threshold]).encode()).hexdigest()
            if key in self.cache or (key, event.attempt) in self.cache:
                self.log.append(("cached", model))
                advice, error = self.cache.get(key) or self.cache[key, event.attempt]
            else:
                advice, error = self.ask(event, model, payload, pending, policy.threshold, key)
                if error != "budget":
                    self.cache[(key, event.attempt) if error else key] = advice, error
            if error:
                return dict(next="inspect", reason=error)
            local.update(advice)
        blocked = (local.get("collision", "independent") != "independent" or
                   local.get("completion", "supported") != "supported" or "failure" in local)
        blocked |= (safeguards.get("collision", "independent") != "independent" or
                    safeguards.get("completion", "supported") != "supported")
        review = risk or local["route"] == "orders"
        return dict(next="inspect" if blocked else "check", advice=local,
                    candidate=policy.reviewer if review else policy.worker)

    def ask(self, event, model, payload, questions, threshold, key):
        alias, price_in, price_out = MODELS[model]
        request = replace(event, stage="review", model=alias, evidence_sha256=key,
                          input_tokens=tokens(payload), output_tokens=256,
                          cached_tokens=0, charge_usd_micros=None)
        grant = self.budget.reserve("fake", request)
        if grant.allowed is not True:
            self.log.append(("skipped", grant.reason))
            return {}, "budget"
        if grant.reserved < request.input_tokens * price_in + request.output_tokens * price_out:
            self.budget.complete(replace(request, stage="review_failed", input_tokens=0,
                                         output_tokens=0, charge_usd_micros=0))
            self.log.append(("skipped", "underfunded"))
            return {}, "budget"
        self.log.append(("requested", model))
        output = 0
        try:
            reply = self.fixture(model, payload)
            size = tokens(encode(reply))
            output = min(size, request.output_tokens)
            if size > request.output_tokens:
                raise ValueError
            answers, error = validate(reply, questions, threshold)
        except TimeoutError:
            answers, error = {}, "timeout"
        except PermissionError:
            answers, error = {}, "missing-key"
        except OSError:
            answers, error = {}, "unavailable"
        except (TypeError, KeyError, ValueError):
            answers, error = {}, "invalid"
        # No attributable usage on an interrupted call. Keep the entire
        # reservation until independently reconciled.
        if error in ("timeout", "unavailable"):
            self.log.append(("failed", error))
            return {}, error
        settlement = replace(request, stage="review_failed" if error else "review",
                             output_tokens=output,
                             charge_usd_micros=request.input_tokens * price_in + output * price_out)
        if self.budget.complete(settlement) is not True:
            answers, error = {}, "settlement"
        self.log.append(("failed", error) if error else ("useful", model))
        return answers, error
