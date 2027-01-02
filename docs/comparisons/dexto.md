# Dexto Comparison

**Last reviewed**: 2026-10-29 against truffle-ai/dexto@dbb401dab (2026-10-23).

**Project**: [Dexto](https://github.com/truffle-ai/dexto)
**Status**: Active (several releases in October 2026).
**Language**: TypeScript (Node.js monorepo)
**Focus**: Agent harness: agents defined in YAML, run through one runtime behind several interfaces. Ships a coding agent as its default.
**Key Strengths**: YAML agent definitions, interfaces (Web UI by default, CLI, REST+SSE server, MCP server, Discord and Telegram examples, SDK), pluggable storage (SQLite/PostgreSQL/Redis), sub-agent spawning with approvals forwarded to the parent, OpenTelemetry.

## Architecture Overview

Dexto is a monorepo (24 packages under `packages/`, among them `core`, `llm`, `orchestration`, `storage`, `server`, `cli`, `tui`, `webui`, `client-sdk` and seven `tools-*` packages) with a layered architecture. YAML defines the agent, `core` provides the runtime, tool packages provide capabilities, storage backends provide persistence, and interface packages provide access.

```
YAML Agent Config
    → core (DextoAgent: lifecycle, streaming, state machine)
        → llm/ (50+ models via provider adapters)
        → tools/ (MCP-first + modular tool packages)
        → memory/ (persistent across sessions)
        → session/ (create, resume, list, search)
    → orchestration/ (signal-bus, task-registry, condition-engine)
    → interfaces: CLI | Web UI | REST+SSE server | MCP server | Discord | Telegram
    → storage: PostgreSQL | SQLite | Redis | in-memory (pluggable)
```

Same agent runs as web UI (the default), CLI (`--mode cli`), REST and SSE server (`--mode server`, which also serves MCP at `/mcp`), stdio MCP server (`--mode mcp`), or embedded through the SDK. Discord and Telegram bots are examples, not modes.

## What Dexto Does Well

### 1. YAML-Driven Agent Configuration ⭐️

Each agent is a single YAML file defining: LLM provider/model, MCP servers, system prompt (with static and dynamic contributors), memory settings, storage backends, permissions, tools, hooks, and telemetry. Environment variables are interpolated. Agents are data, not code.

**Inber connection**: Inber defines agents in agent-store SQLite with programmatic configuration. YAML is more accessible for non-developers and easier to version-control. A YAML export/import for agent-store would bridge the gap.

### 2. Multi-Interface Runtime

Same agent definition runs across four run modes plus the SDK and bot examples without code changes. This is the "write once, run everywhere" promise for agents.

**Inber connection**: inber reaches several surfaces through one server: its own HTTP API (`server/api.go`), llm-bridge-compatible routes (`server/api_bridge.go`) and a NATS bus (`bus/`), with chat apps handled by separate adapter services on the bus. Dexto's single process is simpler to deploy.

### 3. Pluggable Storage Tiers

Three independent storage tiers: cache (Redis/in-memory), database (PostgreSQL/SQLite/in-memory), blob (local filesystem). Production uses Redis + PostgreSQL; dev uses in-memory + SQLite. Configured per-agent in YAML.

**Inber connection**: inber uses SQLite everywhere (agent-store, model-store, memory-store, the server's session store in `server/store.go`). Pluggable storage isn't needed today but would matter if scaling beyond a single server.

### 4. Signal Bus for Sub-Agent Communication

The orchestration package provides a `signal-bus` for inter-agent communication, a `task-registry` for spawned agents and a `condition-engine`. An `agent-spawner` tool in the agent's YAML names which agents it may start (`allowedAgents`), how many at once and the timeout. Sub-agents run ephemerally with auto-cleanup, and their tool approvals surface through the parent.

**Inber connection**: inber spawns sub-agents as server sessions (`server/spawn.go`), bounded by `MaxSpawnDepth` (default 2) and `MaxChildrenPerAgent` (default 5) in `server/config.go`, and forwards their status events to the parent's stream. Outside traffic arrives over NATS. inber has no approval to forward: its `assist` mode refuses calls that need approval (`engine/build_hooks.go`).

### 5. Bidirectional MCP

Dexto is both an MCP client (connects to MCP servers for tools) and can expose itself as an MCP server (for integration into Claude Code, Cursor, etc.). This makes it interoperable in both directions.

### 6. OpenTelemetry Built-In

Distributed tracing with OTLP export. Enables observability dashboards without custom logging.

**Inber connection**: inber sends session logs to logstack (`session/logstack.go`) and writes per-session JSONL timelines (`session/timeline_jsonl.go`). OpenTelemetry would provide richer observability (traces, spans, metrics) with industry-standard tooling.

## What Inber Should Adopt

### 1. Agent Config Export/Import as YAML (MEDIUM PRIORITY)

Add `inber agents export <name> > agent.yaml` and `inber agents import agent.yaml` to agent-store. Makes agent definitions portable, version-controllable, and shareable without database access.

### 2. OpenTelemetry Integration (LOW PRIORITY)

Replace or complement logstack with OpenTelemetry for richer observability. Traces per RunTurn, spans per phase (prepare, context, execute, postprocess), metrics for token usage and latency. Works with any OTLP-compatible backend (Jaeger, Grafana Tempo, etc.).

### 3. Approval Propagation for Sub-Agents (MEDIUM PRIORITY)

When a sub-agent needs approval (tool confirmation), propagate the request up to the parent agent or user. Dexto's pattern: sub-agent approval surfaces through the parent's interface. inber first needs approval at all: today `assist` mode refuses instead of asking, because no session has an approver (`engine/build_hooks.go`). Once one exists, a child's request could travel up the same stream its status events already use.

## What's Different

| Aspect | Dexto | Inber |
|--------|-------|-------|
| **Agent definition** | YAML files | SQLite agent-store |
| **Agent identity** | Generic (coding-agent, explore-agent) | Named agents in agent-store |
| **Multi-agent** | In-process signal bus, sub-agent spawning | Sub-agent sessions in one server; NATS bus for outside traffic |
| **Interfaces** | Web, CLI, REST+SSE, MCP, SDK; bot examples | HTTP API, llm-bridge routes, NATS bus; CLI in a separate repo |
| **Storage** | Pluggable (PG/SQLite/Redis/in-memory) | SQLite everywhere |
| **Observability** | OpenTelemetry | logstack + JSONL timelines |
| **Model support** | 50+ via provider adapters | Anthropic native, OpenAI-compatible (`engine/turn_openai.go`), ChatGPT subscription (`agent/codex_subscription.go`); models and keys from model-store |
| **License** | Elastic 2.0 (restrictive) | No license file in the repo |
| **Deployment** | Single Node.js process | Ecosystem of Go services |

## Key Takeaway

Dexto's YAML-driven agent definitions and multi-interface runtime make it the most accessible agent framework for getting started. For inber, the main takeaways are: **YAML export/import for agent configs** (portability), **OpenTelemetry for observability** (industry-standard tracing), and **approval propagation for sub-agents** (safety UX). The fundamental architectural difference — single-process vs distributed services — means inber is more robust for production multi-agent workloads, but Dexto is easier to prototype with.

## Harness-watch — 2026-06-02: turn-loop rebuild (PR 796)

[PR 796](https://github.com/truffle-ai/dexto/pull/796) ("Rebuild runtime storage,
skills, and turn execution architecture") is a substantial rewrite with several
inber-relevant primitives.

### 1. Checkpointable TurnDriver with serializable state

Dexto replaces the AI SDK's internal model→tool→model loop with an explicit
`TurnDriver` (`prepareNextModelStep` / `runNextModelStep` / `executeToolCalls` /
`decideNextStep` / `checkpoint` / `finish` / `fail` / `dispose`). Each step is one
model request plus explicit post-model tool execution, and the driver exposes a
serializable, Zod-validated `TurnDriverState` (`parseTurnDriverState`) so a turn
can be checkpointed and resumed at safe boundaries by a host.

**What inber should consider:** refactor inber's `RunTurn` into an explicit step
driver that emits a serializable checkpoint after each model step/tool batch, so a
crashed or killed agent (cf. the autoworker process leak) can resume mid-turn from
memory-store instead of replaying the whole turn.

### 2. Durable, idempotent tool-execution records (deterministic IDs + setIfAbsent)

A `ToolExecutionStore` with `createToolExecutionId()` and a `setIfAbsent(...)`
primitive (across memory/SQLite/Postgres backends) makes tool execution and
approval writes durable and idempotent: a replayed/resumed step re-issuing the
same tool call is detected and not double-executed, and tool-call/tool-result
pairing is preserved even on failure, denial, or cancellation.

**What inber should consider:** give inber's tool layer a deterministic
tool-execution id (hash of session+step+tool+args) persisted via an idempotent
`setIfAbsent` in the prehook path, so resumed turns and retried bus deliveries
never double-run a side-effecting tool, and every tool call always has a paired
terminal result row.

### 3. Split busy-session input into `steer` (active-turn) vs `follow-up` (next-turn) queues

Dexto splits the single message queue into a durable `steerQueue` (inject into the
currently running turn) and `followUpQueue` (defer to the next turn), surfaced as
`steer()`/`followUp()` APIs and `/api/steer/{sessionId}` / `/api/follow-up/{sessionId}`
routes; composers map Enter→send/steer based on processing state and
Alt+Enter→queue follow-up. "Change what the agent is doing now" and "here's the
next task" become first-class distinct concepts.

**What inber should consider:** model mid-turn steering and next-turn follow-up as
two distinct durable queues on inber sessions (over the NATS bus / si adapters)
instead of one undifferentiated inbound stream, so a user can redirect an
in-flight agent without conflating it with the next request.

> **Verified 2026-08-03 (nightly worker): the premise "one undifferentiated
> inbound stream" is FALSE. Do not re-derive.** inber already has both queues and
> they map 1:1 onto dexto's: `Session.injections` (buffered chan, cap 10,
> `server/session_creation.go`) is the steer queue, written by
> `offerToTurnInFlightLocked` and drained by `Engine.buildInjectCheck`;
> `Session.pendingMessages` is the follow-up queue, prepended to the next turn's
> input in `Session.turn`. The split is even a public type — `DeliveryRoute` =
> `DeliveredMidTurn`/`DeliveredNextTurn`, surfaced over HTTP as
> `{"status":"queued","route":"next-turn"}`.
>
> The 2026-06-13 refinement below is satisfied too: `agent/agent.go` gates the
> inject check on `apiCalls > 1`, so a steer is never folded into the opening
> request, and `requeueInjectionsTheTurnNeverReadLocked` demotes an unread steer
> to the follow-up queue at turn end.
>
> **Two things are genuinely missing, and they are what this entry should have
> said.** (1) Neither queue is *durable* — `persistSessionStateLocked` writes
> `messages.json`, the turn counter and the guard-state sidecar, and nothing
> else, so a restart drops both queues including a completed sub-agent's result.
> (2) The caller cannot *choose* the queue: every external entry point calls
> `deliver()`, which auto-routes on session status. `steer()`-vs-`followUp()` is
> not expressible. Filed as a child of the harness-watch shelf.

**Refinement (2026-06-13, [PR 839](https://github.com/truffle-ai/dexto/pull/839)):** steer
messages drained from the queue *before the first model request* are now held until the
**next model boundary** rather than folded into the opening request. The takeaway for
inber: steer injection points are the gaps *between* model calls, not arbitrary moments —
a steer that arrives before any model turn has run has no boundary to attach to yet, so it
defers to the first real one. Apply steers only at model-call boundaries so they never
corrupt an in-flight assistant message or a partially-built first request.

### 4. TOCTOU file-safety guard at the approval boundary

`write_file`/`edit_file` now hash the content previewed at *approval* time and
reject execution if the file changed before the actual write (plus workspace-handle
path normalization rejecting escapes) — closing the time-of-check/time-of-use gap
where a user approves a diff but the on-disk file has since changed.

**What inber should consider:** in the PreToolUse prehook, capture a content/file
hash of what the user actually approved for write/edit tools and re-verify it at
execution time, denying if the target changed since approval — a concrete TOCTOU
defense for the permission gate.

> **Walked 2026-08-03 (nightly worker). The recommendation as written is LATENT;
> the same gap one layer over was LIVE and is now fixed — inber `bb53ef1`.**
>
> Latent because inber has no approval boundary to hang a hash off: no session
> sets an `ApprovalFunc`, so `guard.NeedsApproval` is downgraded to a refusal at
> `engine/build_hooks.go:82-87`. There is no "what the user approved" to compare
> against. Do not re-file this half until an approver exists.
>
> But the *shape* — trusting a snapshot of a file after something else has moved
> it — was live in `agent/read_cache.go`. That cache answers a repeat read with
> "already in context ... No need to re-read." Its invalidation set was the file
> tools only, and its type comment justified that with "a shell `sed -i`, a `git
> checkout` or a human editing a file between turns all happen while the cache is
> empty". Two of those three are `shell_commands`, which is a **tool**: it runs
> inside the turn with the cache full. `read_files(x)` → `shell_commands(sed -i
> … x)` → `read_files(x)` returned the stub over content the shell had already
> replaced, and the model went on reasoning about a file that no longer existed.
>
> Fixed by splitting invalidation on **what a call's input can name** rather than
> on whether the tool is a "file tool": `shell_commands`, `deploy`, `task_plan`
> and `scratchpad` now drop the whole cache. `tools/read_cache_classification_test.go`
> pins the partition against the real tool set, so a newly registered tool that
> nobody classified reddens the suite instead of silently inheriting "writes
> nothing". Note this is the *second* time this cache has served a stale stub —
> `agent/read_cache_contract_test.go` records the first, where a truncated read
> was recorded as complete.

### 5. Core-provided ToolPresentation snapshots (note the edge-presentation tension)

PR 796 adds `ToolPresentation` / `ToolPresentationSnapshotV1` so tool headers,
arg/result summaries, chips, and approval actions are produced by *core* and
shipped to clients, rather than each interface parsing tool names/args. This
tensions with inber's "presentation belongs at the edge" directive.

**What inber should consider:** bridge-ui parses tool names client-side today; if
that drifts across clients, have the harness emit a *versioned, transparent*
presentation hint blob (structured data, not formatted strings) that bridge-ui
renders uniformly — keeping the edge in control while eliminating per-client
tool-name parsing drift. (The per-session model auth profiles / ChatGPT-Login in
[PR 804](https://github.com/truffle-ai/dexto/pull/804) are largely redundant with
inber's model-store, except the runtime auth-profile switch projected into the
model call — minor.)

## Harness-watch — 2026-06-04: `interaction:blocked` as a distinct event from `llm:response`

[PR 811](https://github.com/truffle-ai/dexto/pull/811) introduces a dedicated
`interaction:blocked` event that fires *before* a real LLM call when a policy
blocks the interaction, and tightens `llm:response` to represent **only** actual
model output (required provider/model/token/finish-reason fields). The blocked
event flows through the same agent/session event buses consumed by TUI, web, and
A2A subscribers — so a synthetic "this was denied" message and a genuine model
turn are no longer the same event shape on the wire.

**What inber should consider:** this maps directly onto inber's tracked
`user_message` dual-emit / `TurnsView` dedup problem (the prompt and policy-block
synthetics currently ride the same stream and get reconciled at render). Adopt
dexto's split at the *event contract* level: emit policy-blocked interactions as a
distinct typed event (carry the prehook verdict + reason), and reserve the
assistant/response event for real model output with required usage fields. Stream
subscribers (bridge-ui TurnsView, kanban curators reading session state) then never
have to guess whether a message came from the permission prehook or the model —
removing the render-time dedup entirely instead of patching it.

> **Verified 2026-08-03 (nightly worker): this entry is WRONG as written, and it
> names the wrong repo. Do not re-derive.**
>
> The `user_message` dual-emit / `TurnsView` dedup is **llm-bridge-server's**, not
> inber's — stream-json plus OTel, and it is by design (PTY mode has only the OTel
> copy). inber emits no `user_message` at all and has no render-time dedup. The
> entry welds an inber-shaped recommendation onto a bug in a different repo.
>
> The "policy-block synthetics ride the same stream" half is also wrong about
> which stream. A guard denial never becomes an assistant/response event:
> `buildToolRefusal` turns the verdict into a string, `RefuseToolCall` formats it
> as `"refused: <tool> was not run — <reason>"`, and it is reported through
> `hooks.OnToolResult(..., isError=true)`. It lands as a **`tool_result`**.
>
> **The real defect sits next to the claim, and is sharper.** `server/session.go`
> declares `OnToolResult: func(name, output string, isError bool)` and never reads
> `isError`; `StreamEvent` has no error or refusal field, and neither does the
> `msg.ToolResultEvent` it becomes in `api_bridge.go`. So a policy-denied tool
> call is indistinguishable on the wire from a successful one except by
> string-matching the `"refused: "` prefix. Filed as a child of the harness-watch
> shelf. (While there: `StreamEvent`'s own doc comment lists 5 of the 10 live
> `Kind` values.)
>
> inber has no pre-LLM interaction gate at all — `guard.CheckTool` is per-tool-call
> — so dexto's `interaction:blocked`-before-the-call has no counterpart here.

## Harness-watch — 2026-06-17: media as a first-class retention class + provider-edge attachment projection

> **Walked 2026-08-03 (nightly worker): both media entries below (06-17 and
> 07-15) are LATENT in inber, for a blunter reason than either assumes — inber
> has no media path at all.** `grep -rc image` and `grep -rn base64` over every
> `.go` file in the repo return **zero**. There is no attachment type, no image
> block, and nothing that could base64-expand a blob into the heap. The
> recommendations are about `llm-bridge-server`'s `msg.Conversation` assembly and
> the provider bridges, which are other repos; nothing in inber can be audited
> against them today.
>
> The one place inber *could* grow the defect is `tools/mcp`: `Client.CallTool`
> keeps only `content.Type == "text"` and silently discards every `image`,
> `audio` and `resource` block, so a tool returning only an image hands the model
> `""` as a **success**. That package still has **zero non-test importers**
> (verified 2026-08-03), so it is unreachable — but it is where to look first when
> it gains one. Do not re-walk these entries until then.
>
> **2026-12-05: it has one.** `server/session_mcp.go` has started every session's
> MCP servers through `tools/mcp` since 2026-10-29, and images reach the model since
> 2026-10-31. `audio`, `resource` and `resource_link` blocks are still dropped as a
> silent success (measured); see `docs/comparisons/opencode.md`, 2026-12-05, and todo
> `c4ed34eb-95ed-41d2-9b2d-eadd5c7b91a3`.

Two context/attachment fixes that each carry a transferable design point for inber's
text-centric truncation + transparent-bridge model.

**1. Age-tiered media retention ([PR 837](https://github.com/truffle-ai/dexto/pull/837)).**
Fixes a context-manager bug where images/media returned *by tool results* were dropped before
LLM formatting, so the model couldn't analyze media a tool produced. The fix rehydrates recent
tool-returned media within the existing media-retention window, while keeping *older* tool
media compacted/excluded (blob-backed resources preserved) so large tool outputs don't inflate
later prompts. The idea worth extracting is the **age-tiered media policy**: media is a
first-class retention class with its own recency window — rehydrate-when-recent,
compact-when-old — not flat text.
- **What inber should consider:** give inber's context manager / `smart-truncation` an explicit
  media-retention class — keep tool-returned images/media rehydrated within a recency window
  and reference-compact (blob pointer) older media — instead of letting media fall through the
  text-oriented truncation path and silently disappear before the model sees it. Folds into the
  structured-eviction value/lifecycle tagging in `smart-truncation.md` (media =
  high-value-when-recent, evict-to-blob-pointer when old) and the CWL paper thread.

**2. Text-doc inlining at the provider-adapter edge ([PR 848](https://github.com/truffle-ai/dexto/pull/848)).**
Providers/models don't consistently accept *text* documents (e.g. markdown attachments) as
native file parts. At the formatter boundary (the Vercel provider-adapter), dexto now inlines
text-like local uploads as plain text into the message, while preserving non-text and remote
files as native file parts — UI/history attachment behavior stays intact. The design point:
the provider bridge is the correct place to project an attachment into whatever shape *that*
provider accepts, because file-part support is a per-provider capability the canonical message
shouldn't assume.
- **What inber should consider:** ensure inber's provider bridges (`llm-bridge-anthropic`/
  `-openai`/`-google`) own the projection of attachment/document parts into each provider's
  accepted shape — inline text-like docs as content where native document parts aren't
  supported, keep binary/remote as file parts — so a text attachment in the canonical
  `msg.Conversation` never silently drops because a given provider lacks document-part support.
  This is a per-provider capability decision at the bridge edge, consistent with "presentation/
  projection belongs at the edge" (note: *projection* at the edge, not lossy transform — the
  attachment still reaches the model, just in a provider-accepted shape).

## Harness-watch — 2026-07-15: keep provider-readable tool media out of the model process heap ([PR 889](https://github.com/truffle-ai/dexto/pull/889))

A distinct axis from the 06-17 media work: that entry was about **context tokens**
(which media to keep in prompt history); this one is about **process memory**. When a
tool returns a large blob-backed resource, dexto's history builder used to `read()` it —
downloading the bytes and base64-expanding them **into the model process heap** — even
when the media would only ever be sent to the provider as a reference or elided as a
placeholder. The fix asks the artifact store for a **provider-readable URL first**: if the
store can hand back an `https://` URL for an image, it passes that URL straight to the
provider; if the media is being placeholdered anyway (binary type, or filtered by
`allowedMediaTypes`), it emits a compact text placeholder from *metadata only*
(mime/size/name) and never touches the bytes. Only stores without provider-readable URLs
fall back to the download-and-inline path. The design point: **history assembly should
resolve media to the cheapest faithful representation the provider will accept — a remote
URL — and must not pay heap for bytes it is about to reference or drop.**
- **What inber should consider:** this is the missing footnote to inber's own MCP-media
  OOM (`project_mcp_descoping`: browser MCPs cost ~890MB/session and OOM'd the box) and to
  the `msg.Conversation` assembly in `llm-bridge-server`. inber's provider bridges
  (`-anthropic`/`-openai`/`-google`) all accept image/document parts *by URL*, yet the
  path that materializes tool-returned media into a conversation should be audited for the
  same trap: does it read+base64 a large tool/MCP artifact into the server heap when it
  could pass the artifact-store URL through, or (when the part will be truncated/placeholdered
  by the media-retention class) render a metadata-only placeholder without ever loading the
  bytes? This is squarely the "layers are transparent — no lossy transform, pass the
  reference through" rule at the media edge, and it caps a real memory-footprint failure
  mode, not just token count. Cheap audit, potentially large RSS win on media-heavy sessions.

## Harness-watch — 2026-08-19: presentation becomes a *declared policy on the tool*, which resolves the tension the 2026-06-02 entry left open ([PR 907](https://github.com/truffle-ai/dexto/pull/907))

The 06-02 section above recorded core-provided `ToolPresentation` snapshots and flagged the tension
with this box's layers-are-transparent directive: core computing presentation looked like the edge's
job moved inward. **[#907](https://github.com/truffle-ai/dexto/pull/907) supersedes that design and
resolves the tension rather than deepening it**, with two mechanisms.

First, a tool **declares a result-presentation policy type at its registration site** —
`none | content | passthrough | <structured: shell, file, diff, search, record, collection, process,
status, text>` — instead of any client parsing tool names to guess a renderer. Core computes *which
renderer applies*; the edge still renders. That is a declarative type tag resolved by the owner, not
a formatted string, so it satisfies the transparency rule instead of straining it.

Second, the resolved metadata is carried through execution storage, context projection, events and
TUI streaming under a guarantee the diff states twice —
`/** Structured display metadata resolved by tool presentation, never sent to the model */` — with a
test named `keeps explicit display metadata out of model-visible content`. The model's context never
pays for the presentation.

**inber has the drift this design eliminates: seven independent hardcoded tool-name tables.**
`engine/display_tools.go:51-122` and `:146-218` (two switches), `agent/read_cache.go:230,245`,
`guard/guard.go:321,330`, `tools/root.go:32-53`, `conversation/dedup_files.go:12-19`,
`engine/workflow_git.go:20`. Three are pinned against the real tool set by tests
(`TestClassifiedToolsExist`, `TestEveryFilesystemToolDeclaresItsPathArguments`,
`read_cache_classification_test.go`), and the comment at `guard/guard.go:311-318` records exactly why
— the `write_file → write_files` rename that silently unclassified the write tools.
**`engine/display_tools.go` and `conversation/dedup_files.go` are not pinned**, and `display_tools.go`
names only 9 of the ~20 registered tools.

**No finding, and the reason is worth stating.** The two unpinned tables are display and dedup, so a
miss degrades output rather than breaking behavior, and the three that carry safety or correctness
are already pinned. This is not a defect.

**What inber should consider:** the pinning is *per-table*, and every new table has to remember to
add its own test — the guard comment exists because one already failed that way. dexto's move deletes
the class rather than testing it: the tool declares its policy once where it is registered and there
is no second table to keep in sync. That is a better version of what the 06-02 entry recommended
("emit a versioned transparent presentation hint blob"), and if inber ever consolidates these tables
it should copy the declaration-at-registration shape and the never-sent-to-the-model guarantee
together — the second is what keeps a presentation field from quietly becoming context cost.

## Harness-watch — 2026-09-12: one canonical lookup key, and the second key deleted rather than reconciled ([PR 914](https://github.com/truffle-ai/dexto/pull/914))

Merged 2026-09-08, 83 files, +1842/−2039 — of which roughly 50 files are mechanical renames, so
read the contract and skip the churn.

**What was deleted.** `SkillSource { id, list(), get?, readFile?, invoke?, refresh? }`, composed by
a `CompositeSkillManager` holding an ordered array and flattened with a first-wins `seen` set, and
resolved by `entry.summary.id === id || entry.summary.displayName === id` — where `displayName` came
from the SKILL.md's **first `#` heading**, so it changed whenever anyone retitled a skill and two
skills from different key spaces could resolve on one string. Core also appended its own
`WorkspaceSkillSource` to whatever the host supplied.

**The replacement is three methods, all required, no optionals:** `list()`, `load(name)`,
`readFile(name, path)`, against an injected `Skills`. `SkillSummary.description` is now **required**;
`LoadedSkill` is deliberately **shape-invariant** — an instruction-only skill returns
`supportingFiles: []`, `baseDirectory: null` rather than omitting fields, so "not implemented" and
"not found" stop being the same answer. `refresh()` disappeared because the reference host
rediscovers roots on every operation and caches nothing. `invoke_skill` + `read_skill` collapse into
one `skill_load`, and the one genuine capability *removal* is `invoke_skill`'s
`args: Record<string,string>` — skills are no longer parameterized, they are documents you load.

**The rule: give a capability exactly one canonical lookup key with no alias, display-name or
source-precedence fallback, and let the core hold only `list`/`load`/`read` against an injected
implementation while the host owns discovery, storage and resolution.**

⚠️ **This answers the question `claude-code.md:918` left open.** That entry recorded CC's skill
name/alias split and closed with *"the alias question is real for anything that addresses a skill by
the string a user types."* Dexto had exactly that hole and **fixed it by deleting the second key
rather than reconciling the two** — `local-skills.test.ts` pins it, `skills.load('Audit')` (the old
displayName for `review:audit`) now returns `null`. Two harnesses, one failure mode, opposite
remedies; that contrast is the center of gravity here.

**How a skill reaches the model: three levels, no truncation at any of them.** The system prompt
lists the *entire* catalog as `name - description` every turn, no cap and no per-turn resolution;
`skill_load {name}` returns the whole instructions plus the `supportingFiles` list plus
`baseDirectory`; `skill_load {name, path}` returns one file whole. Two consequences for this repo's
own notes: it corroborates `agentic-design-patterns.md:946` ("progressive disclosure picks files,
not fractions") **and supplies the mechanism** — returning the file list *with the body* is what
makes level 3 discoverable without a directory listing or a Bash tool. And it is a data point
**against** `agentic-design-patterns.md:741`'s hybrid recommendation being the emerging consensus:
dexto lands hard on the static-catalog side.

**Skills carry no capability, and it is enforced rather than merely absent.** A bundle may contain
`mcps/*.json`, but `skill_create`'s own description calls them *"inert bundled files"* and
`skill-bundle.integration.test.ts` asserts the negative directly — `skill_load` on `mcps/echo.json`
returns the file's *text*, and the result has no `bundledMcpServers`. There is also no per-skill
enable/disable anywhere, which is a surface regression against cline #11219.

**Path safety is worth lifting verbatim; the error semantics are worth refusing.**
`isSafeRelativeSkillPath` is exported precisely so the zod schema and the storage layer enforce the
*identical* predicate, and `readFile` then layers three checks: lexical (leading `/` or `\`, a
Windows drive letter, `..` split on both separators), lexical resolve (`path.resolve` must start
with `${skillDirectory}${sep}`), and **physical — `fs.realpath` on directory, target and SKILL.md,
then re-derive and re-check.** Layer 3 is what catches a symlink escape and the one a hand-rolled
version always misses. The read path is the opposite: an unreadable SKILL.md, unparseable YAML, a
frontmatter `name:` disagreeing with the directory basename, and a duplicate name **all make a skill
vanish from the catalog with no log and no warning** — `DiscoveredSkill` even has a
`warnings?: string[]` field that nothing populates.

⚠️ **The rename did not propagate to their HTTP surface**, which matters if anyone writes a client
against it: `GET /skills/{id}` still destructures `const { id } = …` and passes it to
`skills.load(id)` — a name in a slot labeled id — and `skill_create` returns
`{id: skillId, name: skillId}`, two fields carrying one string. By this box's rename-up-the-stack
rule that is the lie that ships.

- **What inber should consider — and the honest framing is that skill-store is already the boundary
  dexto just drew.** This is upstream converging on inber's shape, not an inber gap: a `Skills`
  adapter over skill-store is a thin HTTP client (`list()` → `GET /skills`, `load(name)` →
  `GET /skills/{id}/files/SKILL.md`, and `filesLocation: 'hosted'` is exactly skill-store's case).
  **Reject dexto's choice of key.** Its canonical name is `basename(dirname(skillFile))`, and
  skill-store ingests *whole upstream repos*, so two upstreams each shipping `code-review/SKILL.md`
  is the expected steady state rather than a hypothetical — skill-store is already immune, because
  `UNIQUE(source_id, name)` lets the collision exist, `installations.target_path UNIQUE` catches it
  at install, and every join is on skill-store's own integer id. Four things worth lifting: the
  **required-description derivation ladder** (frontmatter → first non-blank non-heading line →
  a generated fallback, so no catalog row is ever bare); **returning the supporting-file list with
  the body**; **the three-layer path check** if skill-store ever serves supporting files over HTTP,
  which it already does for SKILL.md; and **one roots function** consumed by ingest, writes and
  search-path reporting, since dexto's own bug was three call sites with three different lists. One
  thing to refuse outright: the silent-drop set — a skill disappearing because someone mistyped a
  frontmatter key is exactly what this box's fail-fast directive exists to prevent.

⚠️ **bundle-store: almost nothing maps, and "bundle" is a false cognate.** In dexto a skill bundle
is *one* skill directory plus its `handlers/`, `scripts/` and `mcps/` — not a curated inheritable
set. Dexto has no composition primitive for skills at all; its nearest analogue is the image plus
`enabledTools`, fixed at deploy time, with no `extends`, no `/resolve` and no tag matching. The one
useful signal is corroboration: dexto refuses to let a skill carry tools and enforces it with a
test, which is bundle-store's own stance (skills and tools as siblings joined by id, names for
display only) arrived at independently — and the direct counterpoint to `cline.md:86`'s
"skills travel bundled inside plugins". Also note dexto's explicit **no-compat-shim** migration
stance: it removed the exported APIs outright, reasoning that it controls every consumer.
skill-store cannot assume that about its HTTP clients.

## Harness-watch — 2026-11-01: a bound on stream silence, sized from production gaps ([PR 1029](https://github.com/truffle-ai/dexto/pull/1029))

Dexto now races each read of a model stream against a 15-minute idle timer that resets on every event.
When it fires it aborts that attempt's request and throws a retryable `llm_stream_stalled`. With no
output stored yet, the step retries; with text already shown, the turn fails instead, because a retry
would duplicate the partial reply. The 15 minutes come from production data: the longest wait for a
first token in 14 days was 715 s, and no stream in 30 days ran 15 minutes. Spans record the largest gap
so the limit can be tuned.

inber's Anthropic stream has no such bound, re-verified this run: `newAnthropicClient` sets no timeout
or custom HTTP client (`agent/clients.go:172-188`), `CompleteStreaming` passes only the caller's `ctx`
(`agent/provider.go:54-55`), and the read loop blocks in `streamResp.Next()` with nothing racing it
(`agent/agent_run.go:195`). A provider that opens a stream and goes quiet holds a CLI or server turn
until someone cancels it. `agentic-design-patterns.md` (goose #10620 entry) said this in September; no
open todo carried it, so one was filed this run.

- **What inber should consider:** a per-call child context canceled by a timer reset on every event;
  canceling it aborts the HTTP read in Go, so this does not wait on todo `1c951f8d` (no `Close`). Reuse
  the partial path at `agent/agent_run.go:213-216` for the "text already shown" case, as dexto does.

**Screened:** opencode #61015 (after an overflow rejection, compaction resent the rejected conversation
because its fit check used a character estimate below the provider's count). inber's retry after an
overflow only fires if the pruner changed something (`agent/agent_run.go:228-238`), so it never resends
unchanged; the estimate-versus-provider-count gap behind it is todo `939d5fdc`. dexto #1009 (a tool
hidden from the model but callable by the host), opencode #60502/#60505 (web permissions checked on the
requested URL and each redirect; inber's web tools come from tool-store), goose #13154 and opencode
#60808 (typed overflow and retry metadata on errors; inber's overflow class is covered by `70ae784b`
and `df1de352`). codex, cline, gemini-cli, claude-code: TUI, cloud, release and bug-fix work only.

## Harness-watch — 2026-11-15: a rejected image must not break every later turn ([PR 1220](https://github.com/truffle-ai/dexto/pull/1220))

On 12 November a dexto user sent an AVIF image labeled `image/png`; the provider answered 400 "Image
could not be decoded", and every later turn failed the same way because core kept resending that
message's media. Dexto now retries a 400 once, when history has not changed and the request carries
media, with each image or file replaced by `[Image withheld: the model provider rejected the request
that carried it]`. If the retry succeeds it marks those messages `mediaWithheldAt`, so no later request
sends the media again. A request without media, or a second 400, fails as before.

inber has the same trap, verified by reading the code this run, not live. An MCP tool's image goes to
the model with the server's own `mimeType`, unchecked (`tools/mcp/client.go:461`), cast straight into
the Anthropic block (`agent/tool_result_images.go:67`); the OpenAI loop does the same
(`engine/turn_openai.go:222-247`). The tool-result message is appended to the conversation before the
next call (`agent/agent.go:649`), and a failed call leaves it there: the only repair after an error is
the thinking-signature one (`engine/turn_execute.go:45-50`). So an image the provider refuses — a type
outside jpeg/png/gif/webp, bytes that do not match the label as in dexto's case, or one over the size
limit — fails that turn and every turn after it until the session is reset. Filed as todo `1afb11bd`.

- **What inber should consider:** a fix has to choose between checking images before they enter the
  conversation (catches a bad label or size, not every bad image), withholding media after a 400 as
  dexto does (catches everything, but must tell an image 400 from other 400s), or both — and whether a
  withheld image stays withheld in the stored session.

**Screened:** opencode #64107 (a model without a known window fell back to 200k); inber's Anthropic
cap at 200k is already todo `52c9b341`. opencode #63967/#63984 (text cuts splitting characters);
inber cuts on rune boundaries in `internal/textutil`. opencode #63808/#63810 (read limits) concern the
read tool, which lives in tool-store. codex #61579–#61583 (rollout budgets) were covered on 2026-11-14.
dexto #1201 (permission modes renamed), cline #15644 (non-interactive runs default to yolo), goose,
gemini-cli, claude-code: UI, provider, release and bug-fix work only.

## Harness-watch — 2026-11-18: a field copied into every tool schema is paid for once per tool ([PR 1219](https://github.com/truffle-ai/dexto/pull/1219))

Every dexto tool schema carried a copy of `__meta.callActivity`. In a one-line chat with 43 tools
those copies were about 32,900 characters, a quarter of the fixed prompt. Dexto cut the three long
descriptions to two short examples (765 to 341 characters per tool), left the detailed guidance to
be stated once in the system prompt, and dropped zod's 180-character uuid `pattern` where
`format: "uuid"` already says it.

inber does the same thing with more bytes. `AddChainAndSidebandFields` (`agent/chain.go:115-133`)
puts the `then` schema and the `done`/`note`/`split` fields into every tool, on both routes
(`agent/agent_run.go:28`, `engine/turn_openai.go:32`). The `then` schema lists every tool name as
an `enum` (`agent/chain.go:50`), so each tool carries a copy of the whole list. Measured this run
with a throwaway test over the real registry, padded with synthetic tools:

| tools | before | after | added per tool |
|---|---|---|---|
| 6 (the registry) | 3,877 B | 11,515 B | 1,273 B |
| 20 | 5,557 B | 37,737 B | 1,609 B |
| 40 | 7,957 B | 91,517 B | 2,089 B |
| 80 | 12,757 B | 256,677 B | 3,049 B |

The number of tools a live session sends was not measured; session MCP tools join the same list.
`agentic-design-patterns.md` recorded this cost months ago and nothing was filed. Filed now as
todo `ae092191-1953-4e02-b50e-5ab252a06357`.

- **What inber should consider:** the fixed 1.2 KB per tool is mostly description prose repeated
  word for word, which dexto's fix removes; the growth with tool count comes from the `enum`. A
  fix has to decide where the guidance lives, whether the `enum` stays (dispatch is the only
  check without it, and a chained tool that does not exist is reported as a success today, todo
  `5fea3278-4009-4dcf-b715-95fc84d05ab2`), and whether every tool needs the sideband fields.

**Screened:** dexto #1252 (a flattened union schema lost its root `definitions`, so a `$ref`
pointed nowhere and xAI answered 400) is the fault inber's open todo
`6bbb440e-fe32-4202-8863-067f5ab012c7` already names. dexto #1218 (retry a 401 the host can
renew) is open todo `7983aa25-2c52-43bb-8dfc-f84ebcd8fa12`. dexto #1226 and #1203 (replace an
image or file type the provider cannot take with a note) sit beside open todo
`1afb11bd-465e-4634-9fef-e208cf7f3f5a`.

## Harness-watch — 2026-11-19: what a provider attaches to a tool call has to come back with it ([PR 1258](https://github.com/truffle-ai/dexto/pull/1258))

Dexto kept the gateway's `reasoning_details` on each tool call in history, so the next request in
the tool loop sends them back. Before, it dropped them after every step, and GPT models lost their
earlier reasoning between tool calls. The rule is general: some providers attach state to a tool
call that they expect to see again, and a harness that keeps only name, id and arguments throws it
away.

inber's chat-completions route (google, openrouter, ollama, and any unnamed provider:
`agent/clients.go:143-150`) has that loss in two places. `OpenAIToolCall`
(`agent/openai_types.go:28-32`) decodes only `id`, `type` and `function`, so anything else on a
tool call is dropped when the reply is read. And the history is kept in Anthropic form: the
conversion back into a `tool_use` block (`agent/openai_conversion.go:253-262`) would have nowhere to
put it anyway. Gemini 3 and later return a `thought_signature` under `extra_content.google` on each
tool call in Google's OpenAI-compatible API, and reject the next request in the loop when it is
missing ([VS Code report](https://github.com/microsoft/vscode/issues/296713),
[Google forum](https://discuss.ai.google.dev/t/openai-api-compatibility-broken-due-to-thought-signature-on-gemini-3-pro-preview/109823)).
I put 85% on this: a Gemini 3+ model on inber's google route fails the second call of any
multi-tool turn with a 400. That number comes from those reports and has not been measured here.
It does not bite today, as checked this run: model-store's only google models are
`gemini-2.5-pro` and `gemini-2.5-flash`, which do not enforce signatures, and this host has no
Google key (`agent/clients.go:228`). goose #13673 the same day sends thinking levels to Gemini 4, so
the newer models are what other harnesses now target. OpenRouter's `reasoning_details` would go
the same way; whether OpenRouter rejects a request without them was not checked.

- **What inber should consider:** a field on `OpenAIToolCall` (and the history block) that keeps
  provider-attached tool-call data whole and sends it back unchanged, before a Gemini 3+ model is
  added to model-store. A fix has to decide where that data lives in an Anthropic-shaped history,
  and whether it should travel when failover moves a turn to another provider; dexto keeps it only
  for named providers because OpenAI's own Responses item ids make later requests invalid. Not
  filed as a todo: no route reaches it today.

**Screened, nothing new to inber:** goose #12499 (a reply holding only thinking ended the turn
silently) — inber already stops with `ErrEmptyReply` (`agent/agent.go:610-612`, `agent/empty_reply.go:35`).
goose #12917 (an edit that changes nothing is an error) and opencode #64868 (refuse to rewrite a
file that is not valid UTF-8) belong to `edit_files`, which tool-store implements, not inber.
opencode #65034 (prompts describe one tag, code sends another) — no inber prompt describes the
`[system: …]` or `[BUDGET LIMIT REACHED]` notes it injects, so there is no mismatch to fix. dexto
#1252 was re-measured this run against the pinned SDK v1.35.0: decoding a schema into
`anthropic.ToolInputSchemaParam` drops `$defs` and `additionalProperties` outright, as open todo
`6bbb440e-fe32-4202-8863-067f5ab012c7` says.

## Harness-watch — 2026-11-26: an index into a history means nothing once the history is rewritten ([PR 1381](https://github.com/truffle-ai/dexto/pull/1381))

Dexto's compaction summary stored `originalMessageCount`, an index into the history compaction was given. Manual compaction passed the full history and overflow compaction passed the model's view, which after a first compaction starts at the summary. The reader took every count as an index into the full history, so a second overflow compaction kept ten question-answer pairs it had already summarized. The fix records the id of the first message the summary keeps and cuts there; when that message is gone it keeps everything, on the rule that repeating summarized context is safer than losing some.

inber has the same class of fault, already open as todo `3553efe9-d90e-4350-a33a-023e73817e90`. `summarizeIfNeeded` swaps the old turns for a summary (`engine/lifecycle.go:111`) and leaves `staged.FrozenIdx`, an index into the slice it just replaced, as it was. `pruneIfNeeded` reads it on the next line (`engine/turn_prepare.go:66-69`). Re-read this run: the code is unchanged, and `engine/summarize_frozen_boundary_test.go` pins the wrong answer on purpose until someone picks between resetting the boundary and freezing the summary.

- **What inber should consider:** dexto's answer is a third option for that todo: name the boundary by a message, not a position, so no rewrite of the slice can move it. inber's messages carry no ids, so this costs a field; the head-drop shift (`conversation/staged.go:58`) and the fork freeze (open todo `faf3a202-0ca2-4581-9be1-82e4e1bb8fdf`) would stop needing their own arithmetic. No new todo.

[PR 1372](https://github.com/truffle-ai/dexto/pull/1372) the same day is evidence for open todo `4ad2254d-2973-44fa-8549-c8eaff242c83`: Dexto's relay marks a tool call left `running` by a failed try as "interrupted before its result was persisted. Its external effects are unknown", and the model now gets that sentence instead of a bare "already failed". inber still tells a resumed model the call "was not completed" (`conversation/repair.go:12`).

## Harness-watch — 2027-01-02: a stopped reply's text goes into the next request ([PR 1511](https://github.com/truffle-ai/dexto/pull/1511))

When someone stopped a reply, dexto left the half-written text out of the next request, so "go on" could start again
from nothing. It now keeps the text, adds a note that the reply was stopped, and still drops its reasoning and tool
calls. In their small try, "go on" continued prose and lists 6 times of 6, and a stopped code block 0 of 3.

inber already does this on its Anthropic route (`agent/agent.go:594-603`). Its OpenAI-compatible route shows no text
before a reply is complete, so there is none to keep. One difference: inber's note carries the raw error, which for a
stop reads "context canceled", while dexto's says the reply was stopped and is continued only if asked.

- **What inber should consider:** say in the note that the user stopped the reply, so the model can tell a stop from a
  lost connection. Wording only, no todo.
