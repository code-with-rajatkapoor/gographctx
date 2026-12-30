# Reddit — GoGraphCtx Community Posts

> Community & Branding track (#88). Pre-written posts for r/golang, r/ProgrammingLanguages, r/ChatGPTCoding, r/LocalLLaMA, and r/explainlikeimfive. Each post includes a **live link tracker** so you can update the current discussion URL as threads age.

**Before posting:** follow each subreddit's rules, disclose your affiliation (author/maintainer), and engage genuinely. Never spam the same post across many subs in one hour — space it out and respond to comments.

---

## Tracker (update the `url` column when threads move)

| Subreddit              | Post title                                                                                 | Live URL           | Status  |
| ---------------------- | ------------------------------------------------------------------------------------------ | ------------------ | ------- |
| r/golang               | GoGraphCtx: single-binary code graph indexer + MCP server for AI agents (zero external DB) | _(add thread URL)_ | Planned |
| r/ChatGPTCoding        | Give Claude Code an accurate call graph — 13 MCP tools in a 15.8 MB binary                 | _(add thread URL)_ | Planned |
| r/LocalLLaMA           | MCP server that gives AI coding agents a real call graph (not grep)                        | _(add thread URL)_ | Planned |
| r/ProgrammingLanguages | Why I built a confidence-aware code graph indexer in pure Go                               | _(add thread URL)_ | Planned |
| r/explainlikeimfive    | ELI5: what is a "call graph" and why do AI agents need one?                                | _(add thread URL)_ | Planned |

---

## Post 1 — r/golang

**Title:** GoGraphCtx: a single-binary code graph indexer + MCP server for AI agents (zero external DB, pure Go)

**Body:**

Hi Go community,

I built **GoGraphCtx** because AI coding agents (Claude Code, Cursor, Copilot, Cline) keep hitting the same wall: they `grep` and `glob` and guess at cross-file call chains, then silently edit the wrong `Service.run` instead of the real one.

GoGraphCtx is a single static Go binary (CGO_ENABLED=0) that:

- Builds an actual **call graph** from Go/Python/TS/JS/Rust/Java ASTs (pure Go, embedded parsers — no Python/Neo4j/Docker).
- Tags every edge with an **8-tier confidence model** (verified calls vs. `LIKELY_CALLS` vs. explicit unresolved hints) so it never misrepresents a guess as a fact.
- Exposes **13 MCP tools** (`find_symbol`, `get_callers`, `get_impact`, `trace_path`, …) with strict token budgets (default 4000) and binary-search shrinking.
- Watches your repo incrementally (~23 ms per changed file) and serves live.

Measured on a Flask-scale repo: ~533 ms index, ~51 MB RSS. On a 1000-file Go monorepo: ~1.4 s, 117 MB RSS. The binary is ~15.8 MB stripped.

Why "zero external DB"? Many code-graph tools need Neo4j/FalkorDB or ~90 pip deps. This keeps it one binary you can drop into any agent setup:

```
claude mcp add gographctx -- gographctx watch /abs/path/to/repo
```

Repo (MIT): https://github.com/roshankumar0036singh/gographctx

I'm in SWoC2027 and would love feedback — especially on the confidence tiers and the MCP tool set. What would make this genuinely useful for your agent workflow?

---

## Post 2 — r/ChatGPTCoding

**Title:** Give Claude Code an accurate call graph — 13 focused MCP tools in one 15.8 MB binary

**Body:**

Curious how other folks stop their AI agent from "just searching" when it needs to understand a codebase?

I wrote **GoGraphCtx**, an MCP server that indexes a repo into a real code graph (callers/callees, blast radius, hierarchy, dead code, circular imports) and exposes 13 purpose-built tools instead of 30–50 noisy overlapping ones. The key design choice: every edge carries an explicit confidence level, so the agent knows what's verified vs. likely vs. unresolved — no more silent wrong guesses.

- ~533 ms to index a Flask-scale repo; incremental re-index ~23 ms.
- Works with Claude Code, Cursor, Windsurf, VS Code Copilot, Cline.
- No Neo4j, no Docker, no Python runtime — one static Go binary.

MCP config example:

```json
{
  "mcpServers": {
    "gographctx": { "command": "gographctx", "args": ["watch", "/abs/path"] }
  }
}
```

Would love to hear how you currently give agents repo context. Repo: https://github.com/roshankumar0036singh/gographctx

---

## Post 3 — r/LocalLLaMA

**Title:** MCP server that gives local AI coding agents a real call graph (not grep) — pure Go, no DB

**Body:**

Local models benefit _even more_ from precise context because their context windows are tighter. **GoGraphCtx** is a zero-dependency MCP server that hands an agent a token-budgeted call graph: `get_impact` for blast radius, `find_dead_code`, `trace_path`, `file_outline`, etc. Every tool has a default 4000-token budget with binary-search shrinking, so you're not flooding the model.

Built in pure Go with embedded tree-sitter parsers (Go/Python/TS/JS/Rust/Java), persisted to a zstd-compressed snapshot + WAL. ~15.8 MB static binary, runs with `CGO_ENABLED=0`.

If you're running coding agents locally and fighting context limits, this might help. Feedback very welcome: https://github.com/roshankumar0036singh/gographctx

---

## Post 4 — r/ProgrammingLanguages

**Title:** Why I built a confidence-aware code graph indexer in pure Go (and the tradeoffs)

**Body:**

Long post about design philosophy:

1. **Accuracy vs. recall** — most heuristic graph tools emit fallback guesses as verified edges (~61% of edges in a comparison). I chose high precision + explicit uncertainty disclosure over aggressive guessing.
2. **8-tier confidence** — from `certain` structural edges down to `unresolved_hints`, so consumers can decide how much to trust a path.
3. **Zero infra** — one binary, in-memory graph, snapshot + WAL. No Cypher server.
4. **Multi-language** — Go/Python/TS/JS/Rust/Java via embedded parsers.

Comparison vs. CodeGraphContext/SCIP/ctags/ast-grep/Serena/ripgrep is in `docs/benchmarks.md`. Curious how others balance precision vs. recall in code intelligence — especially for dynamic languages where "is this a call?" is genuinely ambiguous.

Repo: https://github.com/roshankumar0036singh/gographctx

---

## Post 5 — r/explainlikeimfive

**Title:** ELI5: what is a "call graph," and why would an AI agent need one?

**Body:**

Imagine a big codebase as a giant spider web. When function A calls function B, there's a thread between them. A **call graph** is just a map of all those threads.

An AI coding agent editing the code has a problem: it can't see the whole web, so it might change B and not realize 50 places call B. A tool that shows you "everything that calls B" (blast radius) is like giving the agent a map of the web.

**GoGraphCtx** builds that map (for Go, Python, TS, JS, Rust, Java) in one fast binary and shows it to the agent over a standard "MCP" channel. It also labels how confident it is in each connection, so the agent knows when it's guessing.

No database, no Docker — just one file. Repo (MIT): https://github.com/roshankumar0036singh/gographctx

---

## Etiquette & Safety

- Disclose affiliation ("I'm the author") — required by most subreddits.
- No hard links in comments where subs restrict them; put the repo link in the post body or a comment.
- Answer questions; don't defend defensively. If there's a bug, treat it as a gift.
- Respect rate limits: one post per sub per day, space subs out.
- Follow SWoC2027 community channels for updates.
