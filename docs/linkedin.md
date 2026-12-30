# LinkedIn — GoGraphCtx Community & Branding

> Community & Branding track (#88). Professional LinkedIn posts plus a **live link tracker** for updated profile/company/hook-post URLs.

**Before posting:** keep it professional, disclose where appropriate, and engage in comments. LinkedIn favors genuine value over promo links in the body — put the repo link in the first comment if the reach algorithm penalizes outbound links.

---

## Tracker (update `url` as you publish)

| Channel                        | Post / angle                                     | Live URL            | Status  |
| ------------------------------ | ------------------------------------------------ | ------------------- | ------- |
| LinkedIn feed                  | "Give your AI agent a call graph, not grep"      | _(add post URL)_    | Planned |
| LinkedIn article               | Why confidence tiers matter in code intelligence | _(add article URL)_ | Planned |
| LinkedIn comment on tech posts | Insight on MCP tool design (13 focused tools)    | _(n/a — engage)_    | Ongoing |

---

## Post A — Feed (short, hook-first)

Most AI coding agents still don't know how their code is _connected_.

They `grep` for a name, hope it's the right one, and sometimes refactor the wrong `Service.run`.

I built **GoGraphCtx** — a single-binary, zero-dependency code graph indexer + MCP server — so agents get an actual call graph, blast-radius analysis, and confidence-tagged edges instead of guesswork.

- 13 focused MCP tools (`get_impact`, `get_callers`, `trace_path`, `find_dead_code`…)
- 8-tier confidence model: verified calls vs. `LIKELY_CALLS` vs. unresolved — never a silent guess
- ~533 ms to index a Flask-scale repo; one ~15.8 MB static Go binary; no Neo4j/Docker/Python
- Works with Claude Code, Cursor, Windsurf, Copilot, Cline

Repo (MIT, SWoC2027): https://github.com/roshankumar0036singh/gographctx

Curious how teams give their agents precise repo context today. 👇

---

## Post B — Article outline (expand if you publish a full article)

**Title:** Confidence, not coverage: building code intelligence that doesn't lie to AI agents

**Outline:**

1. The problem: heuristic tools present guesses as facts (~61% of edges in a common comparison).
2. Design principle: every edge carries an explicit confidence tier.
3. Zero-infra architecture: in-memory graph + zstd snapshot + CRC32C WAL, one static binary.
4. MCP tool design: 13 focused tools, 4000-token default budget, binary-search shrinking.
5. Benchmarks: Flask-scale ~533 ms / 51 MB; Go-1k ~1.4 s / ~117 MB (see `docs/benchmarks.md`).
6. What's next: Python/TS/Rust framework idioms, workspace graph linking (roadmap v0.2).

Repo: https://github.com/roshankumar0036singh/gographctx

---

## Post C — Engineering/team angle (for recruiters & peers)

We're building a code-intelligence layer for AI agents at the intersection of compilers (AST parsing), graph algorithms (BFS blast radius), and developer tooling (MCP). Pure Go, no external DB, reproducible (seeded PRNG, CRC32C WAL). Open to contributors — SWoC2027 has good first issues, starting with docs and CLI polish.

If you work on code intelligence, LLM tooling, or developer infrastructure, I'd love to connect.

---

## Engagement Checklist

- [ ] Disclose affiliation if asked / when relevant
- [ ] Pin a comment with the repo link (LinkedIn often deprioritizes outbound links in body)
- [ ] Respond to comments within 24h (matches the project's "first review within 24h" ethos)
- [ ] Cross-post responsibly to Reddit/other channels per their rules (see `docs/reddit.md`)
- [ ] Link the current issue/PR tracker in the SWoC2027 community thread
