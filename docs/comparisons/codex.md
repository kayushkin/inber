# Codex Comparison

**Last reviewed**: 2026-10-29 against openai/codex@184c9c5 (2026-10-29).

**Project**: [Codex](https://github.com/openai/codex), OpenAI's coding agent for the terminal, IDE and desktop
**Language**: Rust (`codex-rs/`, about 200 workspace crates)
**Focus**: One coding agent, run by a person or a script, against OpenAI models over the Responses API
**Key Strengths**: OS-level sandboxes on three platforms, a full Responses API client (WebSocket, prewarm, encrypted reasoning replay, server-side compaction), a JSON-RPC app server that every front end shares, ChatGPT sign-in with token refresh

## Architecture Overview

The TUI and `codex exec` no longer drive the agent loop in-process. Both depend on
`codex-app-server-client` (`tui/Cargo.toml`, `exec/Cargo.toml`) and talk to the app server, which
owns `codex-core`. The app server speaks JSON-RPC over stdio or WebSocket
(`app-server-transport/src/lib.rs`), with its message types in `app-server-protocol/src/protocol/`
(`v1.rs` and `v2/`).

```
codex (cli/src/main.rs) ── tui / exec / review / login / mcp / sandbox / app-server
        │
        ▼
app-server  (JSON-RPC over stdio or WebSocket; app-server-protocol v2)
        │
        ▼
core  ── session/turn.rs ── client.rs (ModelClient) ── codex-api ── Responses API
  │          │                        WebSocket first, HTTP SSE fallback
  │          ├── tools/ (exec_command, write_stdin, apply_patch, MCP, multi-agent)
  │          ├── compact.rs / compact_remote_v2.rs
  │          └── agents_md.rs, memories/
  └── sandboxing ── Seatbelt (macOS) / bwrap + seccomp (Linux) / restricted token (Windows)
```

There is no `mcp-server` crate at this commit. `codex mcp` manages *external* MCP servers; the
client lives in `codex-mcp/` and `rmcp-client/`.

## What Codex Does Well

### 1. A full Responses API client

`core/src/client.rs` builds every request with `store: false`, `stream: true` and
`include: ["reasoning.encrypted_content"]`. Reasoning items stay in history and go back on later
turns, so the model keeps its earlier reasoning even though the server stores nothing. For
providers that are not OpenAI, it strips encrypted content from every item except reasoning and
compaction items. `prompt_cache_key` defaults to the session id (`PromptCacheKey::SessionDerived`),
and `codex-api/src/requests/headers.rs` sends `session-id` and `thread-id` headers. A comment in
`client.rs` says "ChatGPT derives cache affinity from the Responses session-id header." Subagents
add an `x-openai-subagent` header (`codex-api/src/endpoint/responses.rs`).

The OpenAI provider sets `supports_websockets: true` (`model-provider-info/src/lib.rs`). A turn
first sends a `response.create` with `generate=false` to open the socket and warm the server, then
sends the real request with `previous_response_id` and only the new items. If the socket fails,
the session falls back to HTTP for the rest of its life (`client.rs` module docs).

**Inber connection**: inber's subscription path (`agent/codex_subscription.go`) posts to the same
`https://chatgpt.com/backend-api/codex/responses` endpoint, with `store: false`,
`prompt_cache_key` set to the session id, and the same value as a `session-id` header. Its comment
records that the key alone hit the cache on 1 of 5 repeat calls and the header made it 5 of 5,
which matches the Codex comment. The gaps: inber converts chat-completion requests to Responses
and back (`agent/openai.go`, `engine/turn_openai.go`), drops reasoning items on the way back, so
each call reasons afresh, and it uses HTTP SSE only, with no WebSocket, no prewarm and no
`previous_response_id`.

### 2. Sign-in that owns its own tokens

The `login` crate runs a browser OAuth flow with PKCE (`login/src/server.rs`, `pkce.rs`) or a
device code (`device_code_auth.rs`), and stores the result in `$CODEX_HOME/auth.json` or the OS
keyring (`login/src/auth/storage.rs`). `login/src/auth/manager.rs` refreshes the ChatGPT token
when `last_refresh` is more than 8 days old (`TOKEN_REFRESH_INTERVAL`) and on a 401
(`UnauthorizedRecovery`). With a ChatGPT sign-in the base URL is
`https://chatgpt.com/backend-api/codex`; with an API key it is `https://api.openai.com/v1`.

**Inber connection**: inber reads the Codex CLI's auth file on each call, refuses any
`auth_mode` other than `"chatgpt"`, and leaves refresh to the CLI: one owner for the token, but
inber fails once the token expires if nobody has run the CLI.

### 3. Approval policies backed by real OS sandboxes

`AskForApproval` (`protocol/src/protocol.rs`) has four values: `untrusted`, `on-request` (the
default; `on-failure` is now an alias for it), `granular` (per-category allow or auto-reject)
and `never`. Sandbox modes are `read-only`, `workspace-write` and `danger-full-access`
(`protocol/src/config_types.rs`). The `sandboxing` crate enforces them:

- macOS: Seatbelt profiles (`sandboxing/src/seatbelt.rs` and the `.sbpl` files).
- Linux: `codex-linux-sandbox` applies `no_new_privs` and seccomp, and uses bubblewrap for the
  file system (`linux-sandbox/src/lib.rs`). Landlock remains only as a hidden opt-in,
  `--use-legacy-landlock` (`linux-sandbox/src/linux_run_main.rs`).
- Windows: a restricted token (`windows-sandbox-rs/src/token.rs`, `CreateRestrictedToken`) with
  ACL-based write and read limits. `codex sandbox` runs any command inside the same sandbox.

**Inber connection**: inber's modes (observe, assist, autonomous in `guard/guard.go`) decide
*which tools* may run; `engine/build_hooks.go` `buildToolRefusal` refuses the rest. Assist mode
refuses every call that needs approval, because no approver exists. Nothing limits what an
allowed tool does once it runs: tools run in-process or as subprocesses on the host. Codex
answers both questions: whether to run, and how far the process can reach.

### 4. Tools built for long-running shells

The shell tool is `exec_command` plus `write_stdin` (`core/src/tools/handlers/shell_spec.rs`,
`handlers/unified_exec/`), so the model can start a process, read part of its output, and type
into it later. `apply_patch` has its own crate and handler. Other tools include `view_image`,
`plan`, `request_user_input`, `request_permissions`, tool search and MCP resources (`handlers/`).

**Inber connection**: a handle the model can poll and write to would let inber agents drive
servers, REPLs and long builds.

### 5. Subagents with limits

`core/src/tools/handlers/multi_agents_spec.rs` defines `spawn_agent`, `send_input`,
`send_message`, `followup_task`, `resume_agent`, `wait_agent`, `list_agents`, `close_agent` and
`interrupt_agent` (a v1 and a v2 set). Defaults: at most 6 agent threads and depth 1
(`DEFAULT_AGENT_MAX_THREADS`, `DEFAULT_AGENT_MAX_DEPTH` in `core/src/config/mod.rs`).

**Inber connection**: inber has one `spawn_agent` tool (`agent/registry/spawn_tool.go`) with
`MaxSpawnDepth` (default 2, `server/config.go`); Codex adds a thread cap and more verbs.

### 6. Compaction on the server

When the provider declares `RemoteCompactionSupport::V2`
(`model-provider-info/src/capabilities.rs`), Codex sends `compaction_trigger` items over the
normal Responses endpoint and gets back a `Compaction` item with encrypted content
(`core/src/compact_remote_v2.rs`). It can run this in the background before the limit is hit
(`session/async_compaction.rs`). Other providers get local summary compaction
(`core/src/compact.rs`). The trigger is `model_auto_compact_token_limit`. I found no separate
`/responses/compact` path in `codex-api` at this commit.

**Inber connection**: inber compacts on the client (`conversation/summarize.go`, `stash.go`,
`manage_tool_pruning.go`). That works with any provider, but on the subscription path it pays for
a summary call that the server could do.

### 7. AGENTS.md and memories

`core/src/agents_md.rs` walks from the project root (found by `.git` by default) down to the
working directory and joins every `AGENTS.override.md` or `AGENTS.md` it finds, capped at 32 KiB.
The memories pipeline (`memories/README.md`, `core/src/memories/`) summarizes old sessions with a
model in the background, then a consolidation agent merges them into files under a memories root.

**Inber connection**: inber loads no AGENTS.md; an agent's identity and instructions come from
always-load memories (`engine/turn_prompt.go`). Its memory is the memory-store module (SQLite
with embeddings) wrapped by `memory/`, which recalls by search rather than by consolidated files.

## What Inber Could Adopt

1. **Replay encrypted reasoning on the subscription path (HIGH).** Ask for
   `reasoning.encrypted_content`, keep reasoning items in the session, and send them back. The
   chat-completion conversion is what drops them, so this means carrying them beside the
   chat-completion history.
2. **An OS sandbox for shell tools (HIGH).** Wrap subprocess tools in bubblewrap with seccomp on
   Linux, using Codex's read-only and workspace-write split as the model.
3. **An approver for assist mode (MEDIUM).** Route `NeedsApproval` to a person through the bridge
   instead of refusing. Codex's `granular` policy shows how to approve by category.
4. **Server-side compaction where offered (MEDIUM).** Use `compaction_trigger` on the subscription
   path; keep `conversation/summarize.go` for every other provider.
5. **Interactive shell sessions (MEDIUM).** An `exec_command` / `write_stdin` pair.
6. **WebSocket with prewarm (LOW).** Faster turns, but the endpoint is undocumented and HTTP works.

## What's Different

| Dimension | Codex | Inber |
|-----------|-------|-------|
| **Language** | Rust | Go |
| **Main model path** | OpenAI Responses API | Anthropic (`anthropic-sdk-go`, `engine/engine.go` `RunTurn`) |
| **OpenAI transport** | WebSocket first, HTTP SSE fallback | HTTP SSE only, via chat-completion conversion |
| **Reasoning across turns** | Encrypted reasoning replayed | Dropped; each call reasons afresh |
| **Token refresh** | Owns it (8-day and on-401) | Leaves it to the Codex CLI |
| **Safety** | Approval policy plus OS sandbox | Tool modes plus limits (`MaxTurns`, `MaxInputTokens`, `MaxCost`, `MaxDuration` in `engine/engine_types.go`); no sandbox |
| **Secret leaks** | Redacts secrets in generated memories | Redacts secrets in every outbound request (`agent/redaction.go`, `redact/`) |
| **Front ends** | TUI, exec, desktop, IDE over app-server JSON-RPC | Server with llm-bridge routes (`server/api_bridge.go`) |
| **Subagents** | Nine verbs, 6 threads, depth 1 | `spawn_agent`, depth 2 |
| **Compaction** | Server-side (v2) or local summary | Local summary, stash and tool pruning |
| **MCP** | Client (`codex-mcp`, `rmcp-client`) | Client (`tools/mcp/`) |
| **Project instructions** | AGENTS.md walk | Always-load memories |

## Key Takeaway

Codex is one agent built mainly for one provider (others work, with fewer features), and it uses that provider fully: encrypted reasoning,
WebSocket reuse, server compaction and cache headers. Inber already borrowed the cache headers and
the endpoint, and its own measurement agrees with Codex on why the `session-id` header matters. The
two things most worth taking next are reasoning replay, which changes answer quality on every
subscription call, and an OS sandbox, which inber has no answer for today. Codex's per-tool
approval policy also shows what inber's assist mode needs to become useful: someone to ask.

## 2026-11-09: one recovery path for context-window errors, whatever the transport

[#60482](https://github.com/openai/codex/pull/60482) sends `context_length_exceeded` from HTTP 400,
status-less events and SSE through one shared parser, so manual compaction can retry with less
history, and it ends a stream as soon as it reports the failure. inber also has one recovery path
(prune to half the window, retry once), but the retry ignores how the first call was made. A
streamed call that fails on context length is retried through `a.provider.Complete`
(`agent/agent_run.go:252`), so the retried reply sends no `delta` events and runs with no stream
idle bound. Its text reaches the chat only in the turn's final `done` event.

- **What inber should consider:** retry through the same streaming branch the call started on.
  Filed as todo `25ef6454-54c4-4c7c-a652-d6850782b330`.

## 2026-11-13: a dedup cache must forget what compaction removed

[#61390](https://github.com/openai/codex/pull/61390) fixes a pair of mechanisms that each worked
alone: compaction dropped context the client had injected, and deduplication then refused to
resend it because the value had not changed. Codex now tracks injected items by history id and
restores the live ones after compaction. inber has the same pair. Its read cache
(`agent/read_cache.go:111`) answers a re-read with "already in context … read earlier this turn",
and it is scoped to the turn on the premise that this turn's reads are still in the transcript.
They need not be. The mid-turn prune (`agent/agent_run.go:135`, from `engine/build.go:119`) ages
messages by counting user-role messages (`conversation/manage.go:75-82`), and each tool_result
counts, so a long tool loop summarizes its own reads after 3 round trips and drops them after 10.
A throwaway test against `PruneConversation` on 2026-11-13 turned a 3400-byte read from 11 round
trips back into `[read_files: dropped - too old, 3400 bytes]`, while the cache still held it.

- **What inber should consider:** after any prune that changed the slice, clear or narrow the read
  cache, or keep the pruner off the current turn's results. Filed as todo
  `dbbd2104-8df7-4def-bb99-c661ec07c84f`; the todo lists the choices without picking one.

## 2026-11-14: a spend budget is checked before each new piece of work, not once per turn

Codex's rollout-budget series checks the budget again at every point where new spending can
start: [#61578](https://github.com/openai/codex/pull/61578) after a tool call gets its execution
slot, and again just before the handler or MCP handoff runs;
[#61582](https://github.com/openai/codex/pull/61582) before every model request, hook and
compaction, through one gate shared by the whole tree of threads. A response that has already
been paid for is kept even when its bill uses up the budget. Work already running may finish, and
no new work starts. [#61581](https://github.com/openai/codex/pull/61581) records the stop as a
neutral `developer` marker, so the transcript does not blame the user for the interruption.
inber checks `max_cost` only at the top of `RunTurn` (`engine/engine.go:270`), and adds the
turn's cost only after the turn ends (`engine/turn_postprocess.go:87`). The hook that runs before
each API call (`engine/build_hooks.go:38`) checks tokens, tool calls and response time, but not
cost. So one turn of up to `MaxAPICallsPerTurn = 50` round trips can spend any amount, and on a
session's first turn the cap does nothing. (Found by reading the code at baf1332; not reproduced
by a run.)

- **What inber should consider:** price the turn so far inside `buildLimitCheck` from the usage
  fields `TurnResult` already carries, and decide whether hitting the cap mid-turn should force a
  summary call (more spending past the cap), stop at once, or stop and leave a marker as codex does.
  Filed as todo `764feeb0-a9bb-4568-98c8-f4dbe80f7807`, which leaves that choice open, along
  with whether a child's spend counts against its parent's cap.

## 2026-11-16: the date goes into the context, and which day it is matters

[#61897](https://github.com/openai/codex/pull/61897) adds an opt-in `utc_environment_date`
feature. Codex already tells the model the current date in its environment context, as
`<current_date>` in local time; the flag sends it as `<current_date_utc>` instead, and records
the time basis in the environment snapshot so that a switch between the two sends an update even
when the date itself has not changed. The point is that "today" depends on the clock you read it
from, and the model should be told which clock that is.

- **What inber should consider:** inber does not tell the model the date at all. Nothing in
  `engine/`, `agent/`, `conversation/` or `memory/` reads the clock into the prompt, the volatile
  context holds only memories, fleet status, injectors and queued notes
  (`engine/volatile_context.go:5-10`), and the only injectors are fleet status and session status,
  for the orchestrator alone (`server/session_context.go:14-21`). So an inber agent asked for
  "tomorrow", a due date or a `due_at` works the day out from its training cutoff. The volatile
  context is the place for it, since a per-turn date there leaves the cached prefix alone. The open
  choice is the clock: this host runs on UTC, while its operator is on Pacific time, which is a day
  ahead of UTC from 5 pm Pacific. Filed as todo `388f84a5-3461-4897-b831-a3343656ff9f`, with that choice left open.

## 2026-11-20: drop the echoed tool list; keep pinned history outside the compaction budget

[#62863](https://github.com/openai/codex/pull/62863) sends `x-codex-exclude: tools` on every
Responses request, so the stream's `response.*` events stop repeating the request's tool
definitions. That is bytes on the wire, not tokens. inber's subscription route sends no such
header (`agent/codex_subscription.go:129-136`) and gets the tool list back in the events it reads
up to `response.completed` (`:335`); with the sideband fields, six tools are about 11.5 KB.

[#62677](https://github.com/openai/codex/pull/62677) and
[#62654](https://github.com/openai/codex/pull/62654): an item marked as pinned survives compaction
whole and in order, outside the token budget the rest of history shares, and its retention is set
separately for the thread itself and for spawned children. inber's compaction has no pin: it keeps
the last N turns and summarizes everything older (`conversation/summarize.go:39-47`), so the
user's original request survives only as the summarizer chose to restate it.

- **What inber should consider:** add the header after one probe on the subscription route,
  checking that `response.completed` still carries usage and output. Consider a pin flag on
  messages that compaction copies through, starting with the first user message of a session.
  Neither is a defect.

## 2026-12-01: a child's report is kept until the parent's transcript holds it

[#65076](https://github.com/openai/codex/pull/65076) stops forwarding a V3 worker's final
answer by itself: the worker sends its result with `send_message` and frees its slot with
`stop_agent`. Codex then tracks each accepted report until it is written to the parent's
rollout, and keeps an unread one for the next turn when the turn it started is interrupted;
its test resumes a worker that was evicted while idle and checks that its report reaches
the parent's rollout exactly once. opencode
[#63416](https://github.com/anomalyco/opencode/pull/63416) closes the same hole after a crash:
acknowledging a child's report marks the parent's inbox row in the same SQLite transaction
that removes the outbox row, so a restart can still wake the parent.

inber keeps a child's result only in the goroutine that delivers it. Read today:
`deliverResult` drops it with a log line when the parent is no longer in memory
(`server/spawn_delivery.go:47-51`), and when the turn it starts on an idle parent fails, the
error is logged and nothing retries (`:143-146`). One such failure is a parent over its guard
limit: `RunTurn` returns before the message is logged or added to the conversation
(`engine/engine.go:268-279`), so the parent's side keeps only the first 500 characters, in the
request row (`server/server.go:380`).

- **What inber should consider:** this is decision 3 of open todo
  `cbfe6444-b3de-478f-8adf-79336b3cc89b` (where a result goes when the parent is gone). Both
  upstream fixes answer it the same way: the report is a stored row that is deleted only once
  the parent's transcript has it, and startup replays what is left. Where such a row would
  live in inber's store is part of that decision. No new todo.

## 2026-12-06: the model is told its sub-agent limit, and a slot frees when the child ends

[#65972](https://github.com/openai/codex/pull/65972) puts the sub-agent concurrency limit in
the multi-agent role instructions (agents already saw how many slots were free) and says how
to raise it; [#65897](https://github.com/openai/codex/pull/65897) and
[#65907](https://github.com/openai/codex/pull/65907) let the user change it for the session or
save it as a default; [#65895](https://github.com/openai/codex/pull/65895) ties each slot to a
thread id and clears it when the thread leaves the registry, so a worker is never counted
twice and a finished one stops counting.

inber, read today: `spawn_agent`'s description (`server/spawn_tools.go:76-78`) names neither
`MaxSpawnDepth` nor `MaxChildrenPerAgent`, so the model learns a limit only from the error
(`server/spawn.go:191`). The children count is `len(parent.Children)` (`:188`), a list that is
appended (`:313`) and never pruned, so it counts every child the session has had since the
process loaded it, not the ones still working.

- **What inber should consider:** open todo `d39c81b2-7c05-47a2-9b92-5ef11e0ef88e` and
  `docs/comparisons/agentic-design-patterns.md` (around line 10802) already leave open whether
  this is a concurrency cap or a lifetime cap. Codex's answer is a concurrency cap the model can
  see. Whichever the todo picks, the description should state the limit, since a
  limit the model cannot see shows up only as a failed call.
  [#65950](https://github.com/openai/codex/pull/65950) and
  [#65952](https://github.com/openai/codex/pull/65952) (environment details and the
  `request_user_input` schema moved behind a lookup) are more evidence for section 5 of
  `docs/papers/2026-12-harness-research.md`. No new todo.

## 2026-12-07: the model looks up its sub-agent choices, and is told when they change

[#66068](https://github.com/openai/codex/pull/66068) adds `list_agent_models`, an argument-free
tool that lists the models a `spawn_agent` call may name, with their reasoning efforts, read
from the current catalog. [#66163](https://github.com/openai/codex/pull/66163) compares that
list before each request and, when a catalog refresh has changed it, adds a developer message
telling the agent to look again before it picks.
[#66170](https://github.com/openai/codex/pull/66170) adds a flag that keeps the catalog out of
the context and out of `spawn_agent`'s description.

inber, read today: `spawn_agent` lists the agent names in its `agent` parameter
(`server/spawn_tools.go:71-72`), built once when the session is created
(`server/session_creation.go:178`). The spawn itself checks the live map
(`server/server.go:219`), which `PATCH /api/agents/config` replaces with a fresh read of
agent-store (`server/api_agent_config.go:197`, `:209`). After such a PATCH, a session built
earlier offers a list that disagrees with what spawn accepts: an agent removed from
agent-store is still offered and refused as "unknown agent", and one added since is accepted
but never offered. The `model` parameter says only "Model override (optional)"
(`server/spawn_tools.go:90-93`), and an unknown name goes out under a guessed provider (open
todo `7ec4c2da-7426-41ab-bf52-af74c8e50218`).

- **What inber should consider:** the list sits in the cached tools block, so rebuilding it
  each turn would change the cached prefix whenever the roster changes. Codex keeps the list
  fixed and says when it has gone stale; inber could compare the roster a session was built
  with to the live one before each turn and add one line when they differ, and offer model
  choices the same way, by lookup rather than in the description. The reload writes the map
  with no lock (open todo `aace7fc1-7146-43f9-9836-77706afbff8e`). Not filed: the mismatch
  needs an agent-store change followed by that PATCH, and the fix is the choice above. No new
  todo.

## 2026-12-08: a parent can narrow what its child may use, and the grant survives a resume

[#66257](https://github.com/openai/codex/pull/66257) adds `environment_ids` to `spawn_agent`.
The parent names which of its execution environments the child may use, an empty list grants
none, and the grant holds for the child's later turns and for its own children. It is saved at
spawn and restored on resume.

inber's `spawn_agent` takes `agent`, `task`, `model`, `fork` and `timeout_seconds`
(`server/spawn_tools.go:75-103`), so a parent cannot narrow its child. A session's own disabled
tools have been saved beside its transcript and put back when it is rebuilt since 25 September
(`server/session_creation.go:488`, `session/disabled_tools.go`). Whether a fork or a spawn
inherits its parent's set is still open, because it turns on whether the set is a containment
boundary or a behavior setting (todo `65301d09`). codex answers that question for its grant: it
binds the child and the child's own children.

Two more are evidence for open todos. [#66370](https://github.com/openai/codex/pull/66370)
writes a scheduled run's prompt, which reached the turn only as context, into the turn's
history, so a reloaded turn shows what it answered; inber's mid-turn injected message never
enters `session.jsonl`, whose only user writes are a turn's input (`engine/engine.go:278`,
`engine/lifecycle.go:286`; todo `31cae01a`). [#66229](https://github.com/openai/codex/pull/66229)
folds its list of command sessions, which repeated an explanation and a status for each one,
into one line of the model's context; inber's fleet status writes a line, and a task line, for
each other live session into every turn's context (`engine/fleet_status.go:14-54`,
`engine/turn_prompt.go:136`; todo `3aa890b9`).

- **What inber should consider:** codex's grant is evidence for the containment reading in todo
  `65301d09`: a narrowing the parent chose binds every descendant and survives a resume. Letting
  a parent narrow a child's tools at spawn is a feature to weigh with that decision, not a
  defect. No new todo.

## 2026-12-09: what an interrupted turn keeps, and a deadline set twice in a day

Four PRs are evidence for open todos, and a pair of them is a caution.

[#66464](https://github.com/openai/codex/pull/66464): when an approval prompt interrupted a
turn, the completion of a command already running beside it was lost; codex now keeps it.
inber's resumed session tells the model an unanswered call "was not completed" without knowing
whether it ran (todo `4ad2254d`).

[#66469](https://github.com/openai/codex/pull/66469): when the provider refuses a request for
its combined size, codex removes the oldest audio clip, tries again, and saves the trimmed
history. inber leaves a refused image in the conversation, so every later turn fails the same
way (todo `1afb11bd`).

[#66531](https://github.com/openai/codex/pull/66531): a steer queued while a compaction ran is
sent in the first request after it. inber, read today, puts back an injected message that the
turn never read (`server/session.go:239`), so it is not lost. Where a steer lands in the
transcript is todo `b3ef9c69`.

[#66480](https://github.com/openai/codex/pull/66480): manual review of approvals is the default
again, and the automatic reviewer is something a user turns on. A data point for todo
`d1e28770`, where a session MCP tool in inber is never held for approval at all.

[#66435](https://github.com/openai/codex/pull/66435) gave the loading of project instructions a
10-second deadline, because a stalled file read could hang a session at startup.
[#66604](https://github.com/openai/codex/pull/66604), a day later, raised it to five minutes,
because slow loads ran out the 10 seconds and failed the turn. Claude Code 2.1.340 made the
same correction the same week, from 20 seconds to five minutes for a file read or edit.

- **What inber should consider:** nothing new to build. When a deadline is put on a single tool
  call (todo `d9af91f9`), take the number from measured calls: codex multiplied its new one by
  30 a day after setting it, and Claude Code raised its own by 15. No new todo.

## Harness-watch — 2026-12-10: an MCP launcher's children, and a compaction reported as an answer

[#66779](https://github.com/openai/codex/pull/66779): codex now waits at shutdown for a stdio
MCP server's whole process group to exit, and kills the group if it does not, because a
launcher can exit while the server it started keeps running. inber does neither:
`Client.Close` closes the pipes and kills only the process it started, with no process group
(`tools/mcp/client.go:519-550`, the kill at `:540`). Of the 16 stdio MCP servers in tool-store,
11 start through `npx` and 3 through `docker run -i --rm`. Measured today, closing in inber's
order: `npx -y @modelcontextprotocol/server-sequential-thinking` (3 processes) and
`npx -y @playwright/mcp@latest` after one navigation (11 processes, Chrome among them) were all
gone within a second, because each server exits when its input closes. I expected a leak at
about 60% before the test, so the measurement moved me. The `docker run` servers were not
tested, because no image for them is on this host.

- **What inber should consider:** nothing to build until a server turns up that ignores closed
  input. Running the same test against one `docker run` server would settle the rest. No new
  todo.

[#66839](https://github.com/openai/codex/pull/66839): codex no longer reports a sub-agent's
standalone compaction to the parent as a finished turn. In inber only the end of a spawned run
calls `deliverResult` (`server/spawn.go:489`, `:506`), so a compaction cannot reach the parent.
Nothing to do.

## Harness-watch — 2026-12-11: a rate limit that says when it ends

[#66969](https://github.com/openai/codex/pull/66969): when a provider's 429 ends a turn or a
compaction after codex's retries, the error now carries the provider's retry time as an
absolute UTC deadline, so the advice stays true when the error is replayed on resume; with no
usable delay it says to try later and check the provider's limits. inber's two OpenAI-shaped
sends never get that far. Each sends once and turns any status but 200 into
`API error %d: …` (`agent/openai.go:101-113`, the chat-completions route;
`agent/codex_subscription.go:139-148`, the Responses and Codex-subscription routes), the turn
returns it (`engine/turn_openai.go:112-114`), and `recordModelHealth` writes it against the
model (`engine/failover.go:121`). No Go file in the repo reads `Retry-After` or names status 429.
The Anthropic route gets two retries for free: anthropic-sdk-go v1.35.0 defaults to
`MaxRetries: 2`, retries 408, 409, 429 and 5xx, and waits as `Retry-After-Ms` / `Retry-After`
say (`internal/requestconfig/requestconfig.go:173`, `:247-269`, `:293-301` in the module
cache).

- **What inber should consider:** a transient refusal should get the same handling on every
  route, and the provider's retry time should reach whatever decides, whether that is a retry
  in place, a failover, or the health record. Filed as todo
  `bfdedd72-3ff8-498a-b106-0d009f9fcf42`, which names the three choices a fix has to make.

[#67010](https://github.com/openai/codex/pull/67010): two shell tool descriptions promised a
10,000-token default that Code Mode did not apply. inber's own descriptions that state a
default were checked against the code and match: `spawn_agent`'s "default 300"
(`server/spawn_tools.go:100`) against `defaultSpawnTimeout = 5 * time.Minute`
(`server/spawn.go:23`), and `memory_search`'s "default: 10" (`memory/tools.go:56`, applied at
`:63-65`). `memory_save`'s importance default is todo `3894ac0a`.

## Harness-watch — 2026-12-13: a forked thread keeps its parent's permissions, and the fork is checked

Five PRs merged on 12 December make a fork or a resumed thread start from the permissions its
parent holds now, not from launch defaults:
[#67519](https://github.com/openai/codex/pull/67519) (`codex fork` inherits the parent's
workspace roots and sends only the settings the user chose, then checks the server's answer
against what was asked and the managed requirements before it accepts the fork),
[#67512](https://github.com/openai/codex/pull/67512) (a TUI fork lets the server resolve the
parent's confirmed permissions, then checks the child's directory, roots, sandbox, profile,
approval policy and reviewer before switching to it, and rejects a mismatch),
[#67507](https://github.com/openai/codex/pull/67507) (queued input does not carry the previous
thread's overrides into the next), [#67508](https://github.com/openai/codex/pull/67508) and
[#67511](https://github.com/openai/codex/pull/67511).

inber's spawned child starts from nothing. Both the plain and the forked path build it from an
empty `RunRequest` (`server/spawn.go:296`, `server/session_forking.go:59`), an empty mode is
`Unset`, and `CheckTool` allows every tool for `Unset` (`guard/guard.go:160`, `:185`). So a
parent in Assist can start a child that runs `shell_commands` or `deploy` with no approval.
Read again today against the code. This is open todo `9eeba694`, whose question is whether a
child inherits its parent's mode.

- **What inber should consider:** codex's answer has two parts, and a fix for `9eeba694` has to
  decide on each. Does the child take the parent's current mode unless the request names a
  stricter one? And does the server check the child's guard against the parent's before the
  child's first tool call, refusing the spawn on a mismatch? Papers 2611.18999 and 2611.40109
  argue for the same bound (`docs/papers/2026-12-harness-research.md`, entry 21). No new todo.

## Harness-watch — 2026-12-15 ([#68027](https://github.com/openai/codex/pull/68027)): a reply is finished at its last event, not at the end of the body

codex found that a Responses stream "can emit `response.completed` before the HTTP/1.1 chunked
transfer ends". It now closes its event channel at that event and reads on for at most 100 ms,
only so that the connection can go back to the pool. The reply is whole either way.

inber reads the same stream to the end of the body and judges it there.
`chatCompletionFromResponsesStream` stores the terminal event (`agent/codex_subscription.go:335-336`),
keeps reading (`:299`), and after the loop returns any read error (`:346-348`) before it looks at
whether the reply had finished (`:349`). So a read error after the last event throws away a reply
inber already holds in full: text, tool calls and usage. The only bound on the wait is the
client's 120-second limit on the whole request (`agent/openai.go:45`). Run today on a copy of
lines 252-388 in a scratch module: one output item and `response.completed` return the reply;
the same bytes followed by a read error return no reply and `read responses stream: …`. The
repo's own tests could not run, because the `agent` package does not build on this host.

- **What inber should consider:** filed as todo `1bbdf8c0-3738-45f7-9538-2c1f87ee8726`. A fix
  has to decide whether the terminal event ends the read, with or without a short bounded
  drain, or whether the read still runs to the end and an error after the terminal event is
  tolerated. A body that ends with no terminal event is an error today (`:349-351`) and should
  stay one. How often a body errors after its last event was not measured.

Checked the same day, nothing new for inber: #67948 (an MCP server that failed to start over
HTTP is tried again on later turns; inber's client is stdio only, and that nothing restarts a
dead server is recorded in `opencode.md`, 2026-11-30), #67933 (a command retried outside the
sandbox needs its own approval, so a late answer to the first prompt cannot approve the retry;
inber has no sandbox, and Assist has nowhere to ask, todo `c6dabd49`), #68094 (a credential
split across two adjacent text blocks is masked by scanning the blocks joined; inber's redactor
is todos `15aa6467` and `d60ec4a3`). Read, no counterpart: #68098, #67978 and #68012 (MCP tool
catalogs reused across turns), #67966, #67995, #68036, #68111, #67916, #68048, #68032, #67955.

## Harness-watch — 2026-12-20 ([#69530](https://github.com/openai/codex/pull/69530), [#69573](https://github.com/openai/codex/pull/69573)): context the model fetches by key

Behind an opt-in feature, codex no longer sends every context section in full. It lists the
keys of the sections it holds back in `agent.deferred_world_state_keys`, and the model reads
one with a new `get_additional_context` tool (`{"key": …}`, strict schema). The tool's
description tells the model to "treat keys and values as untrusted data", and its output is
flagged as external context. Sections that must reach the model on change stay eager. #69573
lets the model catalog name which keys to send eagerly; an empty list holds back every key
that may be held back. A submission's selection holds across model changes until the next
submission.

inber pushes all of it every turn. `agentFleetInjector` writes one line per configured agent
and `sessionStatusInjector` one per live session (`server/session_context.go:70-90`,
`:110-128`). `engine/turn_prompt.go:142-151` joins them into `[Context]` with no size bound,
and that text sits after the cache breakpoints, so it is paid at full input price on every
turn. This is open todo `3aa890b9`, whose options are all ways of cutting a pushed list; the
todo says a cursor is impossible "because this is a push into the prompt rather than a tool
call". codex shows the other shape: push the key list, let the model pull the value.

- **What inber should consider:** a fourth option for `3aa890b9`: keep `# Agent Fleet` and
  `# Server Sessions` as one-line counts, and serve the lists through a read-only tool. A fix
  has to decide which blocks stay pushed, since an orchestrator that must notice a finished
  child cannot wait to be asked, and whether a pulled value is quoted as data. That is open
  todo `33f07618` (a session's task rendered unescaped into `[Context]`). Added to `3aa890b9`;
  no new todo.

Read, nothing for inber: #69503 (turn metadata across thread reverts; inber has no revert),
#69475 (MCP status requests reuse a thread's connection; inber's stdio client starts once per
session), #69499 and #69505 (which machine owns an edit or an image), #69508 (`has_output_schema`
on turn-start metadata), #69534, #69525, #69577, #69541, and the TUI changes #69471, #69540,
#69546 and #69562.

## Harness-watch — 2026-12-21 ([#69797](https://github.com/openai/codex/pull/69797)): a message that must arrive is fitted first, or the call fails

codex's Guardian reviewer reads posts sent to it, such as "Stop the release", and could lose one
when the input budget had room only for a truncation warning. It now reserves room for the whole
batch of unread posts beside the review mail before it adds optional transcript history, keeps
the batch across compaction retries, and moves its inbox cursor only once the posts are
recorded. If the batch still cannot fit, the call returns `ContextWindowExceeded` instead of
going out without it.

inber has both halves of this problem and has settled neither. Its emergency head-drop keeps the
last `KeepRecentTurns*2` messages by count and cuts at the first message that starts a user turn
(`engine/build.go:134-158`); a mid-turn steer counts as one (`conversation/message_utils.go:20-23`),
so the cut can land there (open todo `b3ef9c69`). And a retry after a context-length error that
still does not fit is sent anyway (`agent/agent_run.go:216-226`, open todo `939d5fdc`, whose
step 2, retry or fail, is the operator's).

- **What inber should consider:** codex is the second harness, after cline #12804, to fail
  rather than send a request without the part it must carry. That is evidence for one answer to
  `939d5fdc`, not the decision. A fix along codex's lines has to decide which of inber's
  messages must arrive: the user's prompt, a steer, a finished child's result. Added to
  `939d5fdc`; no new todo.

Read, nothing for inber: #69793 and #69790 (more Guardian review context; inber has no reviewer
model), #69733 (MCP discovery while slow servers start; inber starts a session's servers one
after another, each call bounded at 30 seconds, `server/session_mcp.go:86-110`,
`tools/mcp/client.go:54`), #69726 (a client can refuse implicit project trust; inber has no
trust step), #69799 (host-set sub-agent limits), #69705 (Code Mode catalogs), #69666, #69723,
#69720, #69722 and #69811.

## Harness-watch — 2026-12-24 ([#70403](https://github.com/openai/codex/pull/70403)): what a fork inherits is saved in the fork's own record

A codex transcript can name an environment by a short ID. A resumed or forked session that had lost
the table behind those IDs could give the same ID to another machine. codex now saves the table with
the session, checks it on resume, and refuses a missing or conflicting entry rather than assign a
new one.

inber has one inherited value that is not saved. A fork of the same agent takes the model its
parent's caller chose (`server/session_forking.go:67-76`). `recordChildSession` writes that model to
the child's row only for kind `"fork"` (`:126-135`), and a fork made by `spawn_agent` is recorded as
`"spawn"` (`server/spawn.go:293-294`, `:332`). So when the child is rebuilt from its row it goes
back to its agent's own model, and nothing is logged. Read, not run; prediction_000954 (95%).

- **What inber should consider:** save the model by the rule that inherits it (same agent, model
  set), not by the row's kind. Filed as todo `46af2a45-23ed-48f0-8d60-f80097e1515f`.

**[#70444](https://github.com/openai/codex/pull/70444): readiness is reported when asked for, not
pushed.** Behind a flag, codex leaves an environment's status out of the prompt, because it can be
stale by the time a tool runs, and answers it in lookups and tool results. inber writes each other
session's running time and last turn into `[Context]` once per turn (`engine/fleet_status.go:44-49`,
`engine/turn_prompt.go:136`), where the figures age through the turn. Added to open todo `3aa890b9`
as evidence for its fourth option; no new todo.

**[#70397](https://github.com/openai/codex/pull/70397): a declined command has no exit code**, so
codex no longer shows `-1` for one. inber's nearest number that is not what it says is
`requests.turns`, which holds the count of tool calls (`server/server.go:393`, `:420`,
`server/spawn.go:412`) and goes to the bridge as `num_turns` (`server/api_bridge.go:492`). Of 196
completed requests with an answer, 102 say 0. Filed as todo
`0e1fbfac-6d33-493e-adfc-f700b3fbd1b3`.

Read, nothing for inber: #70409 (an imported session resumes from its latest compaction summary;
inber's stored transcript is already the compacted one), #70406 (the size of each context section
recorded before they merge), #70394, #70348, #70342, #70337 and #70352.

## Harness-watch — 2026-12-25 ([#70628](https://github.com/openai/codex/pull/70628)): one bad MCP reply fails one call, not the connection

A single MCP reply over 8 MiB used to close codex's connection to that server, and every other call
on it failed too. codex now reads past the long line, finds which call it answers, and fails only
that call. The error warns that the tool may already have done its work.

inber's line limit is 64 MiB, and a longer line still ends the connection. Open todo `fb0dd7cc` asks
about that and now carries codex's answer. Reading the same client turned up two faults that can
happen sooner. Both were reproduced today with the unmodified `tools/mcp/client.go`:

- **Every call is given up on after 30 seconds** (`tools/mcp/client.go:54`, `:385-386`) when the turn
  has no deadline, and a bridge session's turn has none. The bridge's `generate_image` took 66 to 187
  seconds in the four real calls on record. The picture is still made and shown to the person, while
  the model is told the call failed. inber's two stored calls passed at 19.6 and 23.8 seconds, for a
  green circle and a flat cat. Two earlier entries here call the 30 seconds "the same default" as
  another harness's; neither checked it against a tool inber is given.
- **The request is written under the client's lock with no deadline** (`:365-373`). With a server
  that had stopped reading, a 1 MiB call with a 2-second deadline was still blocked after 40 seconds,
  and so was a small call made after it.

- **What inber should consider:** a limit that fits the tool, a `notifications/cancelled` when it
  gives up (the MCP specification asks for one), and writes that respect the call's deadline. Filed as
  todos `2959c54b-01cc-4501-9b16-80b404f64571` and `49449eb9-2dad-4625-95b4-542f3b7f3d9c`.

**[#70646](https://github.com/openai/codex/pull/70646): new session logs are readable by their owner
only** (0600, folders 0700). inber creates transcripts, its databases and its logs 0644 in 0755
folders (`session/session.go:107-125`, `server/session_management.go:162-171`). An earlier entry in
`goose.md` left this unfiled because the host has one user. It has one person, but nginx and Postgres
run under accounts of their own, and both can read all 365 stored transcripts. Filed as todo
`d2074bcf-ef28-4cbf-81b0-947bd8951e35`.

Read, nothing for inber: #70549 (a worker keeps an offline remote machine in its list), #70539 (plugin
reads tied to one filesystem), #70544 (two writers creating one folder; Go's `MkdirAll` allows it),
#70552, #70545, #70558, #70606, #70557, #70550 and #70541.

## Harness-watch — 2026-12-27 ([#71130](https://github.com/openai/codex/pull/71130), [#71037](https://github.com/openai/codex/pull/71037)): whose words are these? Two answers in one day

94 commits since the last run, nearly all in the Python and TypeScript SDKs. Both can now hand a
thread text the user did not type, such as a build log, and they disagree on its standing. Python's
`add_context` puts it in as a tool output, with less authority than the user, and refuses while a turn
is running. TypeScript's `queueContext` joins it to the question in one user message, and the docs now
warn that a command in a queued log "would have the same authority as the user's question".

inber does the second, without the warning. Text from other agents waits in a queue and is joined to
the operator's next prompt as one user message (`server/session.go:158-160`).

- **What inber should consider:** give such text less standing than the operator's. codex's way cannot
  be copied as it is, because Anthropic refuses a tool result that answers no call. Added to open todo
  `ceedbf75-fe23-43a2-aa2f-5fb90a5f67cd`.

Also read, nothing for inber: #71104 and #71059 (a tool check that errors, times out or is cancelled
blocks the call; the same rule open todo `c6dabd49` will need), #71099 and #71116 (a cost estimate
says which rates are missing, where inber prices an unknown model at a flat rate, open todo
`79e0551c`), #71117 and #71131 (one local repair of structured output, with no second turn), #71058
(read-only tools may overlap, writers run alone; inber runs a batch in order), #71114, #71111, #71071,
#71052, #71024, #71014, #71012, #71011, #71001, #71000, #70979, #70977 and #71089.

**2026-12-28 run.** 33 commits not named here before, 32 of them SDK or terminal work; 13 descriptions
read. One idea is worth keeping. [#71220](https://github.com/openai/codex/pull/71220) runs a job that may
use only the functions its caller supplies, and it asks the server to confirm the isolation before it
sends the prompt; with no confirmation it raises an error. inber goes the other way when an agent's tool
list is empty: it gives the agent every tool (open todo `83e084f8`).

Also read, nothing for inber: #71221, #71218, #71217, #71205 (closes an MCP launcher's input before
waiting for it; inber's order was measured on 2026-12-10 and left nothing running), #71139, #71122,
#71110, #71230, #71222 (a failed turn no longer ends its text stream in silence; inber's stream sends an
`error` event, `server/api_run.go:65-71`), #71210, #71215 and #71138.
