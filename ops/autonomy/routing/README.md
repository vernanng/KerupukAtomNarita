# Offline routing replay

Run `sh ops/test-autonomy-routing` with Python 3.10+ from the repository root.
For the additional SQLite test set `PYTHONPATH` to the colon-separated checkout
roots of drafts #596 and #597 (including the #581 journal) and append
`--integration`. These namespaces can also live in the same checkout.

Use one Router per serial fixture run. Supply a #585 Budget and a scripted
callable accepting a model name and JSON string. The callable returns #534
choice and confidence pairs under `answers`. No provider client is included.
Use a separate disposable journal. Successful advice records bare review,
never review_passed. Configure allowlist keys ("fake", alias, "review")
using MODELS input and output rates multiplied by one million, cached rate zero.
The fake meters serialized bytes divided by four rounded up per message,
truncating output at 256 tokens and rejecting oversized replies. Simulated
errors consume input only. Never use these prices or estimates to admit real work.

Pass decide a #582 Packet and #581 Event with the same head. Bind the issue
and PR to one task ID. Set trusted=True only after independent provenance and
sanitization checks. Supply approved collision and completion labels when
applicable, using unknown for ambiguity. Set sensitive=True for known risks.
Keyword detection adds conservative review hints. Policy selects approved
fixture candidates Luna or Terra for routine work and Sol or Astra for review.
Configure jev and strong independently and bump prompt or version on changes.
Candidates are suggestions only. Always run checks and independent review.
No result grants worker access, clears a collision or authorizes a merge.

The in-memory cache stores decisions by digest. A failed attempt is deduplicated
until an explicit retry with a new attempt, event ID and sequence. Give each
new reservation its own identity. Reuse the original identity on redelivery
after restart so Budget can refuse duplicate dispatch. Inspect Router.log
for requested, skipped, cached, failed and useful entries. Useful means a
validated complete batch. Judge correctness separately against fixture labels.

## Scripted benchmark

Each mode sees the same 13 tasks twice (issue and PR). Twelve are trusted.
Accuracy counts the exact next action, candidate and all advice labels or correct refusal
of the untrusted task. Abstentions count as misses. Calls saved per verified
task divide the difference from twelve calls by exact matches, including refusal.

| Mode | Correct | Calls | Estimated tokens | Estimated USD micros | Unresolved | Failed calls | Saved/verified |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Strong only | 11/13 | 12 | 800 | 8256 | 2 | 2 | 0 |
| Deterministic | 8/13 | 0 | 0 | 0 | 5 | 0 | 1.500 |
| Hybrid JEV | 11/13 | 5 | 292 | 367 | 2 | 2 | 0.636 |

One low-confidence reply and one timeout require inspection in both scripted
model runs. This measures controller behavior under supplied responses.
It cannot predict provider accuracy, actual prices or production savings.
