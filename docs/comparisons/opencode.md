# OpenCode Comparison

**Last reviewed**: 2026-10-29 against anomalyco/opencode@b653a6260 (2026-10-29, branch `dev`).

**GitHub:** github.com/anomalyco/opencode (moved from `sst/opencode`; the old name redirects). The default branch is `dev`.
**Status:** Very active; v2.2.2 released 2026-10-29. OpenCode 2 replaced the original code base: the old `packages/opencode` was deleted on 2026-07-21.
**Language:** TypeScript on Bun, built with Turbo, written on Effect 4.
**Focus:** Open-source, provider-agnostic coding agent with a client/server split: terminal UI first, plus a desktop app and web.

## Architecture Overview

OpenCode 2 is a monorepo of about 37 packages. The engine is `packages/core`; `packages/server` serves it over HTTP; `packages/cli` ships the `opencode` binary; the terminal UI, desktop app and web are clients.

```
┌─ Clients ───────────────────────────────────────────┐
│  TUI (tui, session-ui) | Desktop (Electron) | Web   │
│  SDK (sdk, client) | plugins (plugin, gui-plugins)  │
└─────────────────┼───────────────────────────────────┘
                  │  HTTP API (server, protocol)
┌─ Core ──────────┼───────────────────────────────────┐
│  agent | session (compaction, subagents, revert)    │
│  provider | tool | mcp | permission | plugin | skill│
│  snapshot | worktree | pty | schedule | bus         │
└─────────────────────────────────────────────────────┘
```

### Main packages

| Package | Purpose |
|---------|---------|
| `core` | Engine: agents, sessions, providers, tools, MCP, permissions, snapshots |
| `server` | HTTP server around the core |
| `cli` | `opencode` binary (`@opencode/cli`) |
| `tui`, `session-ui` | Terminal interface |
| `desktop` | Electron desktop app (beta) |
| `web`, `app`, `ui` | Web interface and shared components |
| `sdk`, `client`, `protocol` | Programmatic access |
| `plugin`, `plugins`, `gui-plugins`, `plugin-browser` | Plugin system and bundled plugins |
| `console`, `identity` | Hosted console and accounts |

The Slack, enterprise and `desktop-electron` packages this file once listed no longer exist under those names.

## Agent System

**Built-in agents** (README, `packages/core/src/agent.ts`):
- **build** — default, full-access development agent.
- **plan** — read-only: denies file edits and asks before running shell commands.
- **general** — subagent for searches and multi-step tasks, called with `@general`.

Tab switches between primary agents. Subagents run as background jobs that report back when done (`session/subagent-job.ts`, `session/subagent-completion.ts`, `tool/plugin/subagent.ts`).

## Provider System

- Provider-agnostic through the AI SDK and the models.dev catalog (`core/src/models-dev.ts`); Anthropic, OpenAI, Google, GitHub Copilot, local models and more.
- OAuth sign-in for providers that support it (`core/src/oauth`).
- "OpenCode Zen" offers hosted model access for pay.

**Comparison to inber:** inber is no longer Anthropic-only. It has a second turn loop for OpenAI-compatible endpoints (`engine/turn_openai.go`) and can send OpenAI requests through a ChatGPT subscription (`agent/codex_subscription.go`). It has no model catalog of its own; models and prices come from model-store.

## Tools and Extensions

- **Built-in tools** are plugins in `core/src/tool/plugin/`: read, write, edit, patch, grep, glob, shell, webfetch, websearch, todo, question, skill, subagent, schedule, image-generate, mcp-resource.
- **MCP** client in `core/src/mcp`, including MCP resources.
- **Plugins** register tools through the same path as built-ins (`core/src/tool/AGENTS.md`).
- **Skills** (`core/src/skill.ts`) load instructions on demand.

**Comparison to inber:** inber's tools come from the tool-store library (`engine/engine_new.go`). It has an MCP stdio client in `tools/mcp/`, and llm-bridge sessions now run their MCP servers through it (`server/session_mcp.go`, since inber@6a35f29); it starts stdio servers only.

## Development Integration

- **Worktrees** for parallel work (`core/src/worktree`).
- **Snapshots and revert** (`core/src/snapshot.ts`, `session/revert.ts`).
- **Persistent PTY** for shell sessions.
- **LSP: dropped in OpenCode 2.** The v1 code base had a built-in LSP client; the v2 core has none, and `tool/plugin/edit.ts` carries `TODO: Add LSP notification and diagnostics after LSP runtime exists`.

**Comparison to inber:** inber creates worktree workspaces for spawned agents through the forge library (`server/forge_iface.go`). It has no workspace snapshots (`checkpoint/checkpoint.go` returns `ErrNotImplemented`) and no LSP client.

## Session & State

- Sessions persist in SQLite (Drizzle) with history, compaction (`session/compaction.ts`), revert, move and transfer.
- Session sharing was a v1 feature; a search of the v2 core finds no share code, so it may now live only in the hosted console. Not confirmed.

**Comparison to inber:** inber's sessions persist in SQLite too (`server/store.go`) and can be resumed, forked, interrupted and compacted through `server/api_bridge.go`.

## Permission Model

- `core/src/permission`: structured rules per action and resource, with remembered grants (see the 2026-06-02 entry below on PermissionV2).
- Agent-level defaults (build: full access; plan: read-only).

**Comparison to inber:** inber's `guard` has three modes, `observe`, `assist` and `autonomous` (`guard/mode.go`), checked on every call (`engine/build_hooks.go`). `assist` refuses calls that need approval because no approver exists. There are no per-resource rules.

## Infrastructure

- **Effect 4** for structured concurrency and typed errors throughout the core.
- **Event bus** inside the process (`core/src/bus.ts`).
- **SST** for the hosted parts.

## What Inber Should Note

### 1. Snapshot and Revert
OpenCode can roll back an agent's file changes per message. inber has only git auto-commits after each write (`engine/workflow_hooks.go`).

### 2. Multi-Frontend Architecture
TUI, desktop, web and SDK all go through one HTTP server. inber has the same shape (HTTP API, llm-bridge routes, NATS bus) without its own UI.

### 3. Plugin and MCP Side by Side
Plugins for in-process tools, MCP for outside ones, both through one registry.

### 4. LSP, reconsidered
This file once rated LSP as OpenCode's main advantage. OpenCode dropped it in the v2 rewrite, which lowers the case for inber building one first.

## Where inber differs

### Memory
inber keeps memory across sessions in memory-store, extracts it from each exchange in the background (`conversation/extract.go`), and moves large blocks out of the conversation behind `memory_expand` pointers (`conversation/stash.go`). OpenCode keeps instructions and session history but has no long-term memory store.

### Agents
inber runs several named agents defined in agent-store, each with its own prompt, tools and limits, and they spawn each other (`server/spawn.go`). OpenCode has build, plan and general plus user-defined agents.

### Runtime
One Go binary (`cmd/inber-server`) with no runtime to install; OpenCode needs Bun or its packaged binary.

### Egress redaction
inber strips known secrets from every request body before it leaves the process (`redact/`).

## Recommended Adoptions for Inber

1. **Snapshot/revert** for agent file changes — highest value.
2. ~~**Wire the MCP client** already in `tools/mcp/`.~~ Done for llm-bridge sessions (inber@6a35f29); stdio servers only.
3. **Per-resource permission rules** with remembered grants.

---

## Harness-watch — 2026-05-09: `scout` agent + `@reference` external sources

[PR 24149](https://github.com/sst/opencode/pull/24149) (merged 2026-05-08) adds a built-in `scout` subagent dedicated to **research over external repos**, distinct from the existing `general` subagent that operates on the working tree. Two design pieces worth noting:

- **Named external references.** Config lets users register git repos or local dirs as first-class `@<name>` references. The scout agent receives those names as targets; opencode handles cloning into a managed cache, exposing them via two new managed tools `repo_clone` and `repo_overview`. The agent never sees a clone URL or a path — only the alias.
- **Research-only tool surface.** Scout's tool list is read/search/overview only; it cannot write to the working tree or shell out beyond the managed clone cache. The contract is "go look at this thing and report back" — the parent gets the report, not the side effects of the look-around.

**What inber should consider:** Two of inber's existing subagents (notably the documentation-researcher and the upstream-comparison agents implied by harness-watch itself) are already in scout's shape conceptually — research-only with bounded read surface — but they currently use the same Read/Grep/Bash trio as executor agents and manage their own cwd. The opencode pattern argues for a **named-reference layer** between the user and the subagent: instead of agents chasing paths, the harness owns a registry of "places to look" with managed clone/cache and a stable alias the model can reason about. For inber, the natural home is `forge` (which already manages worktree slots) extended with a read-only "external repo" slot type — and a `research` tool category that's allowlisted to those slots only. Worth a sketch in `docs/multi-agent-design.md`, paired with the SWE-Edit viewer/editor decomposition (2604.26102) which is the same "isolated read-only context" pattern from a different angle.

[PR 24712](https://github.com/sst/opencode/pull/24712) (merged 2026-05-08) is a separate but related move: opencode replaces its dependency on Vercel's AI SDK with an in-house Effect-based `packages/llm` covering 10+ providers, with a recorded-cassette test harness (`http-recorder`) that replays HTTP traffic against typed schemas. The cassette pattern is the borrowable bit — inber's provider bridges (`llm-bridge-anthropic`, `llm-bridge-openai`, `llm-bridge-google`) are integration-tested against live APIs today; a recorded-cassette layer would let the bridge tests run hermetically in CI without losing the wire-format coverage.

## Harness-watch — 2026-05-11: cache-policy auto-placement is the new default

> **[Verified 2026-08-02 — SPENT. Do not act on the BP3 prescription; doing exactly what it says
> would have been a regression.]**
> The file it cites, `engine/build_prompts.go`, **does not exist**. By the time anyone acted on
> this, BP3 no longer sat on the second-to-last message — the frozen/staging design had moved it
> to the frozen boundary. Retargeting it to the latest user message would have traded a good
> long-lived breakpoint for a good intra-turn one. The answer taken instead was to spend the
> fourth `cache_control` block and place **two** history breakpoints, frozen boundary + turn
> anchor: `agent/agent.go` `HistoryCacheBreakpointIndices`, shipped 2026-07-31. Measured A/B in
> `agent/cache_prefix_measure_test.go` (49,231 → 21,168 full-price message tokens over one turn).
> Full write-up: `docs/cache-optimization.md`, "2026-07-31 — the turn anchor".
> The **breakpoint-cap** half of this entry is the part still worth reading, and it is now the
> live constraint: inber spends all four blocks (1 tools + 1 system + 2 history) and has **no
> runtime counter**. A fifth marker anywhere is a 400 on every request. As of 2026-08-02 that is
> pinned by tests only — `agent/turn_anchor_run_test.go`, which now counts all three surfaces
> instead of hardcoding two of them. The "always cache" default flip is still open.

A three-PR sequence in opencode's new in-house `packages/llm` lands a declarative cache policy and flips its default from `none` to `auto`:

- [PR 26779](https://github.com/sst/opencode/pull/26779) (merged 2026-05-11) adds a shared **breakpoint cap** across tools/system/messages — Anthropic and Bedrock-Claude both reject >4 cache markers, so the budget is allocated by priority `tools → system → messages` and the 5th+ marker is silently dropped (with a warning). Adds `CacheHint` support on `ToolDefinition` and `ToolResultPart`, and a `ttlBucket` helper that maps `ttlSeconds >= 3600` to the provider's "1h" bucket.
- [PR 26786](https://github.com/sst/opencode/pull/26786) (merged 2026-05-11) introduces the auto-placement algorithm: the policy runs once at `LLMClient.compile`, walks the request, and injects markers on **last tool definition**, **last system part**, and **latest user message** (explicitly *not* the latest assistant message). Manual hints are preserved — auto only fills gaps. The named insight: "a single user turn expands into many assistant/tool API calls all sharing that prefix" — caching at the user-message boundary makes every intra-turn API call hit the cached prefix.
- [PR 26798](https://github.com/sst/opencode/pull/26798) (merged 2026-05-11) flips the default from `cache: 'none'` to `cache: 'auto'`. Reasoning quoted in the PR: "Anthropic 5-minute cache write = 1.25× base, read = 0.1× — single reuse within 5 min already beats no-cache." On providers that cache server-side (OpenAI, Gemini), `auto` is a no-op, so the default is universally safe.

**What inber should consider:** Inber's `engine/build_prompts.go` puts BP3 on the *second-to-last message* (per `docs/cache-optimization.md`). For single-turn-then-stop conversations that's fine, but inber's tool-loop turns make multiple assistant↔tool round-trips per user turn — opencode's user-message anchor is strictly better in that case, since every intra-turn API call shares the prefix up to that user message. Worth a follow-up in `docs/cache-optimization.md` to retarget BP3 from "second-to-last message" to "latest user message" and measure the intra-turn hit rate explicitly. The shared breakpoint cap with priority allocation is also worth porting — inber currently emits 3 fixed BPs but as the system grows (e.g. when 4th-BP for history midpoint is added per the doc's "Future Considerations") a centralized allocator avoids over-marking. Independent of placement: flipping inber's default to *always* cache is the right move per the same cost arithmetic.

## Harness-watch — 2026-06-02: PermissionV2, CoW workspace clones, full-session-diff trap

### 1. PermissionV2 — structured (action, resource) rules with project-scoped remembered grants

[PR 30287](https://github.com/sst/opencode/pull/30287) replaces opencode's legacy
permission storage with a location-scoped (per-project) service whose unit is a
structured Rule of `{action, resource, effect: allow|deny|ask}`. User decisions
persist as normalized **remembered grants** in a SQL table keyed by a unique
`(project_id, action, resource)` index — an approval is scoped to a project, not a
global session, and is listable/addable/removable independently. Legacy wire
schemas are isolated in `PermissionLegacy`; additive `permission.v2.*` SDK events
are exposed. Meaningfully richer than the build/plan agent-level scoping already
in this doc.

**What inber should consider:** restructure the PreToolUse prehook's grant model
from per-session yes/no into a persisted `(project, action, resource) →
{allow|deny|ask}` ruleset table, so "always allow" decisions survive across
sessions and are project-scoped, not global.

### 2. Copy-on-write workspace cloning, distinct from git worktrees

[PR 30117](https://github.com/sst/opencode/pull/30117) adds a standalone Rust
`worktree` crate that creates managed workspace clones via real filesystem
**copy-on-write** (`clonefile` on APFS, `FICLONE`/reflink on Linux btrfs/XFS),
not git worktrees, with a `CowStrategy` that fails loud (`CowUnavailable`) when the
FS lacks reflinks. It tracks clone ancestry (a clone records its source, queryable
via `ancestors`). CoW gives near-instant, space-efficient whole-tree clones
*including untracked files and build artifacts and non-git dirs* — which git
worktrees cannot.

**What inber should consider:** add a CoW clone slot type to forge (reflink via
`FICLONE` on the host FS, fail loud if unsupported) for instant whole-tree agent
sandboxes that capture untracked files and build state, with source-ancestry
recorded per slot — complementing, not replacing, the git-worktree slots.

### 3. Automatic full-session snapshot diffs are an O(history) trap

[PR 30127](https://github.com/sst/opencode/pull/30127) removed automatic
full-session snapshot diffing after a snapshot-heavy session recomputed a
whole-session diff every turn (hundreds of snapshot parts, multi-MB diff). The fix
returns empty session-level diff data while keeping message-scoped turn diffs
(`session.diff({messageID})`) and explicit revert diffs intact. This doc already
flags snapshot/checkpoint adoption as high priority — this is the cautionary
footnote.

**What inber should consider:** if/when forge gets checkpoint/snapshot support,
scope diff computation to the current turn/message only — never recompute a
full-session diff per turn, or diff cost scales with total session history.
(The `run --replay` mode in [PR 30239](https://github.com/sst/opencode/pull/30239)
and editable queued prompts in [PR 30103](https://github.com/sst/opencode/pull/30103)
are minor UX layered on existing recording/queue plumbing inber's log-store
already enables — low priority.)

## Harness-watch — 2026-06-03: `scout` agent removed — walking back the dedicated-subagent + managed-tool design

[PR 30435](https://github.com/sst/opencode/pull/30435) (merged 2026-06-02) **deletes
the `scout` subagent** documented in the 2026-05-09 entry above — along with its
prompt and its managed `repo_clone` / `repo_overview` tools — and replaces it with
"simpler reference guidance using `Read`, `Glob`, and `Grep`." The whole external-
reference feature is now gated behind `OPENCODE_EXPERIMENTAL_REFERENCES`. So within
~three weeks opencode shipped a dedicated research subagent with a bespoke managed-
clone tool surface, then reverted to letting a general agent do reference lookups
with the ordinary read/search trio.

**What inber should consider:** this directly tempers the 2026-05-09 recommendation
to build a scout-shaped named-reference layer in `forge`. The signal: a *dedicated
research subagent + bespoke managed tools* was more machinery than the job needed —
general-purpose read tools pointed at a cloned path did the same work. Before inber
invests in a `research` agent type and a managed external-repo slot, prefer the
cheaper version first: keep one general agent, give it read/grep/glob over a path the
harness clones, and only graduate to a dedicated subagent + alias registry if that
demonstrably falls short. Ship the feature behind an experimental flag, as opencode
did, so walking it back costs nothing.

## Harness-watch — 2026-06-05: versioned "context epochs" + event-sourced admitted→promoted prompt lifecycle; the background-subagent anti-poll prompt

### 1. Context epochs: persist the system context as an immutable baseline + chronological deltas

[PR 30789](https://github.com/sst/opencode/pull/30789) replaces "rebuild the
privileged system context from scratch every turn/restart" with a **Context
Epoch** model: one immutable baseline plus a structured snapshot of context
*sources* (env/date, ambient + upward-project `AGENTS.md`) per epoch, in a new
`session_context_epoch` table. Changed context is admitted as durable
chronological `Message.system(...)` history **only at safe provider-turn
boundaries** (so an update can't split a tool call from its result), baselines
are replaced after model switches or completed compactions, and optimistic-
concurrency + location-fencing stop concurrent session moves from recreating
stale context. It rides on [PR 30785](https://github.com/sst/opencode/pull/30785),
which event-sources prompt admission as two durable facts: `prompt.admitted`
(accepted intent, pending input) and `prompt.promoted` (became model-visible
transcript at a safe runner boundary), separating `evt_*` event identity from
`msg_*` transcript identity.

**What inber should consider:** inber rebuilds its system prefix from
`engine/turn_prompt.go` per turn; this is the opposite discipline — persist the
*exact* context the model saw as an immutable baseline + chronological system-
message deltas keyed by durable message id, mutated only at provider-turn
boundaries. It makes context reproducible across restarts/revivals (kanban
task-completion-loop especially) and removes silent turn-to-turn drift, while
preserving cache locality on the unchanged baseline. The admitted→promoted split
also generalizes the dexto `interaction:blocked` lesson (dexto.md): model
"prompt submitted" and "prompt entered context" as separate durable events so
queued/steered input survives a restart and you can reconstruct exactly when each
prompt became visible.

### 2. The background-subagent completion-notify prompt only works if it bans polling AND orders the agent to end its turn

[PR 30790](https://github.com/sst/opencode/pull/30790) (building on the prompt
consolidation in [PR 30687](https://github.com/sst/opencode/pull/30687)) is a
7-line wording tweak whose lesson is concrete: opencode's background tasks use a
push-notification model ("you will be notified automatically when it finishes"),
but the parent kept **polling background tasks and re-investigating the same
files**. The fix reinforces the synthetic tool output to explicitly *(a)* forbid
polling/asking for status, *(b)* forbid duplicating work "with the same files or
topics it is using", and *(c)* "end your response" / "work on non-overlapping
tasks." "You will be notified automatically" alone was not enough.

**What inber should consider:** this maps onto inber's async-spawning model and
the harness's own push/wake mechanics (you are re-invoked when tracked work
finishes — polling is wasted). When `spawn_agent` runs detached, the synthetic
completion-pending tool result inber returns to the parent should carry the same
three clauses verbatim — *don't poll, don't touch its files/topics, end your
turn* — not just "you'll be notified." Cheap, high-leverage prompt hygiene worth
folding into `docs/async-spawning.md`.

## Harness-watch — 2026-06-06: v2 context-management subsystem — session-scoped prompt-cache key, provider-neutral overflow recovery, centralized tool-output bounding

> **[Verified 2026-08-02 — none of the three is a defect in inber's code; all three are design
> proposals. Filing any of them as a bug would misdescribe it.]**
> (1) and the paired 2026-06-09 gateway-affinity entry are a **two-part infrastructure change**
> (inber sets a header, the gateway hashes on it) — they only pay off together, so neither is a
> one-session fix. (2) overflow-recovery is a real behavioural gap but the retry-once policy and
> what counts as "durable output" are the owner's calls. (3) tool-output bounding overlaps
> `docs/smart-truncation.md` and inber already bounds per-tool; moving the cap to a settle point is
> a refactor with a model-visible blast radius.

A coherent batch landed on the v2 runner after the epoch/prompt-lifecycle work
(06-05 entry), turning context handling into a deliberate subsystem:

- **Session-scoped prompt cache key** ([PR 31036](https://github.com/sst/opencode/pull/31036)).
  The v2 runner now sets the provider `promptCacheKey` to the durable Session ID
  on every turn. Previously unrelated sessions sharing the same system prefix
  routed through the same cache combination; past ~15 req/min they overflowed to
  additional backend machines and lost cache locality. Keying by session keeps
  follow-up/tool-loop reuse while distributing unrelated sessions.
- **Provider-neutral context-overflow recovery** ([PR 31005](https://github.com/sst/opencode/pull/31005)).
  A normalized "context-overflow" classification across OpenAI/Anthropic/Bedrock,
  then: on overflow *before* durable assistant output, force a compaction that
  bypasses the local pressure estimate, rebuild, and retry **exactly once** (a
  second overflow is terminal); assistant persistence is deferred until real text
  or tool activity, so recovery only fires for invisible pre-output. Invariant:
  one logical provider turn gets at most one overflow recovery.
- **Centralized tool-output bounding** ([PR 30999](https://github.com/sst/opencode/pull/30999)).
  A single aggregate cap (2000 lines / 50 KiB UTF-8) applied in `ToolRegistry.settle`
  after tool-specific processing; oversized output spills to uniquely-named files
  in a managed dir (7-day cleanup) with bounded head/tail previews kept inline,
  and oversized structured results are converted to bounded JSON without mutating
  the validated value.

**What inber should consider:** all three are directly applicable.
(1) inber's cache strategy (`docs/cache-optimization.md`) should key the
provider cache by `BridgeSessionID`, not a shared prefix hash — this is the
operational complement to the "Don't Break the Cache" paper (papers/2026-05)
and matters as soon as concurrent autoworker/kanban sessions share a system
prefix. (2) inber treats context overflow as a turn error; a normalized
provider-neutral overflow classifier + *force-compact-and-retry-once* path
(distinct from the periodic pressure-based compaction) would recover the common
"one oversized turn" case without losing the session, with a hard one-retry cap
to avoid loops. (3) tool-output bounding belongs at the registry settle point
(one cap for every tool) with spill-to-file + head/tail preview, rather than
per-tool truncation — this pairs with inber's `smart-truncation.md`.

## Harness-watch — 2026-06-07: a stateful, frecency-ranked search backend behind the *same* grep/glob tool contract

[PR 27802](https://github.com/sst/opencode/pull/27802) swaps the ripgrep backend
of opencode's existing grep/glob tools for `@ff-labs/fff` — a native stateful
file/fuzzy finder with a background scan thread, fs watcher, mmap content index,
and **frecency + query-history DBs**. A ~550-LOC Search service wraps it
(`fileSearch`/`glob`/`directorySearch`/`mixedSearch` + grep with plain|regex|fuzzy
modes, time budget, cursor pagination) with a **full ripgrep fallback** on
unavailable/timeout/error. Crucially it adds **no new agent tools**: the grep/glob
descriptions change by one line each (dropping the "sorted by modification time"
claim), the old per-file `fs.stat` mtime-sort is deleted in favor of fff's
relevance/frecency scores, and `read.ts` now calls `search.open()/trackQuery()` so
**file Reads feed back into future search ranking**.

**What inber should consider:** inber's Grep/Glob are stateless ripgrep shell-outs
ranked only by mtime. Consider a stateful search service behind the *same* tool
contract that (a) ranks by frecency/relevance instead of mtime, (b) closes a
read→rank feedback loop (a file the agent just read should rank higher in the next
search), and (c) keeps a ripgrep fallback when the native index isn't warm — a
backend swap, so the agent-facing tool schema (and its cached prefix) stays stable.

## Harness-watch — 2026-06-09: cache identity has *two* layers — the provider cache key AND the gateway routing-affinity header

[PR 31511](https://github.com/sst/opencode/pull/31511) adds a one-line `X-Session-Id`
header (= the session ID) to every non-opencode provider request, alongside the
existing `x-session-affinity` header. The rationale is the part inber hasn't
documented: enterprise/Anthropic-compatible **proxies that front multiple upstream
accounts** use `X-Session-Id` to pin all requests from a session to the *same
upstream account*, because the cached prompt prefix physically lives on that one
account's KV cache. Without it the gateway load-balances a multi-turn conversation
across accounts and every turn is a cold prefix → cache miss → higher latency+cost.
This is **distinct from the `promptCacheKey` work** (06-06 entry, PR 31036): the
provider cache key decides *which cache entry* a request matches; the routing header
decides *which backend machine/account physically holds that cache*. Both must agree
on the same session identity or you still miss — opencode now sends both.

**What inber should consider:** inber routes provider traffic through its own gateway
layer (llm-gateway / vibeproxy) that can front multiple model-store credentials per
provider. Setting `promptCacheKey = BridgeSessionID` (already recommended on 06-06)
only wins if the gateway *also* pins that session to the same upstream account. Add a
session-affinity header (e.g. `X-Session-Id: <BridgeSessionID>`) on outbound provider
requests **and** have the gateway hash on it for upstream account selection — otherwise
concurrent autoworker/kanban sessions get scattered and the provider-side cache key is
moot. The two changes are a pair, not alternatives; document them together in
`docs/cache-optimization.md`.

## Harness-watch — 2026-06-15: advertise MCP client `roots` so servers scope to the workspace

> **[Verified 2026-08-02 — LATENT, and do not budget a night on it.]**
> `tools/mcp` has **zero non-test importers**; nothing constructs `MCPToolRegistry`. Every MCP
> finding in this file and in `goose.md` bottoms out there, however alarming the prose. Confirm an
> importer exists before treating any of them as live. Fold this into todo `fb0dd7cc` (MCP read
> bounds) whenever that is picked up, rather than filing it separately.

[PR 32230](https://github.com/sst/opencode/pull/32230) has opencode advertise the MCP
client **`roots` capability** and answer `roots/list` with the instance's working
directory as a `file://` URI, registered before connection on both the plain and OAuth
client paths. `listChanged` is deliberately omitted because roots are fixed for an
instance-scoped client. MCP `roots` is the standard channel by which a client tells a
server which filesystem boundaries it's allowed to operate within — without it, a
filesystem/git MCP server has no authoritative notion of "the workspace" and either
guesses or operates unbounded.

**What inber should consider:** inber's tool-store (`reference_tool_store`) wires MCP
servers but, like most harnesses, likely connects without advertising roots. Have the
MCP client layer advertise `roots` and serve `roots/list` with the active session's
workspace dir (one fixed root, no `listChanged`) so filesystem-touching MCP servers
auto-scope to the right project instead of the server's launch cwd — relevant once
autoworker/kanban sessions run concurrent MCP-backed tools in different repos. It's a
small handshake addition with a real blast-radius payoff (servers can't wander outside
the declared root) and composes with the existing per-session permission gating.

## Harness-watch — 2026-06-19: a mid-run prompt must enter history as a *plain* user message — the steering wrapper busts the cache

> **[Verified 2026-08-02 — PARTLY. The wrapper is real; the cache mechanic this entry is built on
> does NOT transfer to inber. A different, live defect was found underneath it and is fixed.]**
> **Real:** inber does wrap. `agent/agent.go:315` appends
> `"\n\n[New message from user while you were working]\n" + text`. It is also **durable** — the
> injection mutates `&e.Messages`, which `engine/lifecycle.go:251-268` marshals to `messages.json`,
> and `session/resume.go:178-187` prefers that snapshot over reconstructing. So the decoration is
> replayed on every later turn and every resume.
>
> ⚠️ **NARROWED 2026-08-12 (harness-watch). "Durable" is true of one artifact and false of the
> other — do not cite this paragraph as blanket durability.** `saveResumableState`
> (`engine/lifecycle.go:258-277`) does write `messages.json` to both the workspace and the session
> log dir, so that half stands. But (a) the cited preference for the snapshot,
> `session.LoadMessagesFromDir` (`session/resume.go:179`), has **no production caller** — the only
> one is `session/resume_pairing_test.go:213`, which is what open todo `875aa19e` is about, so the
> sentence describes a function nothing runs; and (b) the injection never enters `session.jsonl` at
> all. `agent/agent.go:344-361` appends it to `(*messages)[lastIdx].Content` in memory, and the
> `agent` package holds no `Session` reference to log through; `Session.LogUser`
> (`session/session_logging.go:10`) has exactly two callers, `engine/engine.go:264` (the turn's
> *opening* input) and `engine/lifecycle.go:280`, neither on the injection path. `session.jsonl` is
> what the live timeline endpoint serves — `server/api_sessions_history.go:244` →
> `session.ReadTimelineFromJSONL` — so the rendered history shows the agent changing course with no
> visible cause, and the same is true of the sub-agent results `server/spawn_delivery.go:101`
> delivers over that channel. Filed as a todo. A fix has to decide whether an injection logs as a
> `user` entry (it is user-authored, but it does not open a turn, and `LogUser` also fires
> `store.SetTask` on turn 0) or gets its own role, and whether agent-authored traffic on the same
> channel logs under the same role as a human steer. Exposed by
> [codex #38047](https://github.com/openai/codex/commit/d6ca19d9).
>
> **REFUTED — the cache argument.** It assumes the wrap perturbs bytes after the live breakpoint.
> Inber's history breakpoints are the frozen boundary and the **turn anchor**, and the anchor is
> set at `agent/agent.go:279` to the turn's opening message; the injection appends to
> `messages[len-1]`, always *after* the anchor. Everything after the anchor is re-sent at full
> price regardless, so the wrapper costs nothing in cache terms. Do not file it as a cache bug.
> **REFUTED — role confusion.** `Run`'s loop has exactly one `continue` (`agent/agent.go:398`) and
> it is preceded by appending a user tool-result message, so the target is always a user message.
> Worth knowing the invariant is structural, not guarded: `agent_run.go:90` checks
> `Role == MessageParamRoleUser` before writing volatile context; `agent.go:310` and the budget
> notice at `agent.go:330` do not.
> **The live defect underneath, now fixed (`1018979`).** `InjectCheck` is called only from the
> second API call onward, so a turn the model answers without a tool call never reads the channel —
> yet `offerToTurnInFlightLocked` already reported `DeliveredMidTurn`. The message sat buffered
> until an unrelated later turn made a second call and surfaced it there, out of context.
> `Session.turn` now requeues anything unread onto `pendingMessages`.
> **Checked and REFUTED before it could be filed:** that the decoration is load-bearing control
> flow. `conversation/message_utils.go:20-27` and `session/turn_counter.go:20-25` **name** both
> strings, but only in comments — nothing parses them. `StartsUserTurn` keys off block **shape**
> (`block.OfToolResult == nil`), and the turn counter is persisted precisely *because* the count
> cannot be recovered from the text. So option (C) of todo `657601a9` — "nothing reads a marker
> back" — still stands, and removing the wrapper would not break turn-boundary detection.
> What the injection does change is shape: appending a text block to a tool-result message makes
> that message answer true to `StartsUserTurn`. That is defensible (a real user message did
> arrive), and it is noted here so the next reader does not rediscover it as a bug.

[PR 33039](https://github.com/sst/opencode/pull/33039) removes the "steering-only system
reminder wrapper" that opencode used to wrap a prompt submitted **while a turn was already
running** (a steer/interjection). The wrapper rewrote the user message into a tagged
system-reminder shape before it entered history; the fix sends the mid-run prompt "as a
normal user message" and adds a test asserting "the next LLM input preserves the exact
user message shape." The unstated cache mechanic is the point: a steer arrives at the
*tail* of an already-cached conversation, so wrapping it perturbs the bytes appended after
the last cache breakpoint and forces the next request to re-process from an earlier point
than it should — the interjection itself becomes a cache-busting prefix mutation. Sending
it verbatim keeps the appended suffix identical to what a normal turn would have produced,
so the cached prefix still matches.

**What inber should consider:** inber injects messages mid-turn (llm-bridge-claudecode's
message injection, herald/`ask` relays, autoworker steers). Any such interjection should
land in history as a **plain user message with the exact shape a normal turn produces** —
do not wrap it in a system-reminder/steering envelope or retag it, because that mutates the
suffix appended after the live cache breakpoint and turns a cheap append into a cold
re-prefill. Presentation/role decoration belongs at the render edge, not baked into the
stored message — and add a test that pins "injected prompt == normal-turn user-message
shape" so a future wrapper can't silently regress cache hit-rate.

## Harness-watch — 2026-08-16: recursive compaction is lossy *compounding*, and the model has to be told which pass is its last chance

[opencode #42045](https://github.com/sst/opencode/pull/42045) rewrites the compaction prompt for
smaller models, and three of its four changes are contract, not wording. The conversation now comes
first in `<conversation>` tags with the prior summary second in `<prior-summary>` and the
instructions last, pinned by ordering tests. A new `SUMMARY_UPDATE_INSTRUCTIONS` block states the
lossiness to the model outright — "the `<prior-summary>` is discarded after this: anything you do
not carry into the new summary is lost" — adds a conflict rule ("the conversation wins: state the
corrected fact and drop the old claim"), and tells the model to carry objectives, constraints and
standing user directives forward *even when the recent turns never mention them*. Separately,
`select()` stopped splitting a single message at a byte offset into `splitPrefix`/`splitSuffix` to
fill the token budget exactly, and now splits only on message boundaries; the tail budget went
8k→15k and turn-size estimation became lazy "so cost stays proportional to the retained tail, not
the whole session".

The general rule is that recursive summarization compounds: pass N+1 summarizes pass N's output, so
every compaction is the last chance for anything the model does not copy across, and a prompt
written as though it were always the first pass never tells it so.

**inber's compaction is recursive and its prompt does not say so.** `SummarizeConversation`
reinserts the summary as an ordinary user message at the head of the new list
(`conversation/summarize.go:107`), so the next compaction's `messages[:keepFrom]` slice
(`:46`) contains that summary, `messagesToText` renders it into `oldText` (`:51`), and it is fed to
`generateSummary` as undifferentiated conversation. The system prompt
(`conversation/summary_generation.go:40-53`) asks for topics, decisions, information, status and
next steps; it never mentions a prior summary, never says the old one is about to be dropped, and
gives no conflict rule. Two things keep this a prompt-quality gap rather than a data-loss defect.
The block is at least *labeled* — `[Conversation Summary — %d earlier turns condensed]`
(`summarize.go:107`) — so the model is not blind to what it is re-summarizing; and the turns being
replaced are archived to memory-store first (`summarize.go:83-97`), so a dropped fact is recoverable
by `memory_expand` rather than destroyed.

**What inber should consider:** state the discard and the conflict rule in
`summary_generation.go`'s system prompt, and name standing user directives as a must-carry category,
since those are exactly what a topic-and-decisions prompt drops on pass 3. This is one edit away
from the same file's other measured gap — the prompt keeps no dates or times either
([arXiv:2608.11775](https://arxiv.org/abs/2608.11775), a ~20x preservation swing for one sentence).
The two were found in the same sweep from opposite directions and are **filed together as
`421a8162`**; see `docs/papers/2026-08-harness-research.md` 2026-08-16 §1.
inber does *not* have opencode's other bug: `findTurnBoundary` (`summarize.go:40`) splits on turn
boundaries and no inber path slices a message mid-content to hit a budget.

## Harness-watch — 2026-08-19: three transport-identity PRs, all checked, none live for inber

- **[#43188](https://github.com/sst/opencode/pull/43188)** (restore session request headers) and
  **[#43124](https://github.com/sst/opencode/pull/43124)** (preserve inference sessions) — a gateway
  stripping the session header before forwarding. The two-layer cache-identity entry above
  (2026-06-09, `:401-425`) already covers the principle. Genuinely new slivers, recorded in case this
  thread reopens: the correlation headers must survive the **compaction** provider request too, not
  just the turn; `x-parent-session-id` exists for child sessions; and #43124's rule that a proxy must
  distinguish an *internal forward* from *direct provider egress* before stripping metadata. inber
  calls Anthropic directly, so none is live today — but the first would bite the moment a local
  gateway is put in front of it.
- **[#43099](https://github.com/sst/opencode/pull/43099)** (fall back on oversized websocket
  requests) — the transferable rule is that a **permanent** transport failure should downgrade
  stickily and must not consume the retry budget reserved for **transient** ones. inber has no
  websocket provider transport, and `agentic-design-patterns.md:4770-4785` already records that it has
  no session-level retry loop to spend.
- **[#43248](https://github.com/sst/opencode/pull/43248)** (ignore malformed model costs — treat
  non-finite as zero) — **a good contrast rather than a lesson, because inber correctly chose the
  opposite.** opencode's number is an accounting *report*; inber's is an enforcement *cap*.
  `recordTurnUsage` (`engine/turn_postprocess.go:79-88`) prices the turn once and feeds the same
  figure to both the session total and `Guard.RecordCost`, with a comment explaining that pricing it
  twice would let the enforced number drift from the reported one. Zero-on-malformed would silently
  disable a spend ceiling.
- **[#42444](https://github.com/sst/opencode/pull/42444)** (v1 database compatibility) — dual-schema
  migration plumbing, no design claim.

## Harness-watch — 2026-08-21: an unattended auto-approver's authority is the session tree it created, and membership is earned transitively

[opencode #43675](https://github.com/sst/opencode/pull/43675) scopes a non-interactive run's
auto-answering: *"track child and nested child sessions created by a non-interactive run"* and
*"auto-approve or auto-reject permission requests only for that run session tree."* The mechanism is four
lines and is the whole point — `const sessions = new Set([sessionID])`, and on every `session.created`
event, `if (sessions.has(event.properties.info.parentID)) sessions.add(event.properties.info.id)`.
Membership is **derived from an observed parent link already in the set**, transitively, and never from
the session id on the permission event itself; the handler's gate goes from
`permission.sessionID !== sessionID` to `!sessions.has(permission.sessionID)`. Without the flag the
default for in-tree asks is reject, and an out-of-tree ask gets no answer from this run at all.

The docs already record the two neighboring halves and not this one:
`agentic-design-patterns.md:523-590` covers denies propagating *into* a spawned subagent, and `:1530-1534`
covers a `disallowed` floor preserved when a sub-agent delegates upward. Both restrict the child. Neither
scopes the *approver*.

**What inber should consider:** inber cannot have this bug yet, for a reason worth writing down rather
than celebrating — `buildToolRefusal` (`engine/build_hooks.go:89-102`) refuses `NeedsApproval` outright
because *"no session here sets ApprovalFunc and inber emits no approval event for llm-bridge to answer"*.
There is no approver, so there is no approver to over-scope. The moment one is wired — and
`agentic-design-patterns.md:1490` already flags the autoworker's unattended auto-allow as the live
exposure — the authority must be a **session-tree scope built from observed parent links**, not a
per-process or per-agent-config flag. inber has the raw material: `child.ParentKey` and `child.SpawnDepth`
are set at `server/spawn.go:226-227` and persisted by `recordChildSession`
(`server/session_forking.go:81-85`), so the lineage a scope would be derived from already exists and is
already durable. What does **not** exist is a decision input carrying it: the gate keys on the tool name
(`guard/guard.go:165` switches on `tool`), so today it has no idea who asked.

## Harness-watch — 2026-08-22: an unrecognized completion is not a successful one, and inber has a *second* route to that mistake that never reaches the finish-reason mapper at all

[opencode #43892](https://github.com/sst/opencode/pull/43892) is a one-line diff in
`session/prompt.ts` with a real invariant behind it. The loop-entry completion
check listed only `["tool-calls"]` as "not finished", while the post-response path
already treated `unknown` as unfinished. The two predicates disagreed, so a stream
that ended without a recognized stop reason was persisted, read as complete on the
next iteration, and the queued retry never ran.
[#43813](https://github.com/sst/opencode/pull/43813) is the same class one layer
down: `finish-step.rawFinishReason === "network_error"` had to be converted into a
retryable error rather than flow through as an ordinary finish.
**The rule: an unrecognized finish reason is not a successful completion, and
every reader of it must agree.**

The half of this inber already has is recorded — `mapOpenAIFinishReason`'s
`default: return anthropic.StopReasonEndTurn` (`agent/openai_conversion.go:253`),
at `cline.md:668-670` and `agentic-design-patterns.md:3859-3860`, assigned to todo
`6b4a9ab5`. Chasing #43892's "two predicates disagreed" hypothesis turned up a
**second and separate path to the same wrong conclusion that never calls
`mapOpenAIFinishReason`**, and it is filed as todo `d30c5145`.

`ConvertOpenAIResponseToAnthropic` opens with `if len(resp.Choices) == 0`
(`agent/openai_conversion.go:190`) and returns a fabricated assistant message with
**no `Content` field at all** and a hardcoded
`StopReason: anthropic.StopReasonEndTurn` (`:200`) — returning before `choice` is
ever read, so the finish-reason mapper is not consulted. `agent/openai.go:73`
rejects only a non-200 status, and OpenAI-compatible proxies answer **HTTP 200
with an empty `choices` array** on a filtered, aborted or upstream-failed
generation. `engine/turn_openai.go:105` then appends that message to `e.Messages`
*before* the stop-reason branch, `:107-114` iterates zero content blocks and
returns `result, nil`, and `:86-87` still counts the tokens. A billed provider
failure is recorded as a clean empty turn, and `:177`'s `unexpected stop reason`
branch — the one place that could have caught it — is unreachable because the
adapter already answered `end_turn`.

Two details sharpen it. First, the repair **exists**:
`conversation.RepairEmptyContent` (`conversation/repair.go:131-146`) drops exactly
this message, but its three callers (`session/resume.go:131`,
`server/session_creation.go:148`, `engine/engine_new.go:177`) are all rebuild or
resume paths and none is the live turn loop — so the message is persisted and only
a later rebuild silently drops it, leaving the on-disk transcript and the rebuilt
conversation disagreeing. Second, `FilterMessagesForAnthropic` guards this shape on
the **user** branch (`if len(newBlocks) > 0`, `agent/openai_conversion.go:339-341`)
and omits the identical guard on the **assistant** branch (`:320-326`), so inber
both creates content-less assistant messages and preserves them across a provider
switch — and Anthropic rejects empty content, making this a route to a 400 whose
cause is several turns upstream.

**What inber should consider:** classify the unrecognized outcome as an error at
the adapter boundary rather than laundering it into a normal finish — the same fix
shape as #43813. The decisions that go with it (error vs. a sentinel stop reason;
whether an empty-choices response is retryable, given that a content filter and a
dead upstream both produce it and want opposite handling; and whether the missing
`:320` guard rides along, since it changes what a provider switch does to an
existing transcript) are on the todo and should not be picked unattended.

### Also checked this window, nothing to import

- **[#43821](https://github.com/sst/opencode/pull/43821)** fails the parent's Task
  tool if *any* tool inside the subagent errored, even when the subagent recovered
  and returned good text. That is over-strict — a subagent handling its own tool
  failure is correct behavior — and inber's `SpawnResult`
  (`server/spawn.go:109-127`) already carries `Status` plus `Error` to the parent,
  which is the right granularity.
- **[#43915](https://github.com/sst/opencode/pull/43915)** turns `textVerbosity`
  injection from a denylist into an allowlist. The general rule is sound —
  provider-specific params need an allowlist of providers known to implement them,
  not a denylist of known-bad ones — but `OpenAIRequest`
  (`agent/openai_types.go:39-46`) has no verbosity or reasoning fields, so there is
  no inber surface today.
- **[#43675](https://github.com/sst/opencode/pull/43675)** is already recorded at
  line 598 of this file.

## Harness-watch — 2026-09-02: a thinking block is bound to the prefix that preceded it, and the client can now ask the server to drop it instead of refusing the request

[opencode #46653](https://github.com/sst/opencode/pull/46653) adds one constant —
`const ANTHROPIC_BLOCK_BINDING = { prefixMismatchBehavior: "drop_block" }` — and a
patched AI SDK that sends the `thinking-binding-controls` beta whenever it is set.
The reason given is that newer Anthropic models bind a thinking block's signature to
the **system prompt, the tool list and the prior messages** that stood in front of it,
and opencode "re-renders parts of the prefix between turns", so an unchanged block
sitting behind a changed prefix is no longer valid and the request fails. `drop_block`
asks the server to strip the invalidated blocks and answer anyway.

This is a **third** invalidation axis, and the two already recorded here are not it: a
signature is bound to the credential (`goose.md:533`) and to the model
(`goose.md:1032`). Prefix binding is new, and it is the one a harness trips over by
doing its own routine work — pruning, compacting, or withholding tools.

inber mutates the bound prefix in three places, all downstream of `agent/agent.go:412`,
which appends `resp.ToParam()` and so keeps signed thinking in the transcript:

- `engine/build.go:126-141` — the `BeforeRequest` prune drops head messages
  (`messages = messages[dropTo:]`) while the retained tail keeps its signed thinking.
- `conversation/summarize.go:123-126` — compaction replaces the head with a summary and
  appends `recentMessages` verbatim. This is opencode's "compaction" case exactly.
- `agent/agent_run.go:78` — `if !forceSummary && len(tools.params) > 0` withholds the
  whole tool list on the force-summary call, against a history full of bound thinking.

Neither `anthropic-beta` header carries the beta: `agent/clients.go:119` (OAuth) sends
`claude-code-20250219,oauth-2025-04-20,interleaved-thinking-2025-05-14,prompt-caching-2024-07-31`
and `:129` (API key) sends `prompt-caching-2024-07-31` alone.

**Calibration.** The mechanism is confirmed from the PR diff — 95%, read directly. The
*dated* form of the beta identifier is not: the diff comment names
`thinking-binding-controls` without a date suffix, so treat any dated spelling as
unverified. Whether enforcement is live for this host's account today is also
unmeasured — opencode describes it as gated on newer accounts — so this is a hazard
that is real in the protocol and **not** demonstrated to be firing here. Confidence
that an enforcing account would 400 on inber's compaction path: 80%, inferred from the
PR's stated motive plus the three call sites above.

> (2026-12-22: no longer a question of account age on the newest models. Opus 5.6, Sonnet 5.6 and
> Fable 5.2 return the 400 for everyone, and the dated beta name
> `thinking-binding-controls-2026-08-01` is confirmed in Anthropic's docs. The list of three sites
> above missed the one that runs every turn, `ManageStaging`. Filed as todo
> `9efa5dcd-f5fb-488f-a97e-361813d8fdff`; see the 2026-12-22 section of `claude-code.md`.)

**What inber should consider:** `drop_block` is strictly gentler than what inber does
today. `conversation/repair.go:229-262` destroys *all* thinking and substitutes
`"[thinking redacted]"`; the server-side drop removes only the invalidated blocks and
does not bill them. A fix would have to decide three things, none of them obvious:
whether to set the flag globally or per-model (opencode needed special handling for
think-by-default models); whether the beta joins the API-key branch at
`clients.go:129` as well as the OAuth branch that already enables interleaved thinking;
and whether `drop_block` **replaces** `RepairThinkingSignatures` as the general remedy
or merely sits in front of it. That last one is a real change in blast radius and
should not be picked unattended.

### Also checked this window, nothing to import

- **[#45769](https://github.com/sst/opencode/pull/45769)** filters unreplayable Bedrock
  reasoning *before* cache points are assigned, so reasoning-only assistant messages
  stop producing "There is nothing available to cache". The ordering rule is the
  lesson, but inber does not have the crash: `agent/agent.go:544-561`'s `default`
  arm correctly refuses to attach `cache_control` to a thinking block. That it
  *swallows* the refusal instead of reporting it is already recorded at
  `agentic-design-patterns.md:7433` and `:9085`.
- **[#45520](https://github.com/sst/opencode/pull/45520)**,
  **[#46671](https://github.com/sst/opencode/pull/46671)** — Bedrock SDK bump and a
  `none` reasoning effort. `agent/clients.go` builds direct Anthropic and
  OpenAI-compatible clients only; no Bedrock path.
- **[#32596](https://github.com/sst/opencode/pull/32596)** — a `time.start` reset made a
  10s command log as 332ms. `engine/turn_execute.go:57` times from a single `apiStart`
  captured before the call and never reset.
- **[#45329](https://github.com/sst/opencode/pull/45329)** — no apply-patch tool in inber.
- **[#45079](https://github.com/sst/opencode/pull/45079)** — Azure CLI auth is
  auth-store's job, not inber's.
- **[#45421](https://github.com/sst/opencode/pull/45421)**,
  **[#45784](https://github.com/sst/opencode/pull/45784)**,
  **[#46673](https://github.com/sst/opencode/pull/46673)** — config-version and
  dependency-pinning plumbing. inber has no dual-schema config.

## Harness-watch — 2026-09-03 (#46890, #46903, #44944): a stream needs a bound on silence and a teardown that runs — inber has neither, and the second one leaks

Five opencode commits screened. Three are already dismissed here and were
re-verified rather than trusted: tool-call `time.start` (#32596, `:761` — inber
records no per-tool duration anywhere, `trace.ToolCall.Duration` living in the
dead `trace` package), the apply-patch move path (#45329, `:764` — `grep
apply_patch --include=*.go` is still zero hits), and Bedrock `none` reasoning
effort (#46671, `:759` — no Bedrock path in `agent/clients.go`).

The other two are one story from both ends.
[#46890](https://github.com/sst/opencode/pull/46890) and
[#46903](https://github.com/sst/opencode/pull/46903) default a chunk timeout and
a header timeout to 300s: opencode's chunk timeout was opt-in and its header
timeout had no default, so a provider that opened a stream and went quiet hung a
turn outright. [#44944](https://github.com/sst/opencode/pull/44944) is the
teardown half — `void reader.cancel(err)` dropped the promise, so a failure to
release the reader surfaced as an unhandled rejection instead of a clean abort.

Together they say a streamed response needs **(i)** a bound on *silence* that is
not a bound on *length*, and **(ii)** a teardown path that actually runs and
whose failure is visible.

The missing bound is already filed via goose #10620
(`agentic-design-patterns.md:3070-3085`, the connect/read/total three-timer
split, stating that inber's Anthropic stream carries no deadline of any kind);
re-verified live this pass rather than trusted. What is **not** filed is that
`agent.StreamingResponse` (`agent/provider.go:23-33`) declares `Next` / `Current`
/ `Err` and **omits `Close`**, so there is no teardown path to run at all. That
couples the two questions: an idle timeout that cannot close the body converts a
hang into a leak instead of fixing it.

Both findings below are **verified and held at 0.9, and neither is filed** — the
three-per-run cap was spent on `a5b91a47`, `7be5a692` and `905a5e68`. They are
recorded here in full so the next sweep can file them without re-deriving them.

### Held finding 1 — a stream that ends before `message_stop` is reported as a *successful* call, so the salvage path built for exactly this never runs

`agent/agent_run.go:193-197`. `ssestream.Stream.Next()` sets `s.err =
s.decoder.Err()`, and `bufio.Scanner` reports `io.EOF` as `nil`. So a stream that
terminates cleanly mid-message — an HTTP/2 `END_STREAM`, or any proxy that hits
its own read timeout and finalizes the response, which is exactly what nginx
`proxy_read_timeout` does — yields `streamResp.Err() == nil`. The `else` at
`:197` fires and `resp = &accumulated`: the truncated message becomes the success
value.

Probed in-package against an `httptest` server:

```
A: message_start + 2 text deltas, then close. No message_stop.
   err = <nil>   partial != nil = false
   resp.StopReason = ""   content[0] text="I will now delete the stale rows"
B: cut inside a tool_use's input JSON
   err = <nil>   content[0] = tool_use id="toolu_1" name="shell_commands"
                 input = {"commands":["rm -rf /tm      (invalid JSON)
D: json.Marshal(resp.ToParam()) -> {"id":"toolu_1","input":{},"name":"shell_commands","type":"tool_use"}
E: agent/agent.go:441 error text = "unexpected stop reason: "
```

`agent/agent.go:412` appends `resp.ToParam()` to `*messages` **before** the
stop-reason branch, so the truncated turn is persisted. `:415` and `:425` both
miss because `StopReason` is `""`, and `:441` returns `unexpected stop reason: `
— an error naming nothing. The salvage block at `agent/agent.go:392-403`, whose
own comment says *"A streaming call can fail after the model has already written
text… so the caller can keep what the user saw"*, is gated on `executeAPICall`
returning an error and therefore does not run: `result.Text` stays empty and
`result.Incomplete` stays `false` even though `OnTextDelta` already streamed that
text to the user. In case B the arguments the model was mid-way through writing
become `"input":{}` — **the conversation records `shell_commands` called with no
arguments, a call the model never made.** `agent/agent_run.go:243-248`
(`deliveredText`) refuses to carry a half-built `tool_use` into the conversation
for precisely this reason, but only on the error path.

Live corroboration: `logs/server-errors.jsonl:2` —
`{"agent":"brigid","error":"unexpected stop reason: ","input":"read go.mod and
summarize it","ts":"2026-07-31T15:47:25+00:00"}`. Empty stop reason, the
signature this mechanism produces. The file holds 3 lines total, so that is an
existence proof and not a rate.

**0.9.** The remaining 0.1 is whether that log line came from this path rather
than another route to an empty `StopReason`; no other was found. Moves with any
occurrence carrying a *non-empty* unexpected stop reason (a second cause), or a
raw stream capture at recurrence.

- **A fix has to decide,** and none of it is decided here: **(i)** whether a
  stream ending without `message_stop` is an **error** — which routes it through
  `deliveredText`/`Incomplete` and makes it model-health evidence at
  `engine/failover.go`, where §2 of `agentic-design-patterns.md` 2026-09-03 shows
  health already drives model selection — or a **partial success** the caller may
  keep; **(ii)** if an error, whether the truncated message is still appended at
  `agent.go:412` (needed to keep what the user already saw) or dropped (needed to
  keep an argument-less `tool_use` out of history) — these pull opposite ways;
  **(iii)** whether `agent.go:441` should distinguish `""` from a genuinely
  unknown stop reason, since they are different bugs and print identically today.

### Held finding 2 — the SSE body is never closed, so an error-terminated stream pins its connection for the life of the process

`agent/provider.go:23-33` declares `StreamingResponse` with `Next`/`Current`/`Err`
and no `Close`. `anthropicStreamingResponse` (`:59-77`) wraps `*ssestream.Stream`,
which **does** have `Close() error` (`ssestream.go:192-197` →
`eventStreamDecoder.Close()` → `s.rc.Close()`), and neither the wrapper nor
`agent/agent_run.go:167-199` ever calls it. The SDK closes nothing itself:
`Stream.Next()` (`ssestream.go:178-181`) just sets `s.err` and returns false.

On a clean drain this is harmless — `net/http` reclaims a body read to EOF. It is
not harmless when `Next()` returns false *before* EOF, which is what an SSE
`event: error` frame does (`ssestream.go:172-174`) — the frame Anthropic sends
for `overloaded_error` mid-stream under load.

Probed with `MaxConnsPerHost: 1` to make the leak observable:

```
G: first stream ended with err=received error while streaming:
   {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}
G: SECOND TURN BLOCKED 20s — the first stream's body was never closed,
   so the single connection was never released
   (httptest.Server also blocked in Close: TCPConn ... in state active)
```

In production `http.DefaultTransport` has `MaxConnsPerHost: 0`, so it does not
deadlock — it **accumulates**. Every mid-stream `overloaded_error`, or any event
whose JSON fails to unmarshal at `ssestream.go:167`, permanently pins one TCP
connection, one `persistConn` readLoop goroutine and its read buffer in a
long-lived `inber-server`. The connection stays `active`, never `idle`, so
`MaxIdleConnsPerHost` and `IdleConnTimeout` never reap it and there is no
finalizer. Growth is proportional to overload events over process uptime.

**0.9.** The missing `Close` and the non-release are both directly demonstrated;
the 0.1 is on *magnitude* — how often Anthropic delivers a mid-stream `error`
frame to this host was not measured. Moves with `ss -tn state established '(
dport = :443 )' | wc -l` sampled against `inber-server` uptime, or a pprof
goroutine count showing `readLoop` accumulation.

- **A fix has to decide:** whether `Close` joins the `StreamingResponse`
  interface — every implementation and every test double then grows it, and
  `CompleteStreaming`'s contract changes from *"returns an iterator"* to
  *"returns a resource the caller owns"* — or whether
  `AnthropicProvider.CompleteStreaming` keeps the resource internally and closes
  it when `Next` first returns false, which is cheaper but leaks for any caller
  that abandons the loop early. No caller does that today, and nothing enforces
  that property. Coupled to held finding 1 and to the missing idle timeout.

### cline, same window: nothing new

All seven screened cline commits are already covered or have no inber surface,
and each was re-checked rather than taken from the doc: the tool-rejection
wording (#12673) is verbatim at `cline.md:944-957`; session import (#13744) and
hub drain-and-replace (#13727) are dismissed at `cline.md:1046` for want of a
cross-harness session format; the API-key sanitize half of #13549 is at
`cline.md:1039-1045` and its error-classification half lands on
`agent/clients.go:47-51`, already at `agentic-design-patterns.md:2991-2998`; and
the hook telemetry threading (#13547) is dismissed at
`agentic-design-patterns.md:8500`, a dismissal that still holds — inber's
structural twin is `engine/engine.go:208`, where `trace.NewRecorder("", "", …)`
returns nil so every `Trace.RecordTurn` at `:297` is a silent no-op, with
`engine/engine_types.go:74` already carrying a comment that `EnableTrace` has no
reader. Hub-managed Agent Plugins (#13652, #13017) are new to these docs but have
no inber surface at all: `grep -rl plugin --include=*.go` returns zero files, and
skill-store and tool-store own that ground externally.

One nuance worth keeping from #12673 that the cline.md entry omits: cline
deliberately **removed** the tool name from the rejection string, on the grounds
that tool results are already paired with their tool-call blocks. That cuts
against inber's `RefuseToolCall` interpolating it — cosmetic, not filed.

## Harness-watch — 2026-09-12 (#48269, #48057): a capability flag the registry already hands you must not be re-derived from the model names you happened to recognize

### 1. `a9a6fad0` (#48269) — ⛔ correcting this repo's own screening of it

`agentic-design-patterns.md:10549` files this SHA under "checked and not worth a finding — model-catalog
and console work, no design content." That screening should be revised. The diff is one line in a
vendor plugin, which is why it screened out, but the linked issue carries a measured fact.

In `plugin/github-copilot/models.ts`:

```diff
 thinking: {
   type: "adaptive",
-  ...(model.api.id.includes("opus-4.7") ? { display: "summarized" } : {}),
+  display: "summarized",
 },
```

still gated on `remote.capabilities.supports.adaptive_thinking`, a capability flag from Copilot's
`/models` response that did not change. Issue #46593 gives the cause and the measurement:
**Anthropic defaults `display` to omitted on adaptive-era models**, so `claude-sonnet-5`,
`claude-opus-4.8` and everything newer returned a reasoning part with `text: ""` — confirmed by the
reporter with a live A/B on raw `--format json`. The `opus-4.7` substring was correct the day it was
written and silently wrong for every adaptive model shipped afterwards.

**The rule: an opt-in the registry already tells you the model supports must be sent on the strength
of that capability flag, never on the subset of model names you recognized when you wrote the
line.** Third upstream instance of the technique (`agentic-design-patterns.md:1570`; goose #10439 at
`goose.md:1450`; now this) and the first where the deleted allowlist was a *model-id substring*
rather than a provider name — this box's no-hardcoded-allowlists directive being learned upstream
the expensive way.

**What it means for inber, measured rather than inferred.** `agent/agent_run.go:82-88` is unchanged
since the 2026-08-18 entry, and inber sets no `Display` anywhere in the tree. The pinned
`anthropic-sdk-go v1.35.0` already carries the field on **both** param types —
`ThinkingConfigAdaptiveParam.Display` (`message.go:6236`) and `ThinkingConfigEnabledParam.Display`
(`:6300`), enum `summarized`|`omitted`. If #46593's default applied here, inber's thinking text
would arrive empty, `result.Thinking += block.Thinking` (`:293`) would accumulate nothing,
`OnThinking("")` would fire, and `engine/display_content.go:10` would print a `💭 thinking...`
header over silence — thinking requested, enabled and billed, rendered as nothing.

⚠️ **It does not currently happen, and this sweep measured that rather than assuming either way.**
Across the 95 persisted transcripts under `~/.inber/server/sessions/`: **1,095 thinking blocks, 0
with empty text, 0 missing a signature.** Sampled content is ordinary prose. The reason is the model
set — `~/inber-workspace/agents.json` runs `claude-sonnet-4-5` and `claude-opus-4-6`, both
pre-adaptive, with budgets of 0 or 2048. **So this is latent, not live, and it is not filed.** It
becomes live the first time an agent config names an adaptive-era model. Two further caveats worth
keeping attached: #46593 measured `type: "adaptive"` and inber sends `type: "enabled"`, so whether
an adaptive-only model accepts `enabled` and defaults the same way is **not** established by this
commit; and the SDK giving both param types the identical enum is strong circumstantial evidence,
not a measurement. One request against an adaptive model would settle it — and the 2026-08-20
entry's own lesson about not substituting an inference for a measurement applies to this paragraph
as much as to the code.

### 2. `5cd8e68f` (#48057) — a verbatim port, and three instructions inside it that are not

Two files, +48/−0: a 46-line `gpt-astra.txt` and one routing line. The PR states it is a **verbatim
copy** from opencode v2 `dbd9b18f3d` minus the apply_patch guidance, and that checks out — nothing
here was authored. **On prompt caching there is nothing:** `provider()` is pure static-file
selection returning `[string]` and all dynamic content lives in a separate `environment()` effect.
That separation is correct and pre-existing; do not read a caching change into this commit.

Structurally a 57% cut rather than a rewrite (46 lines against `gpt.txt`'s 107), and most of the
delta is style policing. Three instructions are not:

- ⭐ **Mid-turn message semantics, stated in the prompt** — *"treat new messages received during
  ongoing work as steering the active task rather than replacing it … Replace the task only when the
  user clearly cancels it or requests an incompatible objective."* This is the **complement** to the
  2026-06-19 entry at `:452`, not a duplicate. That entry settled the *transport* of a steering
  message: do not wrap it, because the wrapper busts the cache. Astra settles the *semantics* —
  having arrived unwrapped and therefore indistinguishable from a fresh instruction, what should the
  model do with it? Stripping the wrapper for cache reasons **removes the only signal that said
  "this is steering,"** so the prompt is where it has to be reconstituted. The two entries should be
  read together.
- **An explicit trust declaration for harness-injected content** — the prompt names harness-injected
  reminder blocks as harness instructions rather than user-authored content. inber injects volatile
  context into the last user message (`agent/agent_run.go:90-120`) with no such declaration, so that
  content is currently indistinguishable from something the user typed.
- **Anti-safety-theater steering** — *"Do not introduce unsolicited warnings, disclaimers, approval
  flows, or safety/compliance checklists due to hypothetical risk,"* alongside delegation default-off
  and no tests for reversible low-impact changes. All three suppress self-generated process overhead.

⚠️ One skeptical note on the routing, and an irony worth recording: `gpt-6` is tested **before**
`codex` inside the `gpt` branch, so a future `gpt-6-codex` gets Astra rather than the Codex prompt —
and `gpt-5-codex` already exists, which is why the inner check is there at all. In the same window,
#48269 deletes a model-id substring gate for silently mishandling every model released after it was
written, and #48057 adds a new one.

## 2026-10-28 — a 429 that says "too many tokens" is a throttle, not an overflow

[opencode #59649](https://github.com/sst/opencode/pull/59649) stops running its overflow text
patterns on a 429. Cerebras answers a per-minute token throttle with 429 and *"Tokens per minute
limit exceeded - too many tokens processed"*, which matched `/too many tokens/`, so opencode
compacted the session when it should have waited for `retry-after`. Real overflows, probed on
Cerebras, Z.ai and Azure, came back as 400s. Bedrock's stream-time *"Too many tokens, please wait"*
is the same throttle in different clothes.

inber has the same predicate. `isContextLengthError` (`agent/agent.go:86-95`) matches
`"too many tokens"` on the error string and never looks at the status code, and a match arms
`callAPI`'s prune to half the window and one retry (`agent/agent_run.go:227-238`). So a throttle
worded that way would cost the session half its history and then fail again on the retry. Today
the predicate runs only on the Anthropic path, and Anthropic's own 429 says *"would exceed the rate
limit … input tokens per minute"*, which none of the four phrases match. The bug needs a 429 from
an Anthropic-compatible gateway (the SDK reads `ANTHROPIC_BASE_URL`), so it is latent, not live.

- **What inber should consider:** read the status from `*anthropic.Error` and skip the text phrases
  on a 429, as opencode did, before the OpenAI path gets a guard of its own (todo
  df1de352-d94c-4756-9d78-aedcb140e1af) and starts meeting providers that do send this wording.
  Whether a 429 should ever arm the pruner (Azure sends one for a request larger than the
  per-minute limit, which can never succeed) is a choice the fix has to make.

## 2026-10-28 (second pass) — the spawn result should name the steering tool

[opencode #60045](https://github.com/sst/opencode/pull/60045) adds one line to a background
subagent's result: to change a running child's instructions, call the subagent tool again with
its `sessionID`. Without it, agents asked to redirect a running child picked the wrong path: Opus
5.5 failed 13 of 20 replayed runs, Haiku 5.5 12 of 20, and Sonnet 4.5 and DeepSeek all 20. After
the change nearly every model failed 0 of 20; Haiku 4.5 still failed 13 of 40. Unrelated requests
still started a fresh child, so the hint did not cause over-reuse.

inber gives every server session both `spawn_agent` and `steer_agent` (`server/agent_tools.go:10-13`),
but nothing joins them. `spawn_agent`'s description (`server/spawn_tools.go:76-78`) never names
`steer_agent`, and its result (`server/spawn_tools.go:144-145`) prints the child key in parentheses
without saying that this is the `session_key` that `steer_agent` takes. That is the gap opencode
measured, though inber's wrong path differs: a second `spawn_agent` runs a duplicate child, where
opencode's model sent the text and lost the answer.

- **What inber should consider:** add one line to the spawn result, e.g. "To change its
  instructions while it runs, call steer_agent with session_key=<key>." Before calling it a
  defect, replay a redirect request against the agents in `~/inber-workspace/agents/` and count
  duplicate spawns, as #60045 did. Not filed as a todo: no inber failure has been measured yet.

**Screened, nothing new to inber:** opencode #59934 (leave 1% of the window when `max_tokens` is
fitted to the room left; inber never fits it: it sends a fixed 16384 (`agent/agent_run.go:58`,
`engine/turn_openai.go:104-106`) and prunes at half the window (`engine/build.go:121`), so the
edge it guards is one inber does not reach unless todo `939d5fdc`'s low estimate runs far low),
#59437 `/goal`, #59457/#59401 scheduled prompts (scheduler owns this here), #59963 freeform tools
(covered in agentic-design-patterns.md at codex #21687). codex #57839 (save whether a usage count
already includes reasoning, so resume does not compact early; inber's gate estimates from the
messages and does not read saved usage), #57834/#57790 and the rest of the Guardian moves (inber
has no reviewer model), #57870/#57848/#57850 (code-mode output bounds), #57978 (per-chat MCP
leases; inber's MCP client has no non-test caller), #57866. cline: cloud-session and desktop UX
only this pass. goose #12880 (one state machine per process) is an internal refactor.

## 2026-10-29 — a refused call should tell the model why, and a decline is not "no approver"

[opencode #60102](https://github.com/anomalyco/opencode/pull/60102) stopped turning every refused MCP
call into a bare `Unable to execute <tool>`: a deny rule's reason and the user's typed feedback now
reach the model as the failure text. The same week [codex #58161](https://github.com/openai/codex/pull/58161)
and [gemini-cli #29910](https://github.com/google-gemini/gemini-cli/pull/29910) put the tool name and the
MCP server and annotation hints (`readOnlyHint`, `destructiveHint`) into the approval request itself. Three
harnesses agree: the question to the approver carries what is being approved, and the answer carries why.

inber cannot carry either. `guard.Config.ApprovalFunc` is `func(tool, input string) bool`
(`guard/guard.go:90`), so an approver can say no but not why. And `CheckTool` returns `NeedsApproval` both
when no approver exists and when one exists and declined (`guard/guard.go:177-182`); `buildToolRefusal`
renders that verdict as *"this session has no approver to ask"* (`engine/build_hooks.go:97-98`), which
would be false the day an approver is wired. Today it is true: nothing sets `ApprovalFunc`, so this is
latent, not a live defect, and no todo was filed.

- **What inber should consider:** when an approver is first wired, give the gate a decline verdict apart
  from `NeedsApproval`, and let the approver return a reason the refusal text passes through. Whether that
  reason is shown to the model verbatim (opencode) or kept for the log only is a choice for that change.

**Screened, nothing new to inber:** codex #58147 (web search failures returned to the model; inber's
dispatcher already returns tool errors as results, `agent/agent_run.go:439-450`), #58129 (persist the spawn
edge before the child exists; inber writes `ParentKey` in the same row insert as the session,
`server/store.go:258`), #58166, #58045 and the Guardian moves. goose #13099 (failed `/compact` reported as
success; inber's `handleBridgeCompact` returns 500, `server/api_bridge.go:896`), #13154 (typed overflow
errors; the text-match concern is already recorded above at 2026-10-28). gemini-cli #30035 (`$`-patterns
in JS `String.replace`; inber's only `ReplaceAllString` calls take fixed replacements, `redact/redact.go`).
opencode #60322 and cline: UX and cloud sessions only. No papers from the last 30 days that the October
sweeps had not already covered.

## 2026-10-30 — compaction's own prompt can be too big for the window

[`cb1e58fe`](https://github.com/anomalyco/opencode/commit/cb1e58fe) (#60660) caps the prompt opencode
sends to its compaction model at that model's context window. Without the cap, a session that needs
compaction because it is full can hand the summarizer a prompt that overflows too; the summary fails, and
the session can neither continue nor compact.

inber has no cap: `generateSummary` puts the whole of `messagesToText(oldMessages)` into one user message
(`conversation/summary_generation.go:55-59`, called from `conversation/summarize.go:52,64`). Today that is
safe in practice, because no caller sets `SummarizeConfig.Model` (`conversation/summarize_config.go:9-10`),
so the summarizer is the session's own model and the older turns are a subset of a prompt that just fit.
Not a live defect, and no todo was filed.

- **What inber should consider:** the moment anything sets `SummarizeConfig.Model` to a smaller-window
  model, cap `oldText` at that model's window first (from model-store, not a hardcoded table), and say in
  the summary block how much was cut.

**Screened, nothing new to inber:** opencode #60689 and #60688 (edit and read miss messages; inber's file
tools come from tool-store, `tools/tools.go:53`), #60490 (wait for starting MCP servers; inber starts a
session's servers with its engine, `server/server.go`), #60498 and goose #13222 (reasoning kept across tool
turns; inber appends `resp.ToParam()`, which keeps thinking blocks and their signatures,
`agent/agent.go:577`). codex: Guardian context budgeting, TUI and host-embedding work. cline: cloud
sessions and desktop UX. claude-code: changelog and plugin moves only. gemini-cli, dexto: bug fixes.

## 2026-11-09: cache warming counts from send time and stops after a miss

opencode's opt-in cache warming (pings that keep a session's prompt cache alive while the user is
idle) got three fixes in one day. [#62831](https://github.com/anomalyco/opencode/pull/62831) times
pings from the model's `cache.ttl` by default and skips a 1-hour cache. [#62926](https://github.com/anomalyco/opencode/pull/62926)
stops warming once a ping reads less from cache than it writes, and starts again on the next real
request. [#62941](https://github.com/anomalyco/opencode/pull/62941) counts the interval from when
the request was *sent*, because the provider's cache lifetime starts then. Counted from the end
of the response, any reply slower than about 30 seconds made the ping land after a 5-minute cache
had expired.

- **What inber should consider:** inber does not warm, and nothing in it is timed against the cache
  lifetime today. If anything ever is (warming, or a "cache is cold, compact now" rule), take three
  rules from these fixes: time it from send, use the TTL the request asked for, and treat
  `cache_read < cache_creation` on the result as proof that the cache had gone cold.

## 2026-11-12: a changed system prompt or tool list voids earlier thinking signatures

[#63592](https://github.com/anomalyco/opencode/pull/63592): nine running Claude child sessions
failed together after `AGENTS.md` changed in their checkout. Anthropic binds each signed thinking
block to the system prompt and tools it was made under, so replaying an old block after either
changes returns 400 with "Invalid `signature` in `thinking` block … The `system` prompt differs
from the one this block was created with". opencode now tells the Claude process to drop
mismatched blocks rather than fail.

- **What inber should consider:** inber has a strip-and-retry for this case
  (`engine/turn_execute.go:45-50`), but its trigger can never fire. `IsThinkingSignatureError`
  (`internal/apiutil/apiutil.go:12`) returns `msg == "Error"`, while anthropic-sdk-go v1.35.0
  formats every API error as `POST "<url>": 400 Bad Request … <json>`
  (`internal/apierror/apierror.go:35-43` in the module), and `Agent.Run` wraps it again as
  `api call failed: …` (`agent/agent_run.go:202`). So with thinking on (`server/api_bridge.go:824`),
  a mid-session change to the system blocks or tools fails the turn instead of retrying. Resumed
  sessions do not hit this, because resume strips all thinking (`server/session_creation.go:260`).
  Added to the open todo cf3b6b4c, which already names this predicate.

## 2026-11-17: the system prompt as a developer message, measured here and not adopted

[#64542](https://github.com/anomalyco/opencode/pull/64542) and
[#64544](https://github.com/anomalyco/opencode/pull/64544): opencode found that GPT-6.2 never
caches a Responses request's top-level `instructions`, so the system prompt was billed uncached
on every step (14,163 uncached tokens per step on `github-copilot/gpt-6.2-sol`, 3 after the
change). It now sends the system prompt as a leading `developer` message on every Responses
route.

inber sends the system prompt as `instructions` (`agent/codex_subscription.go:206`), on both the
ChatGPT subscription route and the API-key route. Measured 2026-11-17 on the subscription route:
an 8,690-token request sent three times in each shape, with a fresh `prompt_cache_key` and
`session-id` per shape.

| model | shape | cached tokens, calls 1 / 2 / 3 |
|---|---|---|
| gpt-6.2-sol | `instructions` | 0 / 8,576 / 8,576 |
| gpt-6.2-sol | `developer` message | 0 / 0 / 8,576 |
| gpt-6.2-astra | `instructions` | 0 / 8,576 / 0 |
| gpt-6.2-astra | `developer` message | 0 / 8,576 / 8,576 |
| gpt-5.6-terra | `instructions` | 0 / 7,936 / 7,936 |
| gpt-5.6-terra | `developer` message | 0 / 7,936 / 7,936 |

`instructions` is cached on this route, on GPT-6.2 too. The two misses fall one in each shape, so
they say nothing for either. opencode's finding does not carry over to the subscription endpoint.

- **What inber should consider:** leave the request shape alone. The API-key route
  (`agent/clients.go:134-140`) was not measured, for want of an API key; repeat this probe there
  before trusting either shape on it. Eighteen calls cannot rank the two shapes on hit rate, only
  show that both hit.

## 2026-11-20: a tool name no tool declares is replayed, and chat completions refuses it

[#65292](https://github.com/anomalyco/opencode/pull/65292) (issue
[#50237](https://github.com/anomalyco/opencode/issues/50237)): a model calls a tool by a name
nothing declares, such as `browser.tabs.open`. The call fails, but the name stays in history, and
an endpoint that rejects dots in tool call names answers every later request with a 400, so the
session cannot go on. opencode now rewrites characters outside `[a-zA-Z0-9_-]` to `_` in replayed
names that no tool in the request declares, and leaves declared names and OpenAI's native
Responses route alone.

Measured 2026-11-20 with one request each against OpenAI, an assistant turn calling an undeclared
tool followed by its error result. Chat completions (`gpt-5.4-nano`) refused
`repo_browser.open_file` with `Invalid 'messages[1].tool_calls[0].function.name': string does not
match pattern '^[a-zA-Z0-9_-]+$'` and accepted the undeclared but well-formed `read_file_unknown`.
Responses accepted both. Anthropic could not be probed: its key answered "credit balance is too
low" before validating anything.

inber has the same shape. A name the model makes up gets `error: unknown tool` and its call stays
in the conversation (`agent/chain.go:456-460`). The chat-completions route keeps the name as
the provider sent it (`agent/openai_conversion.go:260`) and sends it back unchanged on every later
request (`agent/openai_conversion.go:124-125`). On that route one bad name ends the session. It is
latent on this host: the live `inber-server` has no Google or OpenRouter key, and every `openai`
model goes through the Codex subscription's Responses endpoint (`agent/clients.go:85-90`), which
accepts the name. Not filed for that reason, as with dexto #1258 on the same route.

- **What inber should consider:** sanitize undeclared replayed names in
  `ConvertAnthropicMessagesToOpenAI`, the one place the chat-completions history is built, before
  a Google, OpenRouter or Ollama key is added. A fix has to decide whether to rewrite the name or
  drop the failed call and its result from the history, and whether the Anthropic route needs the
  same (unmeasured).

## 2026-11-25: a sub-agent's reply can be held to a schema, and the accepted call ends its turn

[#66278](https://github.com/anomalyco/opencode/pull/66278) (behind a flag) lets a Code Mode
script call `agent(prompt, {schema})` and `llm(prompt, {schema})`. With a JSON Schema, the child
session gets a `structured_output` tool scoped to that schema. A call that fails validation
returns the exact failing paths so the child can fix it, an accepted call ends the child's turn
at once, and a child that stops without calling it gets one reminder. The schema is stored with
the child session, and the parent reads the accepted call back from saved history, so a restart
loses nothing; a restart releases orphaned children instead of reviving them into a dead script.
The host caps a script at 16 agents at once and 100 in all, and stops starting new ones after
the first usage or rate limit error. The PR reports plain JSON Schema matched a builder DSL
(97.5% against 97.2% F1 over 4 models and 48 PRs) with no schema errors.

inber's `spawn_agent` takes a task string and returns the child's last text
(`server/spawn_tools.go:74-103`, `server/spawn.go:394`). The parent has to parse prose, and
nothing makes a child state what it did not check.

- **What inber should consider:** an optional `schema` on `spawn_agent`, enforced by a tool the
  child must call to finish. With a required field for limits it is also the structural answer
  to arXiv:2611.27139 (`docs/papers/2026-11-harness-research.md`, entry 25), where parents
  dropped their sub-agents' stated limits in up to 65% of cited claims. The stop-after-first-
  rate-limit rule is worth copying on its own: inber counts children per parent in memory only
  (open todo `d39c81b2-7c05-47a2-9b92-5ef11e0ef88e`) and has no such breaker. A design gap, not
  a defect; no todo.

## Harness-watch — 2026-11-26 ([#66646](https://github.com/anomalyco/opencode/pull/66646), [#66643](https://github.com/anomalyco/opencode/pull/66643)): a finish reason the harness does not know is not a clean stop

Z.AI's chat completions can end with `finish_reason` `model_context_window_exceeded` (prompt plus output filled the window), `sensitive` (its content filter) or `network_error`. opencode mapped the first two to `unknown`, which failed the turn as an incomplete stream; it now maps them to `length` and `content-filter`.

inber fails the other way. `mapOpenAIFinishReason` sends every reason it does not list to `end_turn` (`agent/openai_conversion.go:291-292`), and the OpenAI turn loop returns an `end_turn` reply as a finished answer (`engine/turn_openai.go:192-198`). inber routes `glm-` and `zai/` models to this converter (`agent/clients.go:201`), so on that route a reply cut off at the context window, stopped by the filter or dropped by a network fault is stored and billed as complete. The `unexpected stop reason` error at `engine/turn_openai.go:266` cannot be reached from this route. This is the item todo `f338b981-c783-44cc-b284-c5b5975f8bd5` left open when it fixed `content_filter` ("the `default:` case still maps every unknown finish reason to end_turn"); these three values are the first concrete ones to hit it. Read in the code this run, not triggered against Z.AI; opencode could not trigger the first value either and followed Z.AI's reference.

- **What inber should consider:** make the default case an error, and map the three Z.AI values to the stop reasons inber already handles (`max_tokens` for the first, `refusal` for `sensitive`). A fix has to decide whether an unknown reason keeps its partial text, as the cut-off and filter paths do, and whether it counts against model health. No new todo: that card carries it, and should not be closed on its deploy without this item moving somewhere.

**Screened, nothing new to inber:** #66504 (when a required key is missing, the error now shows the wrong-named keys the model sent) and #66665 (replace-all built the file once per match) belong to `edit_files`, which tool-store implements. #66332 (status changes that arrive seconds apart are grouped into one wake, 15 s quiet or 30 s at most): inber wakes an idle parent once per finished child (`server/spawn_delivery.go:101`), which is the same cost, but children finish minutes apart, not seconds; a design note, not a defect. #66588, #66391, #65774, #66430, #66670: MCP over HTTP, permission lists, a Muse-only replay rule and UI.

## 2026-11-28: a cut inside a line hides the match, and its marker gets written back to files

Four fixes to `read` and `grep`, each backed by an eval.
[#66927](https://github.com/anomalyco/opencode/pull/66927): `read` cut every line at 2,000
characters and put `... (line truncated to 2000 chars)` inside the content. Models wrote that
text back into files and broke valid JSON, and across eleven models the cut caused false "not in
the file" answers (19 in one run). Lines now come back whole; a line bigger than a page is shown
as an excerpt under a label on its own line that gives the line's size.
[#67017](https://github.com/anomalyco/opencode/pull/67017): a grep hit on a long line was
previewed as the line's first 2,000 characters, so on one-line files (bundles, minified JSON)
most previews did not hold the match. The preview is now a window around the match, and small
models stopped answering "it isn't in the file" and used about a fifth of the tokens.
[#67042](https://github.com/anomalyco/opencode/pull/67042) adds "(3 matches, showing the
first)" after a model said "not found" three times on a line with three matches.
[#67060](https://github.com/anomalyco/opencode/pull/67060) caps grep output at 50 KB on whole
matches.

inber's file tools never cut a line (`tool-store/tools/fs.go:83-146`), but inber then cuts every
tool result over 1,000 estimated tokens to its first 2,000 and last 800 bytes
(`session/truncate.go:58-95`, `:98-131`) and puts `[... truncated N tokens ...]` between them, on
lines of its own inside the content (`session/truncate.go:123-130`). Measured 2026-11-28 with a
throwaway test, one 10,006-byte line with a marker word in the middle: a ranged `read_files` of
that line comes back as 2,835 bytes without the word, and so does an `rg` hit on it through
`shell_commands`, for agent names `coder` and `orchestrator`; `project` and `run` get all of it.
So both of opencode's failures apply. A search reports a hit the model cannot see, and no
`read_files` call returns the middle of a line over 4,000 bytes, because offset and limit count
lines. The marker sits where file text was, and nothing stops a `write_files` call from carrying
it back into the file (no check for it in `tool-store/tools/fs.go`).

- **What inber should consider:** this is open todo `b8df006b-3ed1-46ea-bdf4-6c64b9420af6`
  (a file read is cut after the read cache records it as whole), with two costs that todo did
  not have: the ranged read it names as the way to the middle does not work for a long line, and
  the marker can be written back. The measurement is appended there. A fix has to decide whether
  the cut leaves `read_files` alone, whether a cut may land inside a line at all, and whether a
  search result gets a window around the match instead of a head and a tail. No new todo.

**Screened, nothing new to inber:** #66931 (a broken MCP server config fails only that server):
inber refuses the whole session and names the server (`server/session_mcp.go:49-65`, `:86-111`),
which is its fail-loud choice. #67051 (agent id from a `name` field), #66923 and #66915 (MCP
sign-in state, MCP SDK out of startup), #67018, #66867, #67026, #67023, #66954 (MCP tests,
machine links, workerd): no counterpart.

## 2026-11-29: some models send no headers for almost five minutes, and inber's second route allows two

[#67243](https://github.com/anomalyco/opencode/pull/67243) raises opencode's wait for response
headers from 5 to 10 minutes for the Gemini and DeepSeek model families, on any provider that
serves them. Its measurements: a Gemini model at medium thinking sent no headers for 285.7 s on
a large tool call on Vertex, and for 279 to 288 s on AI Studio; DeepSeek holds a queued request
open for up to 10 minutes before it starts; the OpenAI and Anthropic SDKs both default to 10
minutes. opencode's wait between stream chunks stays at 15 minutes and it sets no limit on the
whole request.

inber sends google, openrouter, ollama and unnamed providers through one client built with
`http.Client{Timeout: 120 * time.Second}` (`agent/openai.go:44-45`; routed at
`agent/clients.go:143-150`), and OpenAI's Responses route through the same constructor
(`agent/clients.go:140`). That number bounds the whole request, and this route does not stream
(`engine/turn_openai.go:149`), so the headers arrive only when the reply is complete. The Gemini
call opencode measured would be cut at 120 s on inber, on every try.

- **What inber should consider:** this is open todo `69f05f89-f755-4772-88fc-472d333ea1f9` (the
  120 s is a whole-request limit, and the per-model timeout inber computes is discarded at
  `engine/turn_execute.go:18`). The todo had cline's Ollama cold start as its one outside
  number; these are three more, and they are appended there. They bear on its choice: the
  5-minute ceiling of inber's own computed timeout (`engine/failover.go:81-92`) is under what
  opencode now allows these two families for headers alone. No new todo.

**Screened, nothing new to inber:** [#67091](https://github.com/anomalyco/opencode/pull/67091) (a
whole-file write now takes the lock an edit takes, so the preview a user approved cannot go
stale): inber runs the tool calls of one reply in order (`agent/agent_run.go:434`), shows no
preview to approve, and its file tools belong to tool-store.
[#67223](https://github.com/anomalyco/opencode/pull/67223) (a hook that replaced a tool error
with a plain object crashed the call): inber's hooks are typed Go functions that return a string
(`agent/agent.go:224-232`). [#67075](https://github.com/anomalyco/opencode/pull/67075) (a script
that stops on a tool error names the failed call and says the earlier calls ran): inber's `then`
chain already reports which half ran and which did not (`agent/chain.go:268-277`, `:484-530`).
#67135 (a regenerated title is told the current one), #67194 (one memory folder for all
projects), #67053 (gzip to opencode's own gateway), #67038, #67164, #67211, #67202, #67039
(remote instruction files, pooled MCP streams, sandbox, workerd, remote shells): no counterpart.

## 2026-11-30: an MCP server's instructions and its lost connection, against inber's MCP client

Two opencode changes to its MCP client, each with a measurement.
[#67382](https://github.com/anomalyco/opencode/pull/67382) passes on the `instructions` an MCP
server returns from `initialize` for servers attached at run time, which it had dropped. With
the text missing, a model used a desktop PDF app's tools on 0 of 17 everyday PDF requests and
reached for pypdf or qpdf; with the same text in `AGENTS.md` it used them on 15 of 17.
[#62756](https://github.com/anomalyco/opencode/pull/62756) keeps a server's last tool list when
its connection drops and reconnects once on the next call that needs it, with a 1 s to 10 s
backoff and no background retries. Before it, a drop removed the tools and told the model so,
and their return told it again with every signature: 391 removal notices in 62 sessions over 14
days of one local database, most of them for tools that came back.

inber's client, read today:

- It throws the `initialize` result away (`tools/mcp/client.go:281-282`, `_ = initResp`), so a
  server's instructions never reach the model. Measured on this host: the bridge's own MCP
  server returns `capabilities`, `protocolVersion` and `serverInfo` and no instructions, so
  nothing is lost today.
- It reads one page of `tools/list` and never looks for `nextCursor` (`:290-303`). The same
  server lists 3 tools on one page, so nothing is lost today.
- Its tool list is fixed when the engine is built (`server/session_creation.go:232`), so a
  dropped server changes nothing the model sees and the prompt cache holds, which is the
  half opencode had to add. But nothing restarts a server that died: each call fails
  (`server/session_mcp.go:149-157`) until the caller resumes the session
  (`server/api_bridge.go:603-608`). How often llm-bridge does that was not measured.

- **What inber should consider:** read `instructions` at `tools/mcp/client.go:282` and decide
  where a server's own text may go. It is text from outside the session, so it wants the same
  care as a tool result, and anything put in the system prompt has to stay byte-stable or the
  cache breaks. Do this before the first server that sends instructions is given to an inber
  session; opencode's 0 of 17 is what the gap costs then. Follow `nextCursor` in the same
  change. No todo: neither gap is live on this host, and the restart question needs the
  resume rate first.

**Screened, nothing new to inber.** codex
[#64810](https://github.com/openai/codex/pull/64810) (a hook that rewrites a tool's input voids
the approval given to the original): inber's gate and its tool are handed the same string
(`agent/chain.go:445`, `:466`) and no hook can rewrite it.
[#64781](https://github.com/openai/codex/pull/64781) (one command's approval prompt paused a
sibling's timeout): inber runs the calls of one reply in order (`agent/agent_run.go:434`).
[#64829](https://github.com/openai/codex/pull/64829) (a read-only profile fell back to writable
on a second cold resume): inber records the mode and puts it back on a rebuild
(`guard/state.go:131-152`, `server/session_creation.go:456`), and an unreadable mode restores as
Observe. [#64785](https://github.com/openai/codex/pull/64785) (an injected correction overtook
the task it corrected, and queued ones were lost on shutdown): the admission order of an
injected message is open todo `5320b48f-3ddb-472d-b740-747211b78aab`. #64804 (the model named
on each usage record): nearest is open todo `79e0551c-d08c-4b12-b9ed-6c3306d35542`. goose
[#11551](https://github.com/aaif-goose/goose/pull/11551) (a reply that spent its whole output
budget on reasoning is reported as that): inber already ends such a turn with an error and
stores nothing when the reply has no text (`agent/agent.go:614-622`,
`agent/output_limit_reply.go:35-39`); the budget that causes it is open todo
`79b8f9e5-8ba8-4578-8fb8-ede0e6f7615c`.
[#13788](https://github.com/aaif-goose/goose/pull/13788) (a buffered tool call was dropped when
a chat-completions stream ended on `[DONE]` with no finish reason): inber's one stream reader
on that side collects each call as its item finishes and fails a stream with no completed event
(`agent/codex_subscription.go:313-350`). Claude Code 2.1.333: a stopped reply that ran again
when a background notice was queued behind the stop is the shape of open todo
`27dcb8e6-8844-41ef-8960-85feee45ae9d`; a first prompt that waited 10 minutes on a slow
`git status` and now waits 30 s is open todo `08f50e1f-5f63-4cbb-a942-985f7ca16d9d` (inber's
git helper has no deadline); a call to a silent language server now gives up after 60 s, and
inber's MCP wait already gives up after 30 s (`tools/mcp/client.go:54`, `:381-391`). opencode
#67226, #67098, #67421 and #67365 (quiet script children, denial reasons for nested callers, a
field rename, archived sessions): no counterpart or already recorded at 2026-10-29.

## 2026-12-04: the model can cancel what it started, and inber's steer tool names a tool that is gone

[#68207](https://github.com/anomalyco/opencode/pull/68207) adds a `cancel` tool, behind a
flag. Until now only the person could stop background work, and the PR says what models did
instead: one made a script's config read-only so the script would crash. `cancel({ids})` takes
the id of a script, shell or sub-agent of the calling session and answers one line per id
(cancelled, already finished, or no such running work, which is also the answer for another
session's id). A sub-agent is stopped as a tree: mark it stopping, cancel each session's jobs,
interrupt, wait for idle, and repeat until nothing new has started, and a stopping session's
report is dropped, so "this call's result is the last word on it".
[2612.04803](https://arxiv.org/abs/2612.04803) measured the same gap in sandboxes on
3 December: every one of six creates cancelled after the backend accepted them and before the
id came back kept its container past 30 seconds, while all 12 stops by a known id removed it.

inber, by the code: a model can start a child (`spawn_agent`) and send it text (`steer_agent`)
and cannot stop it. Only the HTTP stop can, and its cascade reads the child list once
(`server/session_management.go:82-99`). The two faults opencode's loop and dropped report guard
against are both open here: a child stopped before its turn starts runs the whole turn (todo
`7de193b1-9446-46fc-bebc-869375261ed8`), and a stopped child's result starts its stopped parent
again (todo `27dcb8e6-8844-41ef-8960-85feee45ae9d`). A child's own bound is its timeout, five
minutes unless the caller sets one (`server/spawn.go:23`, `:324-327`), and that deadline does
reach the turn (`server/session.go:136-142`).

Found while reading the counterpart: `steer_agent` tells the model to take `session_key` "from
spawn response or sessions_list" (`server/spawn_tools.go:26`). No agent holds a `sessions_list`
tool (`server/agent_tools.go:10-31`; `server/workspace_tools_test.go:459-462` asserts it is
gone). A non-orchestrator's only source is the key in the spawn reply
(`server/spawn_tools.go:143-144`), since `agents_status` prints no session key
(`server/status_tools.go:55-76`). Filed as todo `5bb7f050-3e10-441b-a866-4ac785f04181`.

- **What inber should consider:** fix the two stop todos before giving a model a cancel tool;
  a cancel that can be undone by its own child's report would tell the model something false.
  When one is built, opencode's contract is the part to copy: ids only of the caller's own
  children (the same check todo `ceedbf75-fe23-43a2-aa2f-5fb90a5f67cd` wants for `steer_agent`),
  one result line per id, and no later report from a cancelled child.

**Screened, nothing new to inber.**
[#68086](https://github.com/anomalyco/opencode/pull/68086) and codex
[#65680](https://github.com/openai/codex/pull/65680) (a tool catalog that lists names only and
leaves the rest to search) are in `docs/papers/2026-12-harness-research.md`, entry 5.
[#68184](https://github.com/anomalyco/opencode/pull/68184) (a shell call's `cwd` was dropped as
an unknown key and the command ran in the wrong checkout; 30 of about 15,000 scripts, all from
Opus models): inber's server tools also decode into a struct and ignore unknown keys
(`server/spawn_tools.go:105-114`), so `timeout` for `timeout_seconds` would give a child the
default five minutes with no error. No such call was looked for in inber's logs, so no todo.
(Looked for on 2027-01-01: none of 119 stored `spawn_agent` calls sent a name the tool did not have at the
time. 11 `shell_commands` calls did; see `docs/papers/2027-01-harness-research.md`, entry 1.)
[#68162](https://github.com/anomalyco/opencode/pull/68162) (the placeholder "(no output)" was
stored as the command's output): inber writes its placeholder only in the display line
(`engine/display_tools.go:149`). [#68182](https://github.com/anomalyco/opencode/pull/68182)
(thinking blocks with an empty signature were dropped on later turns): inber strips thinking
only after the API rejects a signature (`engine/turn_execute.go:45-47`,
`conversation/repair.go:229`); not tried against a gateway that sends empty ones.
[#68232](https://github.com/anomalyco/opencode/pull/68232) (a schema answer called beside
other tools in one step): inber's schema path offers one forced tool
(`server/oneshot_schema.go:54-68`). #68229, #68198, #68067, #68228 and #68230: no counterpart.

## 2026-12-05: an MCP result that is not text or an image reaches inber's model as an empty success

[#68361](https://github.com/anomalyco/opencode/pull/68361) and its follow-up
[#68390](https://github.com/anomalyco/opencode/pull/68390): an MCP file result typed
`application/pdf;name=Report.PDF`, or an image typed `IMAGE/PNG`, matched none of the exact
types opencode's capability check knows, so it went to a text-only model as-is and the next
request failed (`OpenAI Chat does not support media type …`). The fix classifies media by the
bare, lowercased type in every place that reads one.
[#68357](https://github.com/anomalyco/opencode/pull/68357): a server that is gone for good (a
missing command, a URL that answers 404 or 410) kept its saved tools for up to 30 days and was
retried forever; now it is marked failed and its tools leave the prompt.

inber, read and measured today:

- The type half is already safe. A tool's image is typed by its bytes, not its label
  (`agent/tool_result_images.go:65-78`), so a label with parameters or capitals goes out as the
  bare type with a log line, and bytes of a type no provider takes are withheld with a note.
- Every other kind of MCP content is lost with no trace. `CallTool` decodes only `type`,
  `text`, `data` and `mimeType` (`tools/mcp/client.go:439-447`) and its switch has a case for
  `text` and one for `image` and no default (`:459-480`). A throwaway test fed the client three
  replies, one embedded text resource (`{"type":"resource","resource":{…,"text":"the report
  body"}}`), one `resource_link` and one `audio` block: each returned `output=""`, `err=nil`, and
  logged nothing. The model is told the tool succeeded and said nothing. The 2026-08-03 note in
  `docs/comparisons/dexto.md` called this package unreachable; `server/session_mcp.go` has
  started every inber session's MCP servers through it since 2026-10-29. The bridge's own MCP
  server (measured 2026-11-30, above) returns text and images, so nothing on this host is known
  to have lost a result; the other servers tool-store may give a session were not checked.
  Filed as todo `c4ed34eb-95ed-41d2-9b2d-eadd5c7b91a3`.
- The gone-server half does not apply. Session servers start all or nothing
  (`server/session_mcp.go:84-110`), and a tool missing after a restart stays in the fixed tool
  list, fails when called, and is named in the log (`:160-188`). Nothing retries in the
  background.

- **What inber should consider:** give `CallTool` a default case before a server that returns
  resources reaches an inber session, so an unread kind of content says what it was rather than
  vanishing. What each kind becomes is the fix's choice: an embedded text resource can carry
  its text, and a blob, an audio clip or a link can at least be named by type and URI, the
  metadata rule from goose #11941 in `docs/comparisons/goose.md`, section 4.

## 2026-12-06: a follow-up sent to a child that just finished starts a new run

[#68568](https://github.com/anomalyco/opencode/pull/68568): a `subagent` call to a child whose
last step had just ended saw the child as still active and joined the run that was finishing,
so the follow-up's job was never tracked and the parent never got its report. Now the call
waits for the old run to settle and then starts a new one.

inber, read today: a child stays in the live map, idle, after its task
(`server/spawn.go:349-470` releases nothing), so `steer_agent` reaches it. `Session.deliver`
finds no turn running and appends the message to `pendingMessages`
(`server/session.go:309-316`), nothing starts a turn, and the tool tells the parent "It will be
delivered at the start of that session's next turn" (`server/spawn_tools.go:56`). No turn comes
unless someone else writes to the child, so the parent waits for a report that never arrives.
The race opencode fixed cannot happen here, because the status test and the queue append are
one act under `s.mu`; what is left is that a queued message starts nothing.

- **What inber should consider:** this is decision 3 of open todo
  `5320b48f-3ddb-472d-b740-747211b78aab` (should a queued message start a turn). opencode
  answers it yes for a follow-up to a child. In inber the narrow version is `steer_agent` on an
  idle child: start a turn and report its result as `deliverResult` does, refuse with "the child
  has finished", or leave it queued and say so honestly. Which one is that todo's choice. No new
  todo.

## 2026-12-08: a memory pass that kept only the head of each message, and an assistant message with nothing in it

[#67230](https://github.com/anomalyco/opencode/pull/67230) fixes four faults in opencode's
daily memory pass. One is inber's too: a message over 4,000 characters was cut to its head, so
the assistant's conclusions were lost. It now keeps the first 1,500 and the last 2,500.

inber, measured today, keeps far less. Its extractor runs after every turn and is on by default
(`engine/turn_postprocess.go:33-44`). The prompt is capped at 500 estimated tokens, the
instructions alone come to 394, and the 106 left become 424 bytes
(`conversation/extract.go:64-70`), while only an exchange of about 600 bytes or more is read at
all (`:43`). So every exchange the extractor reads is cut to its first 424 bytes, request first.
In a throwaway test against a fake API, a 63-byte request with a 982-byte reply arrived as 427
bytes holding 342 of the reply and not its conclusion; a 536-byte request arrived with none of
the reply. The 16 extraction memories on this host, all from the evening of 4 April (Pacific),
read as requests ("User reported a bug where the usage page on the dash is displaying blank and
needs investigation and fix"); none records what was found. Filed as todo
`74f1f1fb-f857-488b-8680-6fbb8073b9fc`.

[#69017](https://github.com/anomalyco/opencode/pull/69017): Workers AI refuses an assistant
message whose `content` is `null`, so there the step after every tool call failed. opencode now
sends `""`.

inber's chat-completions route sends a message with even less in it. The converter drops
Anthropic-made tool calls and their results (`agent/openai_conversion.go:115-118`, `:152-155`)
and keeps the assistant message whatever is left (`:132-141`). Run today on a session that
called one tool on Anthropic: five messages went in and four came out, the second
`{"role":"assistant"}` with neither content nor tool calls, the third another assistant
message. OpenAI's reference makes `content` required unless `tool_calls` is present; no
provider's answer was measured. The Responses route drops such a message
(`agent/codex_subscription.go:172`), and todo `b0f47ede` fixed the same shape going the other
way. Filed as todo `d065cd98-53ef-4f2f-8f50-9f2c1fd6ea33`.

[#68824](https://github.com/anomalyco/opencode/pull/68824) names refusals for too many images or
PDFs, and five more ways providers word a refusal for size in bytes, and recovers from both by
trimming the oldest media. Run today through inber's two classifiers (`agent/agent.go:111-160`):
two of the five byte wordings match, and none of the three image or PDF count wordings tried
("too many images in request (max 32)", "Image count exceeds limit: 101 (max: 100)", "Too many
PDFs in request: 6 > 3") matches either, so such a refusal takes the default branch and is
recorded as a fault of the model.
Evidence for open todos `70ae784b` and `1afb11bd`; no new todo.

- **What inber should consider:** each filed todo leaves its choice to the fix: how large the
  extraction budget is and which part of an exchange it keeps; whether the empty message is
  dropped, marked, or replaced by the tool pairs as text. For #68824, add the count wordings
  only together with what todo `1afb11bd` decides to do with the images: naming the refusal
  stops the model being marked down, but with nothing shed every later turn fails the same way.

## 2026-12-09: a reply the model did not finish is an error, and a setting a model rejects is not sent

[#69259](https://github.com/anomalyco/opencode/pull/69259): opencode's `ai.text` returned only
the answer's string, so an answer cut off at the output limit or stopped by a content filter
looked the same as a whole one. It now fails with a typed error that says which stop it was
and carries the partial text.

inber handles the first stop and not the second. A reply cut off at `max_tokens` keeps its
text with a notice, sets `Incomplete` and returns a typed error (`agent/agent.go:616-623`). A
reply that stops with `refusal` is appended to the transcript first (`agent/agent.go:626`) and
only then fails as `unexpected stop reason: refusal` (`:654`). Run today in a throwaway test on
the scripted stream of `agent/empty_reply_test.go`, one tool round and then a refused reply: a
refusal before any output left an assistant message with no content blocks in the transcript;
a refusal after part of a sentence left the fragment as an ordinary message; a refusal after a
tool call left a call that never ran. `result.Text` stays empty and `Incomplete` false in each
case. `RunTurn` does not take the message back (`engine/engine.go:259-323`), the next turn adds
a user message after it (`engine/turn_prepare.go:47-54`), and the repair that drops an empty
message runs only when a session is loaded (`session/resume.go:131`,
`server/session_creation.go:257`, `engine/engine_new.go:179`). The repo's own comment says the
Messages API refuses a conversation with an empty assistant message in the middle
(`agent/empty_reply.go:16-19`), so after one refusal before output each later turn of that live
session should fail until it is reloaded. That last step was not measured against the API. Not
seen live: none of the 314 requests in the request log, which ends on 31 October, stopped with
`refusal`. Filed as todo `08ed012c-21ff-4dc4-a545-9f27d7b93c12`. Open todo `6b4a9ab5` covers
how the same error is recorded against the model's health, and not the transcript.

[#69016](https://github.com/anomalyco/opencode/pull/69016): a model that rejects a sampling
temperature failed the whole request with a 400 when a caller set one. The catalog had a flag
for it that nothing read. The request now leaves out `temperature`, `topP` and `topK` for such
a model.

inber sends no sampling setting on any route, so that fault is absent. The same fault is
present in the thinking setting. A budget above zero always goes out as
`thinking: {type: "enabled", budget_tokens: N}` (`agent/agent_run.go:92-98`). Anthropic's
reference lists that form as removed, a 400, on Opus 4.7 and the models after it (Opus 4.8, 5
and 5.5, Sonnet 5 and 5.5, Fable 5), and as deprecated on Opus 4.6 and Sonnet 4.6. That was
read in the reference and not measured against the API. So an agent with a thinking budget, or
a session set to effort `medium` (`server/api_bridge.go:1029-1050`), would fail every turn once
it is pointed at one of those models. Not live today: the one agent configured with a budget
runs Sonnet 4.6. No new todo, because open todo `c0947fcd` names this block for the zero-budget
case and asks where a model's thinking mode should be recorded, and `79b8f9e5` covers a budget
above `max_tokens`. This is a third way the same block is wrong, and one answer covers all
three.

[#69149](https://github.com/anomalyco/opencode/pull/69149): GitHub Copilot answers a body it
could not read in time with a 408, "Timed out reading request body. Try again, or use a
smaller request size.", and opencode sent the same bytes again without end. It now classes
that as too large and trims older media. Run today through `IsRequestByteSizeLimitError`
(`agent/agent.go:178-199`): no match, since the wording has "request size" and neither
"exceed" nor "too large". inber does not call Copilot; the wording is one more for open todo
`70ae784b`.

- **What inber should consider:** todo `08ed012c` leaves to its fix whether a refused reply is
  stored at all, and whether the message that drew it stays. For the thinking setting, settle
  `c0947fcd` before any agent's model moves past Sonnet 4.6: which mode a model accepts
  (a budget, adaptive, or none) has to come from the model's record, as opencode's sampling
  flag now comes from its catalog.

## Harness-watch — 2026-12-10 ([#69535](https://github.com/anomalyco/opencode/pull/69535)): a failed tool result was never cut

opencode cut a successful tool result at 2,000 lines and sent a failed one whole, so a
2,400-line MCP error reached the model in full. inber cuts both the same way: the error path
calls the same hook (`agent/agent_run.go:520`), and the session's cut ignores `isError`
(`session/session_logging.go:64-73`). Nothing to do; recorded so a later run need not check
again.

## Harness-watch — 2026-12-12 ([#70023](https://github.com/anomalyco/opencode/pull/70023)): the last step keeps its tools, so it keeps its cache

On a step-capped agent's last step opencode sent `toolChoice: "none"` and a 16-line prompt.
Changing `tool_choice` drops Anthropic's cached message prefix, so the longest request of the
turn paid a full cache write, and `none` also blocked a scripted child's `structured_output`.
The fix sends the same `tools` and `tool_choice` as every earlier step, adds one plain line ("This
is your last step: tools won't run"), and refuses any tool call on that step without running it.
inber does worse than the old opencode: its forced-summary request drops the tools block
altogether (`agent/agent_run.go:88-90`), which misses the cache from the very first byte. That is
open todo `8754300f`, and #70023 is one tested answer to the choice it leaves open.

Checked the same day, with no fault in inber: #70156 (a `tool_choice` sent with no tools is a
400; inber's OpenAI-shaped routes never send `tool_choice`, by grep), #70202 (cache writes priced
at the wrong lifetime; inber asks only for the default 5-minute entry and prices it at 1.25x,
`session/timeline_cost.go:53`), #70196 (no cache marker on a `tool_use` block; inber marks
`text`, `tool_use` and `tool_result`, `agent/agent.go:757-774`, and its images sit only inside a
`tool_result`), #69692 (MCP schemas sent in different key orders from a saved and a live listing;
inber decodes each schema into Go maps, which encode with sorted keys).

- **What inber should consider:** when `8754300f` is decided, keep the tools block and the tool
  choice exactly as the turn's earlier calls sent them, and refuse a call on the last step in
  code, rather than withhold tools to stop the model calling one.

## Harness-watch — 2026-12-14 ([#69198](https://github.com/anomalyco/opencode/pull/69198)): 1M Claude models compact near 367k, not 850k

opencode compacted at its window less 15%, so a 1M Claude session ran to 850k before it was
summarized. The PR lowers those models' window to 432k, which puts compaction at about 367k,
the point the PR says Anthropic's own default uses for its 1M models. Its data, from one heavy
user over 60 days, almost all `claude-opus-5-5`: 19% of steps sat above 367k and carried 52% of
the cost, 6% of sessions ever passed 367k and carried 74%, and auto-compaction fired at an
average prompt of 823k. It estimates 44% off a long session, against compacting 2.6 times as
often.

inber is far below that today, for a reason that no longer holds. It caps every Anthropic window
at 200k (`agent/models.go:48`, applied at `:115-124`) on the belief that a larger request needs
the long-context beta and costs more above 200k. Anthropic's context-windows page, read on
2026-12-14, says: "For every model with a 1M-token context window, 1M is the default: you don't
need a beta header", billed at standard prices except on Claude Haiku 5.5, which costs more
above 100,000 tokens. The window reaches inber's routine pruning in one place: the check before
each request prunes when the estimate passes half the window (`engine/build.go:121`,
`conversation/manage.go:239`), so about 100k today; the retry after a context-length error also
prunes to half the window (`agent/agent_run.go:218`). The rest does not follow the window: the
emergency flush fires at twice a fixed 50,000 budget (`engine/lifecycle.go:186`,
`conversation/manage_config.go:55`), and the head-drop counts messages (`engine/build.go:134`).
Lifting the cap as it stands would move that one check from 100k to 500k, past the point
opencode's data shows the money goes, and leave the others where they are.

- **What inber should consider:** the decision in open todo `52c9b341` is now about cost and
  quality, not what the API allows. Whoever decides it should set the prune point on its own
  rather than let it follow the window: opencode's 367k, from measured spend, is one tested
  answer, and Haiku 5.5's 100k price step argues for a per-model number.
- **A defect found on the way, filed as todo `b19d2b9e`:** the PR prices opus-5-5 cache reads at
  $0.20 per million. Anthropic's pricing page, read the same day, prices cache hits at 0.05x
  base input on Opus 5.5 and Sonnet 5.5 and at 0.025x on Fable 5.1 and 5.2. inber prices every
  cache read at 0.1x (`session/timeline_cost.go:52`), the function every cost figure and the
  MaxCost cap pass through. With model-store's stale base price for Opus 5.5 ($5 against $4,
  todo `7ff2863a`, outside inber), inber computes $0.50 per million cached tokens where the
  bill is $0.20.

Checked the same day, with no fault in inber: #70665 (a long shell result cut so that its exit
code went; inber's shell tool, now in llm-bridge-server's `internal/agents/tools/localtools/shell.go:101-106`,
adds the exit line before it cuts and keeps the tail), #70869 (MCP web search decoded each
`data:` line alone; inber's MCP client is stdio only, and its one SSE reader takes `data:` with
or without a space and fails loudly on an event it cannot decode, `agent/codex_subscription.go:300-310`),
#70867 (backslashes in Unix filenames read as separators; inber has no search tool of its own).
Read and not checked against code: #70814 and #70824 (a Persistent mode's instructions kept as
an instruction entry that survives compaction, and its deadline and clock reminders, for one
OpenAI model), #70876 (patch context matched after NFC normalization), #70868, #70887 and #70811.

## Harness-watch — 2026-12-15: compaction timed to the cache, a summary budget shared with reasoning, and a sub-agent that prompts its parent

**Compaction before the cache lapses** ([#71266](https://github.com/anomalyco/opencode/pull/71266),
with #71282 and #71285). For a top-level session of 200k input tokens or more, opencode now
prepares a summary while the session sits idle and applies it when the user returns. With no
known cache lifetime it prepares at 54 minutes and applies after 60. When Anthropic or OpenAI
reports a cache-write lifetime, or the user sets one, it starts at 90% of that lifetime. It skips
lifetimes under 30 minutes and sessions with background work, and it says plainly that an unused
summary still costs tokens. It is off in releases and on in dev builds, to measure cache hit
rates. #71285 fixes the sibling warming job, which pinged at minute 27 of a 30-minute window that
the cache already covered.

- **What inber should consider:** nothing to build now, and the reasons are worth keeping. The
  trick pays only when the summary request reads the session's cached prefix and the cache
  lives long enough for an idle timer to fire inside it. inber has neither. Its summary call is
  a fresh prompt with the transcript pasted in as text (`conversation/summary_generation.go:73-88`),
  every breakpoint has the 5-minute lifetime (`docs/papers/2026-12-harness-research.md`, entry
  14), and it summarizes at the start of the next turn (`engine/turn_prepare.go:66`), after the
  gap, on a message count (`conversation/summarize.go:13-15`). If inber moves to the 1-hour
  lifetime, the rule to take is when to compact: before the cache lapses, not on the first
  prompt after it. No todo.

**A summary budget shared with reasoning** ([#71162](https://github.com/anomalyco/opencode/pull/71162)).
opencode gave its Claude Agent compaction a 32k output budget, and "reasoning can use that up
before Claude writes the summary"; it now lets Claude Code choose. inber gives its summary 800
or 1024 tokens (`conversation/summarize_config.go:44`, `:51`, `:58`), sends no `thinking` field
(`conversation/summary_generation.go:80-88`), and runs it on the session's own model
(`conversation/summarize.go:58-61`). Anthropic's docs, read today: "On Claude 5 and later models
and Claude Mythos Preview, thinking is already on and needs no configuration", and "`max_tokens`
is a hard cap on total output for the request, thinking and response text combined." So on a
Claude 5 session the summary gets what the thinking leaves. The code has a branch for each
result: a summary cut off at the cap is exchanged for the older turns anyway
(`conversation/summarize.go:63-69`), and a reply with no text fails (`summary_generation.go:117-119`),
is dropped (`engine/turn_prepare.go:66`) and is tried again on every later turn.

- **What inber should consider:** filed as todo `36eeea47-8fc9-49a5-a356-376feffa9cba`. How
  much of the cap thinking takes was not measured: the call that would show it, the same
  request through inber-server's `/api/oneshot`, could not be made that day, and the todo says
  why. The fix cannot simply send `disabled`: the same docs say Sonnet 5.5, Opus 5.5
  and the Fable models reject it with a 400. It shares its first decision, where inber learns a
  model's thinking mode, with todo `c0947fcd`.

**A sub-agent that prompts its own parent** ([#71074](https://github.com/anomalyco/opencode/pull/71074)).
opencode's cross-session prompt tool refused only targets that had a parent, so a sub-agent
could send its top-level parent a user-role prompt and the parent ran a turn on it. The tool now
walks up from the caller through each parent and refuses when it reaches the target. inber's
`steer_agent` does not know its caller (`server/spawn_tools.go:15`, `:48`) and `Inject` delivers
to any key it finds (`server/session_management.go:110-117`).

- **What inber should consider:** added to open todo `ceedbf75`, which already names that line
  for provenance. Reach is a second decision: a label saying who wrote the text does not settle
  whether a child may write to its parent outside its final result. No new todo.

Checked the same day, no fault in inber: #71245 (a child whose final report failed to publish
stayed "running"; it is retried once, then settled in its own transaction; inber's nearest are
todos `c96de327` and `cbfe6444`), #71268 (one permission rule the client could not parse dropped
every rule of that agent, `deny` included; inber has a mode, not a rule list, and its empty mode
is todo `9eeba694`), #71151 and #71135 (an unknown Claude window falls back to 1M; inber's cap is
todo `52c9b341`). Read by title: #71173, #71261, #71235, #71237, #71229, #71009, #70513.

## Harness-watch — 2026-12-20 ([#73539](https://github.com/anomalyco/opencode/pull/73539)): an empty stop is nudged twice, then fails

When a step ends with `finish: "stop"` and nothing visible (no non-blank text, no tool call),
opencode now sends a continuation nudge and tries again. The third empty stop in a row fails
the step as `empty-response`. The count resets on user input or on any visible output, and
survives a resume. Issue #55378.

inber made the other choice, on purpose: `ErrEmptyReply` ends the turn, nothing is retried, and
the empty reply is not stored (`agent/empty_reply.go:10-29`, `agent/agent.go:608-611`). Its
comment says Anthropic documents the empty `end_turn` "as ordinary". Anthropic's stop-reasons
page, read today, says more than that. It names two causes, both the caller's. The first is
"Adding text blocks immediately after tool results (the history then shows user text after
every tool result, so Claude ends its turn to follow that pattern)". Its fix is to send no text
after tool results, and only "as a last resort" to "add a continuation prompt in a new user
message". inber appends text after tool results in three places: a mid-turn message from the
user or a finished sub-agent (`agent/agent.go:542-557`), the budget notice that asks for a
summary (`:561-582`), and post-write hook output (`:644-648`). The hook output never reaches
that line today, because the hook still matches only the old tool names
(`engine/workflow_hooks.go:109`, todo `af237d64`).

- **What inber should consider:** fix the message shape before adding a retry. A steer or a
  sub-agent result could go in a user message of its own once the tool loop returns, which is
  the split todo `b3ef9c69` already asks for on other grounds. If `af237d64` brings the hook
  back, its build-and-test output belongs inside the write call's own tool result, or at the
  end of the turn, not as text after the results on every write. A bounded nudge like
  opencode's is the fallback. A fix has to decide whether a nudge in the transcript counts as
  "words the model or the user never wrote", the reason the comment gives for not retrying.
  How often inber gets an empty reply was not measured; inber-server has taken no request
  since 2026-10-31. Added to `b3ef9c69` and `af237d64`; no new todo.

Also from the 133 commits between the last run and the report's oldest (listed with `gh api`):
#73580 reverts #71301, whose prompt told agents to use the question tool for user decisions,
after one report went from no questions a day to nine by midday. Every other title was desktop,
web, TUI, terminal, perf, chore or docs.

## Harness-watch — 2026-12-21 ([#74413](https://github.com/anomalyco/opencode/pull/74413)): idle compaction removed, on measured cost

opencode has deleted the idle compaction that #71266 added (the 2026-12-15 section above). Its
pull request says a replay of past sessions and an audit of its cache records showed the savings
"collapse under the 30m TTL gate and are heavily skewed toward automated and multi-day sessions,
while most interactive sessions break even or lose money." The flag was opt-in and unused.
Compaction prepared in the background near the size threshold stays.

- **What inber should consider:** drop the plan the 2026-12-15 section left open, that if inber
  moves to the 1-hour cache lifetime it should compact before the cache lapses. The one harness
  that built it measured no gain on interactive sessions. The case still standing is a long
  unattended session, such as an orchestrator that waits on children; measure it on that kind
  of session before building anything. No todo.

Also read: #74387 (Chat Completions history for strict chat templates: two user messages in a
row merged, and parallel calls that all arrive at `index: 0`). inber's chat-completions route
does not stream (the 2026-12-18 run), so the second cannot happen, and the first matters only
for a server that enforces strict roles. inber sends OpenAI to its Responses endpoint, and its
chat-completions providers are Google, OpenRouter and Ollama (`agent/clients.go:135-144`); the
Ollama entry is unreachable (open todo `7ec4c2da`).
#73743 (ACP quota errors), #74358, #74258 and #74246 were read and do not apply.

## Harness-watch — 2026-12-23 ([#75467](https://github.com/anomalyco/opencode/pull/75467)): the harness, not the summarizer, records which children are running

A compaction checkpoint in opencode now always lists the session's active subagents and running
background jobs. The harness collects them when the compaction lands, and the prompt tells the
summarizer not to repeat them. Until now this sat behind a flag (#65136).

inber's summarizer is told nothing about running children, and the transcript it reads has often
lost them already. A parent reads its child's session key in one place, the `spawn_agent` reply,
and pruning replaces that reply with `[spawn_agent: dropped - too old, 211 bytes]`. Measured on a
copy of the conversation package: the key is gone at the start of the next turn once the spawn
was followed, in its own turn, by 7 more tool calls for the orchestrator role, 9 for the default,
19 for a coder and 24 for a tester. The drop age counts user-role messages, and every batch of
tool results is one (`conversation/staged.go:187-197`), so one busy turn is enough. The summarizer
then sees `[tool_use: spawn_agent]` and the marker (`conversation/message_utils.go:164-171`). The
orchestrator still gets the live session list every turn (`server/session_context.go:99-140`).
Any other parent does not, and can no longer steer a child that is still running. The child's
result does arrive, with agent, key and task, so the loss lasts only while the child runs.

- **What inber should consider:** let the server supply the list of running children, at
  compaction or on each turn, to every session that has any. That needs no list of tools exempt
  from pruning. Added to open todo `a2c15e2d` with the measurement and a correction to one of its
  lines; no new todo.

**[#74327](https://github.com/anomalyco/opencode/pull/74327): a write's result carries its diff.**
Reading inber's nearest counterpart, the result block a parent gets from a finished child, found a
defect. The block ends `Actions: merge(workspace_id) | reject(workspace_id) | fix(workspace_id,
instructions)` (`server/spawn_delivery.go:76`). No tool has those names, `fix_workspace` also needs
an `agent`, and only the default agent holds the real tools (`server/agent_tools.go:23-31`), while
the line goes to every parent. Filed as todo `3dc809c5-9bd8-4943-a5bf-23d0e4b1a7cb`.

Checked, no fault in inber: #75447 and #74845 (a tool call run, or made up, from a reply that was
cut off). inber runs tools only after the whole reply is in and only when it stopped with
`tool_use` (`agent/agent.go:638`); a stream that ends early is open todo `2b6cb49e`. #75516 (MCP
schemas whose key order changes between listings): Go writes map keys in sorted order. #69806 (shell
blocks in command arguments), #71885 (a fork that brought back undone turns), #71736 and #75588
concern features inber does not have or gets from the tool-store repo. #75506 (a fitted output
limit on one-off requests) was read.

## Harness-watch — 2026-12-24 ([#75827](https://github.com/anomalyco/opencode/pull/75827)): a report on a child covers this task, not its whole history

When opencode had no recorded starting point for a sub-agent's run, for example after a restart,
the report to the parent held the final message of every turn the child had ever finished. It now
sends only the last one. Normal runs keep the starting point and are unchanged.

inber's result to the parent is right: it is the text of the child's one turn. The memory it saves
beside that result is not. `saveSpawnToMemory` lists "Key actions" from the start of the child's
transcript and keeps ten (`server/spawn_delivery.go:174`, `:226-251`). A child spawned with
`fork=true` starts with a copy of its parent's transcript (`server/session_forking.go:89`), so the
ten are the parent's. The one forked child stored on this host inherited 11 tool calls and made
none; by the same rule its memory would claim ten and "... and 1 more".

- **What inber should consider:** record where the child's own work begins, and keep that mark
  correct when compaction or pruning rewrites the list. Filed as todo
  `6c4d4610-6aae-4bc1-9714-e9d3b8b8bc80`.

Also read: [#75729](https://github.com/anomalyco/opencode/pull/75729) (a session search of several
words now needs all of them: on 311,000 documents and 92 real queries, 91 still matched, queries
with over 10,000 hits fell from 80 to 0, and the median time fell from 70 ms to 7 ms; worth
copying if inber's memory search moves to a text index),
[#75744](https://github.com/anomalyco/opencode/pull/75744) (waiting on sub-agents is now the
default), #75741 (the web-fetch tool removed, since Code Mode's `fetch` does the same), #75802
(a saved approval covers one method, not every command; inber saves no approvals), #75746,
#75747, #75726 and #75836.

## Harness-watch — 2026-12-25 ([#72456](https://github.com/anomalyco/opencode/pull/72456)): the summary always gets 16,000 tokens

A user's small compaction buffer (2,000) had become the summary's output limit, so on a model with a
1M window every summary was cut off and failed. opencode now keeps at least 16,000 tokens for it.
inber allows 800 to 1,024 (`conversation/summarize_config.go`), and on Claude 5 models the thinking
comes out of the same allowance.

- **What inber should consider:** a floor of this size. Added to open todo `36eeea47`; no new todo.

**[#75907](https://github.com/anomalyco/opencode/pull/75907): three more wordings of the overflow
error.** inber's list (`agent/agent.go:111-120`) has the wording Anthropic documents, "prompt is too
long". The same Anthropic page names a stop reason that no inber Go file mentions,
`model_context_window_exceeded`: the reply reached the window. inber ends that turn as an error at
`agent/agent.go:654`, stores an empty answer and marks the model unhealthy. Added to open todo
`6b4a9ab5`, which asks the same about three other stop reasons.

Also read: [#76125](https://github.com/anomalyco/opencode/pull/76125) (a tool-list change announced
during the first listing is no longer lost; inber ignores every such notice, `tools/mcp/client.go:217`,
and the bridge's servers never send one), [#75991](https://github.com/anomalyco/opencode/pull/75991)
(search operators typed by a model are now plain words: 79 syntax errors fell to 0 over 690 trials at
equal accuracy), #76006 (a terminal program that ignores the hang-up signal is killed after 3
seconds), #76122, #76104, #76093, #76044, #75966, #75959, #75954, #75941, #75930, #75833, #76014 and #76015. The rest
is desktop work and the Rust port of the provider library.

## Harness-watch — 2026-12-26 ([#75889](https://github.com/anomalyco/opencode/pull/75889)): an Anthropic reply is finished at `message_stop`

opencode read an Anthropic reply until the server closed the connection. If the connection reset or
went silent after `message_stop`, it failed a finished reply and paid for it again. It now stops at
`message_stop`.

inber reads on in the same way (`agent/agent_run.go:272-299`) and calls any later error a cut-off
reply. Reproduced today with inber's own `agent` package and a local server that sent a whole reply
and then reset, or stayed open. The turn failed, the reply's tool call never ran, its tokens were not
counted, and the transcript said "[response cut off]". An open connection holds the turn for the full
15-minute idle limit. The 2026-12-15 section of `codex.md` has the same fault on the Responses routes
(open todo `1bbdf8c0`).

- **What inber should consider:** treat `message_stop` as the end of the reply (corrected
  2026-12-27: opencode took this fix back the next day; see that section). Filed as todo
  `9babbea5-d793-4ca4-9227-fc437ff884c1`. The opposite fault on this loop, a body that ends without
  `message_stop` and passes as a success, is open todo `2b6cb49e`; one record of whether it was seen
  answers both.

**[#76166](https://github.com/anomalyco/opencode/pull/76166): an empty reply marked `tool_calls` is an
empty reply.** opencode took one as a finished turn. inber asks again. Its empty-reply check looks only
at `end_turn` (`engine/turn_openai.go:163`), so it stores two empty messages and repeats the call. With
`turn_openai.go` run unchanged against a local server, one such reply cost 50 requests, against 1 for
the same reply marked `stop`. A server that refuses the empty message ended the turn on the second
request, and the empty messages stay in the session. The issue used a fake server, and no transcript
stored here holds an empty message.

- **What inber should consider:** check for an empty reply before looking at the stop reason. Filed as
  todo `8e74eb4e-12c3-40df-a0c9-36b65dcd2299`.

Also read, nothing for inber: #76121 (final text that arrives only in the closing event; inber's
Responses reader already takes its text from there, `agent/codex_subscription.go:316-326`), #76150
(a `./` in front of a glob matched nothing; inber no longer offers `ripgrep`, `tools/tools.go:39`),
#76283 (a lowered context cap also cut the room for the reply; inber asks for a fixed 16,384 tokens),
#76358 (a reload told the model the user had refused; near open todo `4ad2254d`), #76317, #76123,
#76258, #76151, #76186, #76199, #76194, #72689, #76354, #76357, #76251, #76286, #69238, and the Rust
port's #76256, #76261, #76308, #76310, #76314, #76323 and #76328.

## Harness-watch — 2026-12-27 ([#74440](https://github.com/anomalyco/opencode/pull/74440)): a provider's error can arrive inside a 200

OpenAI-shaped providers can fail after they have answered 200, and then the error is in the body.
OpenRouter [documents this](https://openrouter.ai/docs/api/reference/errors-and-debugging): the error
is "at the top level or on the choice next to partial content". opencode already read an error object
there. It now also takes a bare string and an error with no message, and reads `error.code` as an HTTP
status only between 100 and 599, because providers send codes such as 0, 1261 and 400003.

inber checks the status and nothing else (`agent/openai.go:112`), and its reply types have no `error`
field (`agent/openai_types.go:65-78`). Reproduced today with `engine/turn_openai.go` unchanged against
a local server. An error with no text, a rate limit or a full context included, ends the turn as
"model ended its turn with an empty reply". An error beside partial text is a success, and the half
sentence is the answer. If a tool call came with it, the tool never runs.

- **What inber should consider:** read the error, and decide whether partial text is kept and marked
  incomplete, as it is for `max_tokens`. Filed as todo `60b49161-430e-4387-88a6-c42fed7027df`. Not
  live today: only `google`, `openrouter`, `ollama` and unnamed providers use this route, and no agent
  runs on one.

**[#76489](https://github.com/anomalyco/opencode/pull/76489): stopping at `message_stop` was taken
back.** It closed the connection before the last packet, and an HTTP/1.1 connection closed that way
cannot be used again. 12 of 15 providers lost it, which added 250 to 900 ms to the next request. The
cost is not inber's on Anthropic: Go's client gets HTTP/2 there, and on HTTP/2 the same cancel kept the
connection 5 times in 5 (0 in 5 on HTTP/1.1; both measured today).

- **What inber should consider:** after `message_stop`, read on for up to 100 ms and ignore any error.
  That kept the connection on both protocols, and codex does the same. Added to open todo `9babbea5`.

Also read, nothing for inber: #75697 (a tool with no fields had no `properties` key, and LM Studio
refused it; inber's `then` and sideband fields mean every tool has one), #70483 (retrying the MCP
handshake with servers that speak only the newer protocol; inber speaks only the old one, recorded
2026-12-01), #76460 (a stop now ends a background compaction; inber compacts inside the turn, under
its context), #76515, #76513, #70267, #76487, #75843, #76605, #72487, #70767, #76363, #76509, #68594,
#71829, #76421, #76371, #75576, #76359, #76246, #68904 and #71015. The rest are mostly
desktop, TUI, plugin and refactoring work, read by title only.

## Harness-watch — 2026-12-28 ([#76788](https://github.com/anomalyco/opencode/pull/76788), [#76664](https://github.com/anomalyco/opencode/pull/76664)): tool changes sent as messages, and a helper call that fails aloud

**#76788** (behind a flag) stops editing the tool list during a conversation. It stores the list the
session began with, compares it with the current one at each step, and sends what was added or removed
as a message after the tool results. A model switch or a compaction starts a new list.

- **What inber should consider:** the same shape for tools turned off in a live session. See the
  2026-12-28 section of `claude-code.md`; added to open todo `9efa5dcd`.

**#76664**: a helper that asks a model one question returned `""` or a cut-off text as if it were the
answer. It now throws. It does not retry a reply that hit the length limit or the content filter, and it
does retry an empty one. inber's memory extraction has the older behavior: a reply with no text returns
with no log line, and the stop reason is never read (`conversation/extract.go:94-104`). Compaction does
read it.

- **What inber should consider:** log it, with the stop reason. It matters once extraction moves to a
  Claude 5 model, whose thinking shares the same 1,024 tokens. Recorded in todo `f0bd77a2`.

**Checked against code.** #71662 sends `{}` for a tool call that has no input. inber still ends the turn
when a chat-completions reply gives an empty string for the arguments
(`agent/openai_conversion.go:253-255`, first noted in `claude-code.md`); no provider inber uses has been
shown to send one, so it stays prose. #76710 shortened tool-call ids over 40 characters when the model
changes, because some Gemini gateways make ids of 1,000 and more and OpenAI's Responses API refuses any
over 64. inber passes an id on at any length (`internal/toolid`, `agent/codex_subscription.go`), and no
inber agent runs on Gemini. opencode took #76710 back the same day with four others (#76861), at the
author's request, with no fault named.

Also read, nothing for inber: #76799, #76709, #70441 (a slow token refresh is now kept; inber refreshes
no tokens itself), #76677, #76687 (a 64 MiB cap on one stream event; inber's is 16 MiB and fails aloud),
#71775 (Bedrock's wording for a full context; inber has no Bedrock route), #76647, #76815 (inber loads no
instruction files on a read), #71965 (inber closes a session's MCP servers with it,
`server/session.go:341-354`), #76761, #76081, #69650 and #76789. The rest are mostly desktop, terminal,
Rust port and packaging work, read by title only.

## Harness-watch — 2026-12-29 ([#77027](https://github.com/anomalyco/opencode/pull/77027), [#75927](https://github.com/anomalyco/opencode/pull/75927)): one sentence in a tool description, measured

**#77027** added one sentence to the edit tool: "Concurrent edits to the same file are serialized, so
non-overlapping edits can run in parallel." Over six models and about 300 runs, cost fell 10.4% (p = 0.027)
and the pass rate did not change significantly. The behavior was already there; models did not know.

- **What inber should consider:** nothing to change now. Its `edit_files` takes many edits in one call
  and its description asks for that. The lesson is the method: a fact about a tool that the model cannot
  see is worth a sentence, and worth measuring.

**#75927** is in the 2026-12-29 section of `claude-code.md`, beside the inber fault it exposed.

**Checked against code.** #76615: an agent file with settings and no text wiped the agent's prompt.
inber replaces the prompt only when the override has text (`agent/registry/config.go`).

Also read, nothing for inber: #75749 (warms a cache only where the model has explicit caching; inber
warms none), #75987 (two answers to one permission request; inber has no approver, todo `c6dabd49`),
#76980 (a script waiting for approval is no longer called "still running"), #77044, #77048, #77050,
#77067 and #77072 (tools that act on sessions now ask first; inber's version is todo `9eeba694`), #76937,
#76983, #77052, #77073, #77084, #77063, #77016, #77079, #76548, #76916, #68409, #71993, #76705, #76708,
#76909, #77122 and #76914 (reads the end of a finished stream in the background to keep an HTTP/1.1
connection; Anthropic streams left alone). The rest are mostly desktop, renaming and Rust port work, read
by title only.

## Harness-watch — 2026-12-30 ([#77405](https://github.com/anomalyco/opencode/pull/77405), [#77312](https://github.com/anomalyco/opencode/pull/77312), [#77028](https://github.com/anomalyco/opencode/pull/77028)): do not cut what the model has not read

**#77405** stops a media limit from dropping an attachment before the model has seen it once: a cut now
starts at the newest batch.

**inber does this to text.** A new message over about 6,000 bytes has its large blocks, or all of it, moved
to memory before the first API call (`engine/turn_prepare.go:23-31`). The pointer left behind promises "full
content", but `memory_expand`'s answer is cut to 2,800 bytes like any tool result
(`session/truncate.go:141-169`). Run with inber's own two files: 8,937 bytes of short paragraphs reached the
model as a 154-byte pointer, and recall gave back 2,741 bytes without the rule in the middle. A sub-agent's
task and its result to an idle parent take the same path. Not seen in a real session, though the two times a
model here did recall a stashed block, the answer was cut.

- **What inber should consider:** whether to stash input before it has been read once, and whether recall is
  exempt from the cut. Filed as todo `dc61a2cb-f639-4fca-8eea-59cd602c6b18`.

**#77312** repairs a rule that came with 2.7.0: a sub-agent's report waits until the work below it is done.
One leftover message in an idle descendant had held every later report for good, so the wait now counts only
sessions that something will wake.

**inber has no such wait.** A child that starts its own sub-agent and ends its turn is reported as completed
(`server/spawn.go:379-489`). When that sub-agent finishes, the child runs again and its answer goes to the
bus, not to its parent (`server/spawn_delivery.go:101-158`). Read, not run; no spawn here has gone two levels
deep. Claude Code has an open report of the same sequence
([#86963](https://github.com/anthropics/claude-code/issues/86963)).

- **What inber should consider:** hold the report, or say that work is still running and report again. Filed
  as todo `7c4cad90-5d65-4054-b617-bf99f52f08b1`, with prediction_001077.

**#77028** made failed edits explain themselves: the first line that differs, line numbers for duplicate
matches, and the path. In opencode's own test on four models, runs that passed every check rose from 64% to
76% (p = 0.004) at the same cost. On six models without its code mode the gain was not significant (51% to
55%, p = 0.28).

- **What inber should consider:** its `edit_files` says only "old_text not found in <path>" or "matches N
  times". That code is in llm-bridge-server (`internal/agents/tools/localtools/fs.go`), not here, so there
  is no inber todo.

**Checked against code.** #77273: Anthropic reports a reached spend limit as a 429 `rate_limit_error`, with
the difference only in `error.details.error_code`. inber would mark the model unhealthy
(`engine/failover.go:112-125`) and might fail over to another model on the same account. Through the bridge
it records no health (`internal/modelstoreaccess/modelstoreaccess.go:188-189`), and no spend limit has been
seen here, so this stays as prose. #77306 (compaction and cache-warming requests now send the turns' exact
tool list) is added to open todo `8754300f`.

Also read, nothing for inber: #77264 (in-place tool changes on by default; inber's side is todo `9efa5dcd`),
#76500 (batching advice in the prompt: 7% fewer steps over 11 models, p = 0.059), #75857, #77274, #77254
(inber's SDK reads the retry headers), #77262, #77222, #77432 (one bad path in the history failed every later
request; inber falls back when a path does not resolve, `agent/path_identity.go:63-67`), #77282, #77279, #77277, #77251, #77219, #77213, #77206,
#77362, #77364, #77356, #77378, #77301, #77293, #77433, #71679, #68757, #69090, #77367, #77318, #77336,
#77346, #76950, #77146, #76994, #77211, #77241, #77297, #74201 and #77448. The rest are desktop, packaging
and refactoring work, read by title only.

## Harness-watch — 2026-12-31 ([#77249](https://github.com/anomalyco/opencode/pull/77249), [#77410](https://github.com/anomalyco/opencode/pull/77410)): a reply that cannot be read is still a reply

**#77249** ends an MCP call when its local server answers with something that is not valid JSON. The call used
to stay open until a 12-hour limit. opencode now reads the `id` out of the broken line and fails that one call
with "MCP server sent an invalid reply". If a whole valid reply follows other text on the line, it delivers
that reply.

**inber waits out its limit.** `deliver` drops any line that does not decode, as if the server were logging
(`tools/mcp/client.go:213-215`). Run with inber's own transport code: a valid reply returned at once. A `NaN`
in the result, text in front of a valid reply, and an error whose `code` is a string each took 30 seconds, and
45 when the caller had set 45. The model is told "context deadline exceeded", so it blames a slow server.

- **What inber should consider:** fail the one call at once when a broken line names a waiting `id`, and
  record lines it drops. Added to open todo `fb0dd7cc`, which already covers this reader. Not seen in use.

**#77410** moves tool guidance out of the fixed system prompt. It is sent as an instruction of its own, and a
later change arrives as a `<system-update>` message, so the cached prompt stays as it was. inber's side of
that is in open todos `d23b4a8b` and `21473046`.

**Checking how inber shows its own prompt found a dead route.** `GET /api/sessions/{key}/context` decodes
`system` as a string (`server/api_sessions_history.go:218`), but the log holds a list of blocks. The decode
fails, the error is skipped, and the answer is empty with status 200. On a live server, 159 of 159 sessions
with a logged request answered that way. The route beside it, `/timeline`, fails whole on a request line over
1 MB (`session/timeline_jsonl.go:32`), and three 300 KB pictures in one conversation are enough.

- **What inber should consider:** whether to keep the two routes, since the only client found is inber-cli.
  Filed as todo `c80f2150-f0f2-4358-b3d3-2cc1a7c0588b`.

**Beside it,** `POST /api/sessions/{key}/inject` ignores a body it cannot decode (`server/api_sessions.go:80`).
It answers "injected" or "queued" and delivers an empty message. The bridge's route refuses the same body
(`server/api_bridge.go:306`). Read, not run. Filed as todo `75a9b469-a423-4267-a8c3-2cb343486c11`.

**Checked against code, no counterpart.** #77326 caps the prompt for a session title and turns cache writes off
for it; inber's one-off calls set no cache markers. #77021: a blanket deny let an empty resource list through;
inber's guard judges by tool name. #70766: a retried step printed its partial text twice; inber retries only on
a context-length error, which comes before any text. #77438: a search of an unreadable folder looked like "no
matches"; the shared search tool, in llm-bridge-server, returns ripgrep's own "Permission denied" line.

Also read: #75816 (Code Mode on by default for most recent model families; Gemini and Grok stay off), #77544
(retries on by default, in one layer only), #77589, #77333, #77332, #76890, #77573, #77559, #76962, #76978,
#77455, #77112, #77088, #77142, #77621, #77625, #77607, #76698, #77465, #76521, #77616, #77612, #77608, #76523,
#77321, #77325, #77493, #77492, #77543, #77483, #77242, #77291, #77609, #77613, #77627, #76850, #76840, #77013,
#77037, #77030, #77010, #77600, #77520, #77444, #77539, #77165, #77557, #77331, #70403 and #77423. The rest were
read by title only.

## Harness-watch — 2027-01-01 ([#77628](https://github.com/anomalyco/opencode/pull/77628), [#77838](https://github.com/anomalyco/opencode/pull/77838)): a stop is checked right before each tool starts

**#77628.** When the first of three tool calls in one step stopped the run, a later tool still started in 10 of
10 runs. opencode now checks the stop signal immediately before each tool runs, and it was 0 of 10.

inber starts every later call of a batch after a stop (`agent/agent_run.go:434-588`).

- **What inber should consider:** the same check, in its own loop. inber keeps and resumes its transcript, so a
  skipped call still needs a result that says it was not run. Added to open todo `cba245be`.

**#77836 and #77838** are the cost of holding a sub-agent's report until its own sub-agents finish. Held reports
could wait for good when the last piece of work went away and nobody told the waiting parent. And a held
sub-agent that was cancelled lost the text it had already written; the parent now gets it, labeled as partial.
inber does not hold reports yet. Both are added to open todo `7c4cad90`, which asks whether it should.

**Checked against code, no counterpart.** #77944: overwriting a file dropped its execute bit, because the new copy
replaced the old one; inber's file tools write into the existing file, which keeps its mode. #77927: a few extra
environment values replaced a process's whole environment; inber adds a session's values to the inherited ones
(`tools/mcp/client.go:108-113`). #77863: two updates at once lost one of them; inber's agent settings route also
reads, changes and writes a whole row with no lock (`server/api_agent_config.go:148-196`), but only a person
changing settings calls it, so this stays as prose.

Also read: #77905 (a plugin that edits the prompt must do so for compaction and cache-warming calls too, or the
cached prefix differs), #77631 (a stop no longer ends commands already in the background; inber has none), #77835,
#77565 (a cost the provider reports now beats the price list; inber reads no such field), #77778, #77517, #77948,
#77946, #77910, #77862, #77857, #77852, #77831, #77811, #77796, #77623, #77646, #77885 and #77881. The rest were
read by title only.

## Harness-watch — 2027-01-02 ([#77005](https://github.com/anomalyco/opencode/pull/77005), [#78080](https://github.com/anomalyco/opencode/pull/78080)): a resume that lists no MCP servers, and a token estimate that runs low

**#77005.** When a client attached to a session again and left an MCP server out, opencode kept the server running.
The list a client sends is now the whole list, so a server left out is stopped.

inber has this fault when the last server goes. llm-bridge then says the session "starts with no MCP servers" and
sends no `mcp_servers` field. inber reads a missing field as "keep what was recorded" (`server/api_bridge.go:589`) and
restarts the old servers with the session's fresh token (`:603-604`). Run with inber's own MCP files and the resume code
copied, stand-ins for the rest: the removed tool still answered. An explicit `{}` stopped it.

- **What inber should consider:** decide which side says "none", the wrapper by always sending the field or inber by
  reading a missing one as none. Filed as todo `6c7bf5de-65cf-4966-8d39-30cfbed8c3a2`.

codex [#71115](https://github.com/openai/codex/pull/71115) shows the careful way to replace a server: refuse new calls,
wait for the running ones, then close. inber closes the old one at once (`server/session_mcp.go:185`). In the same todo.

**#78080.** Over 43 models, characters divided by 4 came out 1.78 times too low on Claude 5. Their fit for Claude 4.7
and newer is about 2.3 characters a token. inber counts 3 over the message's JSON, which adds 9 to 11%, so its
estimate should be about 15% low on those models. That is worked out, not measured, and it reverses the "slightly
high, the safe direction" in `conversation/manage_text_utils.go:98-100`. The gates fire at half the window, so no
request overflows from this alone.

opencode took it back the same day ([#78184](https://github.com/anomalyco/opencode/pull/78184)): higher estimates pushed ordinary compactions over their
limit, which flattened the history to plain text and lost the cache.

- **What inber should consider:** change the estimate and the thresholds tuned against it together, or use the
  provider's own count from the last call. Added to open todo `939d5fdc`.

**Checked against code, no counterpart.** #76653: an approval request showed the contents of files outside the
workspace before anyone answered; inber has no approval request yet. #77973: a refreshed sign-in token was lost when
the process closed; inber refreshes none. #78028: child processes inherited telemetry credentials; inber's MCP servers
and shell inherit its whole environment, which is open todo `51822d74`.

Also read: #78095 (a summary cut short because the window was full is retried smaller; taken back with #78080), #78026
(shell commands are left out of traces by default, since they can hold secrets), #78039, #70211, #78035, #78154,
#78198, #77657, #77004, #78183, #78158, #77923, #78116, #78115, #78117, #78125, #78032, #78031, #72177, #77893 and
#78019. The rest were read by title only.
