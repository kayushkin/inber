# Cline Comparison

**Last reviewed**: 2026-10-29 against cline/cline@1facdca6e (2026-10-29).

**Project**: [Cline](https://github.com/cline/cline)
**Language**: TypeScript (Bun workspace: an SDK plus several host apps)
**Status**: Active; VS Code extension at 4.1.26 at review time.
**Focus**: A coding agent that runs in VS Code, JetBrains, a terminal CLI, a desktop app, or embedded through `@cline/sdk`, with human approval on by default and an auto-approve switch.
**Key Strengths**: One agent core shared by every host, workspace checkpoints with restore, Plan/Act modes, MCP and SDK plugins, multi-agent teams, scheduled agents, chat connectors.

## Architecture Overview

In 2026 Cline moved from a single VS Code extension to a layered SDK that every host calls (`sdk/ARCHITECTURE.md`):

```
@cline/shared  — types, hook contracts, prompt helpers, storage paths
@cline/llms    — provider settings, model catalogs, AI SDK-backed provider calls
@cline/agents  — the stateless agent loop
@cline/core    — sessions, tools, MCP, checkpoints, compaction, plugins, hub
host apps      — VS Code extension (apps/vscode), CLI (apps/cli), desktop app
                 (Tauri shell, Bun sidecar, Next.js UI), JetBrains plugin (closed source)
```

A "hub" daemon can own sessions so that several hosts, scheduled jobs and chat connectors (Slack, Telegram, Discord, WhatsApp, Google Chat, Linear) reach the same agent. Cline Cloud runs tasks in a hosted sandbox on a chosen GitHub repo and branch.

The model-facing tool set is small: `run_commands`, `read_files`, `editor`, `search_codebase`, `skills`, `ask_question`, `submit_and_exit`, plus MCP tools. Old tool names such as `execute_command`, `replace_in_file` and `list_code_definition_names` survive only as aliases in `sdk/packages/core/src/runtime/orchestration/runtime-builder.ts`.

## What Cline Does Well

### 1. Checkpoints with Diff and Restore ⭐️

Git-backed snapshots at each step, kept apart from the user's own history. A user can compare any checkpoint with the current tree and restore the whole workspace, untracked files included. Since 2026 a restore refuses to run when commits were made after the checkpoint, instead of dropping them off the branch.

**Inber connection**: inber has no workspace checkpoint. `checkpoint/checkpoint.go` is a design sketch whose methods all return `ErrNotImplemented`; only the conversation half is written (`session/checkpoint.go`). inber does auto-commit each file write by default (`engine/workflow_hooks.go`, `DefaultAutoWorkflowConfig`), which gives a coarser undo through git.

### 2. One Core, Many Hosts

The same agent loop runs in the editor, the terminal, a desktop app, CI (`cline --json`), a cron schedule (`cline schedule create`) and chat apps. Hosts differ only in how they show events and ask for approval.

**Inber connection**: inber is a server only. Clients reach it over HTTP (`server/api.go`), the llm-bridge routes (`server/api_bridge.go`) and a NATS bus (`bus/`). The terminal client is a separate repo (inber-cli).

### 3. Plan and Act, with Approval

Plan mode explores and proposes; Act mode edits and runs commands. Every edit and command asks for approval unless the user turns on auto-approve.

**Inber connection**: inber's `guard` package has `observe`, `assist` and `autonomous` modes (`guard/guard.go`). `assist` refuses calls that need approval because no approver is wired (`engine/build_hooks.go`).

### 4. MCP and SDK Plugins

Cline connects to MCP servers (`cline mcp` manages them) and can write a new MCP server on request. The SDK adds code plugins that register tools and lifecycle hooks in-process.

**Inber connection**: inber's tools come from the tool-store library (`engine/engine_new.go`). `tools/mcp/` holds an MCP stdio client, and llm-bridge sessions now run their MCP servers through it (`server/session_mcp.go`, since inber@6a35f29): a session gets the stdio servers its llm-bridge instance opted into, as `mcp__<server>__<tool>`.

### 5. Browser Automation

The VS Code host still drives a headless Chromium through `puppeteer-core` (`apps/vscode/src/services/browser/`) to click, type, scroll and capture screenshots and console logs.

### 6. Rules and Skills

`.clinerules` files carry project rules into every host; skills let the model load a rule set only when it needs it.

## What Inber Should Adopt

### 1. Workspace Checkpointing (MEDIUM PRIORITY)

Take git snapshots at turn boundaries for agents with write access, and expose the list through the session routes. `checkpoint/checkpoint.go` already records the three open questions: does a checkpoint rewind the conversation, the files, or both; one per turn or per user turn; are untracked files captured. Cline's answers are "both, separately", "per message" and "yes".

### 2. Linter/Compiler Feedback (LOW PRIORITY)

Cline reads diagnostics after each edit and fixes them before the user sees them. inber's workflow hooks can format after a write (`engine/workflow_format.go`) and run build checks (`engine/workflow_build.go`), but do not feed compiler output back to the model as context.

### Withdrawn: AST-based codebase indexing

Earlier versions of this file said Cline builds a tree-sitter and embedding index and recommended inber copy it. Cline never shipped an embedding index (that was its fork Roo Code), and the 2026 SDK carries no tree-sitter dependency at all: a code search on the repo for `web-tree-sitter` finds nothing, and `list_code_definition_names` now maps to plain `search_codebase`. inber's `codeindex/` package, written from that recommendation, is still a stub.

## What's Different

| Aspect | Cline | Inber |
|--------|-------|-------|
| **Runtime** | SDK core under VS Code, JetBrains, CLI, desktop, cloud | Go server (`cmd/inber-server`) |
| **Approval model** | Ask on every edit and command, or auto-approve | Mode per session (`guard/`); `assist` refuses rather than asks |
| **Context** | Rules, skills, mentions, compaction | Memory store + token budget + injected system prompt |
| **Multi-agent** | Agent teams with a coordinator; subagents | Named agents from agent-store; spawn depth 2, 5 children each (`server/config.go`) |
| **Persistence** | Local task history; hub-owned sessions | SQLite (sessions, agent-store, memory-store) |
| **Extensibility** | MCP + SDK plugins + hooks | tool-store tools; MCP stdio servers per llm-bridge session (`server/session_mcp.go`) |
| **Providers** | Dozens through AI SDK and OpenAI-compatible endpoints | Anthropic, OpenAI-compatible, ChatGPT subscription (`agent/codex_subscription.go`) |
| **Deployment** | Desktop, editor, terminal, CI, cloud | Server, headless |

## Key Takeaway

Cline's most useful idea for inber is now the split itself: one agent core, many thin hosts, approval as a host concern. Of the original list, workspace checkpoints are still worth taking; AST indexing is withdrawn because Cline dropped it.

---

## Harness-watch — 2026-06-07: skills travel *bundled inside plugins*, discovered as extra search roots (no plugin-specific skill format)

[PR 11161](https://github.com/cline/cline/pull/11161) lets a plugin ship skills by
placing a normal `skills/<name>/SKILL.md` tree inside the package; the plugin
system contributes additional **skill search roots** rather than a plugin-specific
skill API. The same SKILL.md loader (frontmatter + body, identical to
workspace/global/managed skills) parses them — the only new logic is walking up
from each plugin entry file to the package root and adding `<root>/skills` when
present, gated by the same `plugins` config (disabled plugins are filtered before
their skill dirs are considered). [#11219](https://github.com/cline/cline/pull/11219)
groups discovered skills in settings **by owning plugin** using filesystem
ownership (so opening settings never executes plugin code), and
[#11220](https://github.com/cline/cline/pull/11220) restores enabled skills to the
`/` slash autocomplete alongside the searchable picker.

**What inber should consider:** inber's skill-store (`:8301`) is a centralized flat
registry (one row per SKILL.md, ingested by cloning whole repos). Cline's inverse
pattern offers two cheap wins: (1) **group-by-source** — skill-store already stores
`source` per skill, so a "these N skills came from upstream X" view in the
dash/bridge-ui Skills surface gives the same provenance UX without flattening it
away. (2) **co-distribution** — Cline ships skills next to plugin tools so one
install brings both; inber splits skill-store and tool-store (`:8302`) with no link
between a tool and its sibling skill from the same upstream. Worth deciding whether
to join them by shared source-group. The key reusable stance: keep bundled skills
**file-backed** (no imperative registration API) so they behave identically to
standalone skills — which matches inber's "everything is a SKILL.md row" model and
argues against ever inventing a plugin-specific skill format.

## Harness-watch — 2026-06-13: two-layer tool-output bounding + parallel-tool-calls as a cost lever

Two benchmark-driven context changes landed this window.

**1. Executor-level output caps with model-facing pagination** ([PR 11480](https://github.com/cline/cline/pull/11480), with [#11465](https://github.com/cline/cline/pull/11465)/[#11463](https://github.com/cline/cline/pull/11463)). Cline now caps `run_commands` combined stdout/stderr at 48,000 chars and `read_files` whole-file/oversized reads at 2,000 lines / 48,000 chars (plus a 2,000-char per-line cap to defang minified files). Two design details worth stealing: (a) truncation switched from keep-first-N to **head+tail sampling** (start and end preserved, middle elided) because build/test failures live at the *end* of output; (b) the cap is applied at the **executor** layer (bounds what enters session history at all — JSON files, memory, UI, summarizer inputs), sized deliberately *below* the MessageBuilder per-string backstop (50k) so capped content + truncation notice survives request-build instead of being re-truncated into a generic marker. The notice reports the *original* size and tells the model how to recover (grep/head/tail, or paginate with `start_line`/`end_line`) — a model-facing recovery path, not silent loss. This converges with the terminal-coding-agent harness research ([arXiv:2605.18747](https://arxiv.org/abs/2605.18747), already in `docs/papers/2026-06-harness-research.md`) and Pi's "[Showing lines 1-2000 of 50000. Use offset=2001]" nudge.

**What inber should consider:** inber's `smart-truncation`/`context-loading` bound context at request-build time. Add a *second*, earlier bound at the tool-execution edge so megabyte tool blobs never enter session history (memory-store, log-store, summarizer inputs) in the first place — and switch large-output truncation to head+tail sampling with an original-size + pagination notice, since the diagnostically-important bytes (stack traces, test failures) sit at the tail that keep-first-N discards.

**2. Parallel tool calls are a prompt problem, not a runtime problem** ([PR 11514](https://github.com/cline/cline/pull/11514)). Benchmark traces showed Cline emitting ~1 tool call per assistant turn vs OpenCode batching 2–4; because each turn resends the accumulated conversation, one-tool turns multiply the resend cost of every prior result. The fix was purely additive prompting — system-prompt + per-tool-description guidance to batch independent reads/searches/fetches/safe commands into one response — leaving runtime scheduling untouched. Note the open hypothesis: a **singular** tool surface (`read_file` vs `read_files`) may matter, because many models are trained to express parallelism as multiple separate tool-call blocks rather than an array arg.

**What inber should consider:** tool-calls-per-turn is a measurable cost lever independent of whether tools run concurrently. Audit inber's per-turn tool-call count on multi-read tasks; if it skews to one-per-turn, add explicit batch-independent-calls guidance to the agent system prompt and tool descriptions before touching the executor's concurrency config. Weigh exposing singular tool variants if traces show models reluctant to use array-shaped batch tools.

## Harness-watch — 2026-06-19: truncation becomes universal + `tool_use.input` joins the budget (the 50k backstop drops to 8k)

[PR 11475](https://github.com/cline/cline/pull/11475) reworks the `MessageBuilder`
backstop named in the 06-13 entry. Three contract changes worth stealing. **(1) The
truncation gate was an opt-in allowlist** — only seven built-in tools were capped, so
MCP/`createTool()`/`editor`/`apply_patch` results bypassed the per-result cap *yet still
counted toward the budget*, meaning one huge MCP blob made the budget loop uselessly
shrink other tools' results and still overflow. Now **every** tool result is truncated
(the `targetToolNames` param is gone). **(2) `tool_use.input` (model-generated tool
arguments) was invisible to the budget** — a 400KB `query` arg counted for nothing and
couldn't be reclaimed; now input strings count toward the aggregate *and* are truncated
as a last resort, so the budget is "always reclaimable, never one-sided." **(3) The
per-result cap drops 50,000 → 8,000 chars** (env-overridable for A/B), with binary
carrier blocks (`image`/`document`/`audio`/`video` with string `data`) protected by a
*known-type allowlist* so a textual `{type:"log",data}` payload can't dodge every cap,
and orphaned results fall back to `tool_result.name` when the paired `tool_use` is gone.

**What inber should consider:** inber's `smart-truncation` caps tool *results*. Close the
same two gaps: (a) make the request-build truncation **universal** — no per-tool
allowlist, or an unbounded MCP/custom-tool result both evades the cap and starves the
budget; (b) count and last-resort-truncate **model-generated tool-call arguments**, not
just results — a model that emits a megabyte `query`/`content` arg is an equal budget
risk and today inber only bounds the response side. Protect binary carriers by an
explicit type set, never by "has a `data` field."

## Harness-watch — 2026-07-19: a spawned teammate needs three things its lead has — a registry that hides tools it can't call, an errored run that reads as *failed*, and a mid-run credential refresh

Cline's SDK "teams" feature (a lead agent spawns parallel teammates and blocks in
`team_await_runs`) shipped a three-PR postmortem of one real July-15 incident, and each
PR is a transferable multi-agent lesson. This is inber's first team/teammate coverage.
**(1)** [PR 12371](https://github.com/cline/cline/pull/12371) — `team_spawn_teammate` is
lead-only, enforced by a runtime role check that *throws* `Only the lead agent can manage
teammates.` — but the tool was still in each teammate's registry. The teammate model
can't know it's forbidden, so it tries anyway: **every one of the seven teammate
transcripts made exactly two rejected spawn attempts (14 wasted reasoning turns) before
giving up.** Fix: build teammate toolsets with `includeSpawnTool:false` so the capability
isn't in the registry at all. **(2)** [PR 12370](https://github.com/cline/cline/pull/12370)
— a teammate whose model stream failed returned an `AgentResult{finishReason:"error"}`
rather than throwing; the queue only treated *thrown* errors as failures, so the run was
recorded `status:"completed"` with the real error buried in `resultSummary.textPreview`.
Consequence: the run-level retry machinery (`retryCount`/`maxRetries`) **never engaged for
model errors** — it only fed off exceptions — and the lead/human had to infer death from a
`"completed"` + `Unauthorized…` preview. **(3)** [PR 12369](https://github.com/cline/cline/pull/12369)
— a teammate died ~30 min in on a raw 401 (OAuth expired after 8 good iterations / ~1M
input tokens); no credentials were wiped, it just needed a refresh, yet the user had to
notice and manually re-dispatch. Fix: refresh expired OAuth and retry the run once.

**What inber should consider:** inber delegates to sub-agents (Irish-named fleet) and this
maps straight onto that surface. (a) **A capability a sub-agent can never use must be
absent from its tool registry, not merely rejected at execution** — a guard that throws
still costs the model reasoning turns discovering the tool is forbidden and can loop; scope
the delegate's toolset by role at build time. (b) **A sub-agent whose model call *returns*
an error (vs *throws*) must surface as `failed`, not `completed`** — echoes inber's
existing "status enums preserve granular truth" rule, and it's the precondition for
delegate-level retry to fire at all; a status collapsed to `completed` silently disables
the retry path. (c) **A long-blocked delegate should treat a mid-run credential expiry as
recoverable** — refresh and retry once before bubbling a failure the parent must hand back
to a human. All three failure modes only appear once delegates run *long and parallel*,
which is exactly inber's target regime.

## Harness-watch — 2026-07-31: canceling a turn must reach the *process group*, resume must restore the state *derived from* the transcript, and compaction should be a projection whose fingerprint ignores transport identity

### 1. The shell/cancel contract — and inber's interrupt is wired to a context nothing observes

> **[Verified 2026-08-03 — STALE. Every defect this section names is fixed; do not re-derive.]**
> `RunTurn` takes a `context.Context` (`engine/engine.go:244`) and `server/session.go:175`
> passes one derived by `withoutCallerCancellation`, which keeps the caller's deadline and
> drops its cancellation on purpose — the doc comment at `:117-131` says why, and
> `engine/turn_cancellation_test.go` pins it. `s.cancel` is that context's cancel, so
> interrupt reaches a running turn.
> The shell half is fixed too, one layer down from where this section looked:
> `tool-store/internal/childprocess` now owns command construction — `processgroup_unix.go:15-18`
> sets `SysProcAttr.Setpgid`, and `childprocess.go:40,62` sets `WaitDelay`, with tests for the
> grandchild-holds-the-pipe case. `tool-store/tools/shell.go:76` calls
> `childprocess.NewCommand`, not `exec.CommandContext`. *(Path corrected 2026-08-07: this
> read `tools/shell.go`, which resolves to inber and does not exist. The shell tool is
> tool-store's, wrapped by `inber/tools/tools.go:49`.)*
> **Still open from this section:** the auto-proceed cap (a per-command wall-clock bound that
> returns partial output plus "still running" rather than blocking) and `OnToolProgress`. Both
> are features, neither is a defect.

Cline [PR 12696](https://github.com/cline/cline/pull/12696) found that `applyAbort` was exactly
`process.continue()`: cancellation only *detached Cline's listeners* and the spawned process kept
running. The fix adds `VscodeTerminalManager.sendInterrupt()`, which writes `\x03` (ETX, no newline)
so the pty line discipline delivers **SIGINT to the foreground process group**, then detaches — and
wraps the interrupt in try/catch, because cancellation must still succeed if the interrupt throws.
[PR 12712](https://github.com/cline/cline/pull/12712) adds the other half: a
`FOREGROUND_COMMAND_AUTO_PROCEED_MS = 300_000` timeout that turns the user's `detach()` into
`requestDetach(reason: "user" | "timeout")`, and on timeout **returns a tool result to the model** —
a sentence saying it auto-proceeded, the path of a log file still accumulating output, and the
partial output so far. Goose [#10808](https://github.com/block/goose/pull/10808) completes the
picture on the display side: `collect_tagged_lines` gained a `tokio::select!` with a 150 ms flush
feeding a `ShellOutputBatcher` (16 KB batches, 256 KB live cap, first line emitted immediately, one
terminal `truncated: true` notification), pushed as a `goose/developer_shell_output` notification on
a **best-effort `try_send`** emitter ("do not let a slow notification consumer delay tool
execution"). The regression test names the invariant:
`full_live_notification_channel_does_not_change_final_output` — **streaming is a side channel; the
tool result the model sees is byte-identical**.

**What inber should consider:** inber is a strictly worse position than cline's *pre-fix* state,
because it does not even detach. `engine/engine.go:228` calls `e.executeAgent(context.Background(), systemBlocks)`
and `RunTurn` (`engine/engine.go:201`) takes no `context.Context` at all — meanwhile
`server/session.go:116` does `ctx, s.cancel = context.WithCancel(ctx)` and `Session.interrupt()`
(`:169-173`) calls `s.cancel()`. That derived context is stored and then **dropped**:
`s.Engine.RunTurn(input)` at `server/session.go:139` never receives it. So `agent/agent.go:202`'s
`ctx.Err()` check and the shell tool's `exec.CommandContext(ctx, …)` both observe a context that is
never canceled, and **the interrupt endpoint cannot stop a running turn or a running command**.
Threading the caller's `ctx` through `RunTurn` is the single highest-value line here; without it the
rest is unreachable. Then: `tool-store/tools/shell.go:51` runs `exec.CommandContext(ctx, "bash", "-c", c)`
with no `SysProcAttr{Setpgid: true}` anywhere in either tree, so Go's default cancel kills only the
direct child and orphans grandchildren — set the pgid and a `cmd.Cancel` that sends SIGINT to
`-pgid` then SIGKILL after a grace period, and copy cline's discipline that a failed interrupt must
not fail the cancellation. Set `cmd.WaitDelay` (go.mod is `go 1.25.0`): `shell.go:57` uses
`CombinedOutput()`, which waits on the copy goroutines, so a grandchild holding the pipe's write end
makes `Wait` block **indefinitely even after the kill**. Add cline's auto-proceed — a per-command
wall-clock cap that returns partial output plus a log path plus "still running" to the model rather
than erroring or blocking forever, which today is what `npm run dev` or `tail -f` does. And if
streaming is added (`engine/display.go:12-18` has `OnTextDelta` for model text but no mid-tool
progress event, so a ten-minute build shows nothing until it exits), take goose's two invariants
verbatim: best-effort send, and a regression test asserting the final tool result is unchanged.

### 2. Resume restores the transcript but not the state *derived from* the transcript

> **[Verified 2026-08-03 — the headline is STALE. `Turn.Counter` and `FrozenIdx` are both restored.]**
> `initSession` reads a turn count back with the transcript and holds it
> (`engine/engine_new.go:556-569`), and `initLimitsAndProfiling` installs both through
> `RestoreSession` once `e.staged` exists (`:670-691`) — its own comment says a bare assignment
> re-prunes the transcript and restarts the turn clock, which is exactly this finding.
> `engine/turn_counter_restore_test.go` pins it.
> **Still open and unchecked here:** the two turn clocks (`e.Turn.Counter` vs `session.turn`),
> the inert `MaxCheckpoints`, and the `metadata.kind` marker for synthetic user-role injections.
> The checkpoint half is todo `cf57e818`.

Cline [PR 12713](https://github.com/cline/cline/pull/12713) is two mechanically distinct bugs with
one theme. `local-runtime-host.ts:526` used `startInput.sessionMetadata ?? resumedArtifacts?.manifest.metadata`,
so supplying *any* fresh metadata silently discarded **all** resumed manifest metadata; it became a
per-key spread merge `{...resumed, ...startInput}`. And the checkpoint run counter was computed over
the **webview** message list, which omits hidden mode-switch and resume prompts; it now recomputes
over the **persisted SDK** list, counting every root user message except those tagged
`metadata.kind === "recovery_notice"`. [PR 12769](https://github.com/cline/cline/pull/12769) is the
mirror image — those same synthetic prompts must be *hidden* on rehydrate while still counting.

**What inber should consider:** `engine/engine_new.go:142` restores `e.Messages` from
`ws.LoadMessages()` and restores nothing derived from them. **`e.Turn.Counter` stays 0** (only write
is `e.Turn.Counter++` at `engine/engine.go:202`), so `engine/turn_context.go:23`'s
`if e.Turn.Counter == 0 { return 0, 4000 }` gives a resumed 200-message session the 4,000-token
*first turn* memory budget, and the `Counter > 15` → 8,000 branch at `:34` is unreachable for the
next fifteen turns. Worse, `engine/engine_new.go:571` reconstructs `e.staged` with **`FrozenIdx = 0`**
regardless of how much history was just restored, so on the first post-resume turn
`engine/lifecycle.go:91` treats the **entire restored history as the mutable staging zone** and
prunes it in place, `:97`'s `FrozenIdx > 0` guard skips `CrossZoneDedup` entirely, and
`saveMessages()` (`lifecycle.go:182`, via `turn_postprocess.go:39`) writes the rewritten array back
over `messages.json`. Persist and restore `Turn.Counter` and `staged.FrozenIdx` alongside the
transcript — the mechanism already exists, `engine/build.go:44-48` persists and reloads the prompt
blueprint across invocations — and adopt cline's merge shape (resumed as base, fresh input overriding
per key, never wholesale; `engine_new.go:571` is the `??`-equivalent today). Set
`FrozenIdx = len(restoredMessages)` on resume so the restored prefix is not rewritten and re-saved.
Separately, pick **one** turn clock for checkpoints: `engine/lifecycle.go:166` gates on
`e.Turn.Counter` (once per `RunTurn`) but `session/checkpoint.go:61` stamps the checkpoint with
`s.turn`, which `session/session_logging.go:109-114` increments **per API request**, so a five-tool
turn advances one by 5 and the other by 1 and the stamped turn is not the turn that triggered the
save. While there: `checkpointPath()` (`session/checkpoint.go:116`) is a fixed `checkpoint.json` and
`pruneOldCheckpoints` (`:122-128`) is a no-op returning nil, so every save overwrites the previous
one and `MaxCheckpoints: 5` is inert — implement it or drop it from the config. Finally, add cline's
`metadata.kind` marker: inber injects synthetic user-role content at `agent/agent.go:228`
(`[New message from user while you were working]`), `agent/agent.go:250` (`[BUDGET LIMIT REACHED]`)
and `conversation/summarize.go:104-109` (the summary message plus a canned assistant ack), and after
a round-trip through `messages.json` all three are indistinguishable from real user turns.

### 3. Compaction as a projectable sidecar over an intact source — and never fingerprint transport identity

> **[Verified 2026-08-03 — the `findTurnBoundary` tail is STALE, the rest holds.]**
> "`findTurnBoundary` counts every user-role message as a turn" is fixed (`d420980`):
> `conversation.StartsUserTurn` excludes messages whose blocks are all tool_results, and its
> doc comment carries the measurement — a 3.3× overcount on this host's transcripts, 6× on the
> most tool-heavy, which is how `KeepRecentTurns: 8` came to retain about two real turns. The
> unrecognised and empty cases answer true on purpose, erring toward keeping.
> The compaction-as-sidecar proposal itself is untouched and still the honest large change; the
> destructive-compaction half of it now has a measurement in the 2026-08-01 entry below.

Cline [PR 12747](https://github.com/cline/cline/pull/12747) fixed three separable rules.
**(a) Never hash transport identity into a validity fingerprint:** `session-compaction.ts:75-99`
dropped `id` and `ts` from `sourceMessageHashInput`, leaving role + content + durable metadata, and
bumped the seed `-source-v1` → `-v2`. The stated cause is that the codec regenerates ids and
timestamps on every storage round-trip — consolidated parallel tool results are "re-split with
freshly minted ids on resume" — so projection failed for semantically identical prefixes, the
sidecar was silently rejected *every turn*, and a full re-summarization (an extra LLM call) ran on
every turn past the trigger. **(b) Validate persisted derived state against the exact source it was
computed over:** `saveState` gained a `sourceMessages` parameter rather than falling back to
`session.agent.getMessages()`, because mid-turn the conversation store "can legally differ from the
runtime's working transcript, so validating against the store would spuriously reject the write."
**(c) A stale-write guard must not be able to wedge:** the count-based staleness check now applies
only when the stored state *still projects*, otherwise it falls back to comparing `updated_at` —
previously an invalidated sidecar permanently blocked its own replacement.

**What inber should consider:** inber cannot have cline's bug because it has no sidecar — compaction
is **destructive and irreversible in the durable snapshot**. `engine/lifecycle.go:59` does
`e.Messages = summarized`, and `saveMessages()` then overwrites both the workspace and session-dir
`messages.json` with the post-summary array, while `session/resume.go:181-189` **prefers
`messages.json`** and only falls back to the append-only `session.jsonl` — so the raw transcript
exists on disk and is never the resume source. The only other copy is a *lazy* memory row
(`conversation/summarize.go:56-65`, `IsLazy: true`) reachable only if the model calls `memory_expand`.
This interlocks with the already-documented silent fallback: `conversation/summarize.go:86` replaces
a failed LLM summary with `mechanicalSummary` (`conversation/summary_generation.go:73-126` — a
word-frequency list of words longer than six characters), and that word list then **permanently
replaces** the transcript. Keep `messages.json` as the source and store the compaction as a
projectable derivation (boundary index + summary + a fingerprint of the source prefix) applied at
request-build time; `conversation/staged.go`'s `FrozenIdx` is already the right shape for the
boundary half. If that is adopted, rule (a) is load-bearing for inber specifically:
`session/resume.go:17` **rewrites** tool IDs via `sanitizeToolID` and `:88-98`/`:123-133` **re-group**
tool_calls and tool_results into single messages on the JSONL path, so a fingerprint over ids or
block grouping would fail projection on literally every resume — the same failure cline shipped, and
the compaction-side instance of the existing "a tool id must never become a correlation key for a
message" rule. Fingerprint role + text content + durable metadata only, and version the seed. Rule
(c) generalizes past compaction: any "don't clobber newer state" guard needs a validity precondition
or an invalidated record deadlocks its own replacement. Independently, found while verifying:
`conversation/message_utils.go:13-30` `findTurnBoundary` counts *every user-role message* as a turn,
but in the Anthropic format tool-result batches are user-role messages — so `KeepRecentTurns: 8` can
mean eight tool-result round-trips **inside one user turn**, and the split point can land past the
user's actual request. `stripOrphanedToolResults` keeps the payload legal; the retention semantics
are not what the config name says. Fix the count or rename the knob.

## Harness-watch — 2026-08-01: a wrapper's own message is not the error — extraction must be ordered by proximity to the origin

> **[Verified 2026-08-03 — the max_tokens finding is REAL and its reporting half is SHIPPED.]**
> Confirmed live: `conversation/summary_generation.go` never read `response.StopReason`, so a
> summary the model was cut off mid-sentence returned `err == nil` and `engine/lifecycle.go`
> logged the same success line it logs for a complete one. One correction: the
> `mechanicalSummary` substitution this entry describes is already gone (`b04e998`), so the
> failure path no longer files a word-frequency list — but the truncation path was untouched.
> **Shipped:** `generateSummary` returns whether it was cut off, `SummarizeResult` carries
> `SummaryWasCutOffAtTokenLimit`, and the engine warns, naming the archive id as the only
> remaining copy of the turns. Behaviour is unchanged on purpose — reporting is decision-free,
> and the three answers this entry names (abort, retry with a larger ceiling, accept-and-mark)
> are not. Tests: `conversation/summarize_truncation_test.go`, with an end_turn control.
> **The decision is todo `2a0289a6`.** Do not re-derive the mechanism.

[#12800](https://github.com/cline/cline/pull/12800). When Vercel AI Gateway relays an upstream
rejection (their case: Alibaba Qwen refusing on context length), the object reaching
`extractErrorMessage` has `message: "Stream error occurred"`, a `cause` that is an unrelated
internal `ZodError` from the *gateway's own* parse failure, and the actual rejection JSON-encoded
inside `value.error_message`. Every rung of the extraction chain found something plausible before
reaching the real one, so the user was shown the gateway's generic wrapper and told nothing about
the context-length refusal that would have explained the failure. The fix teaches the structured
extractor to descend into `payload.value.error_message` — recursively, since it may be a JSON string
or a plain one — replaces a try/catch `JSON.parse` with `safeJsonParse` so *"not JSON"* and
*"parsed to undefined"* stop being conflated, and adds a final fallback that JSON-stringifies an
opaque object rather than rendering `[object Object]`.

**What inber should consider:** the ordering rule generalizes past provider errors —
**an extraction chain must be ordered by proximity to the origin, and every rung needs a fallback
that is still actionable.** The nearest inber instance is not an error string but a *success* that
masks an upstream condition: `conversation/summary_generation.go:59-76` never reads
`response.StopReason`. The only rejected response is an empty one (`:72-74`), so a summary the model
cut off at `max_tokens` returns `err == nil` and is treated as finished. The budget makes that the
expected case rather than the edge: `conversation/summarize_config.go:35-37` condenses 80 messages
(~40 turns) into `MaxSummaryTokens: 1024`, and `:42-44` condenses 40 messages into **800**.
Compaction is destructive — `engine/lifecycle.go:111` assigns `e.Messages = summarized` and
`saveResumableState` (`:241-256`) writes the post-summary array over both `messages.json` copies —
so a summary truncated mid-sentence becomes the session's only transcript, and
`engine/lifecycle.go:112` logs `"summarized %d turns → %d token summary"` exactly as it does on
success. The verbatim archive at `conversation/summarize.go:80-96` is reachable only if the model
calls `memory_expand`, which `summaryFooter` (`:150-158`) advertises only when that tool is on the
wire. What a fix has to decide is genuinely open: abort compaction on a `max_tokens` stop (safe, but
a session that consistently overruns then never compacts and hits the emergency flush at
`engine/lifecycle.go:174` instead), retry with a raised ceiling or a smaller slice (needs a retry
bound and a cost policy), or accept-but-mark so the injected block states its own incompleteness.

## Harness-watch — 2026-08-02: a restore that rewinds history but not files leaves a state that never existed

> **[Verified 2026-08-03 — the checkpoint-stub finding is REAL and its honesty half is SHIPPED.]**
> Confirmed as written: every method in `checkpoint/` returned a zero value and a nil error,
> and `Take()` ran on every `RunTurn`.
> **Shipped:** every entry point now returns `checkpoint.ErrNotImplemented`, the package doc
> says it is a design sketch and carries the three questions this entry names, and the engine
> no longer constructs it or calls it — the field and the per-turn call are gone.
> **Found while doing it, and not in this entry:** `EnableTrace`, `EnableCodeIndex` and
> `EnableCheckpoint` in `engine/engine_types.go` each occur exactly once in the tree, their own
> declaration. Nothing reads them, so all three are switches that turn on nothing. Documented
> in place, not deleted.
> **Build-or-delete is todo `0963afe5`**, which carries the three questions. The conversation
> half stays with `cf57e818`. Do not re-derive the stub.

[cline #12831](https://github.com/cline/cline/pull/12831) fixes two independent checkpoint bugs. The
transferable one: **restore only rewound tracked files**, so untracked files the agent created after
the checkpoint stayed on disk and "undo" produced a workspace that had never existed at any point in
the session. The fix captures untracked state as a **third parent** commit
(`createUntrackedParentCommit()`, `${ref}^3`); restore detects `^3` and runs `git clean -fd` before
applying the stash, and legacy two-parent snapshots deliberately leave untracked files alone "to
avoid unrecoverable data loss" — the fallback is asymmetric on purpose. The second bug is a
two-clocks error of the kind inber has shipped before: run numbering counted raw `role === "user"`
messages, but tool-result messages also carry `role: "user"`, so the picker offered run numbers the
core could not resolve and restore aborted. Fixed with span-aware counting — *a run warrants a
checkpoint when it **introduces** a new user turn*.

**What inber should consider.** inber has this asymmetry in its most extreme form, and the two halves
do not know about each other. `session/checkpoint.go` is real and writes *conversation* state
(`SaveCheckpoint`, `:65-112`, called from `engine/lifecycle.go:227`). The *file* half, the
`checkpoint/` package, is a 98-line stub in which every method is a TODO: `Take` (`:57-63`) returns
`nil, nil` and **`Restore` (`:91-97`) returns `nil` without touching a file** — while
`engine/engine.go:217` constructs it and `engine/engine.go:304` calls `Take()` on every `RunTurn`.
A `Restore` that reports success without doing anything is the most dangerous shape a safety feature
can take, and it corroborates `docs/harness-control-matrix.md:42-44` rather than contradicting it.
Note the conversation half is not restorable either — `session/checkpoint.go:41` says in its own doc
comment that `LoadCheckpoint` has no callers, which the open todo `cf57e818` already owns. So both
halves are write-only today. Three things a fix must decide, none of them mechanical: whether
"checkpoint" means conversation rewind, workspace rewind, or **the atomic pair** (`cline.md:56-61`
above assumes the third without saying so); whether checkpoints are per-turn or per-*user*-turn,
since inber's gate is `e.Turn.Counter % 20` (`session/checkpoint.go:137-142`) and a 50-round-trip
turn would otherwise produce 50 commits — the exact span-awareness #12831 had to add; and whether
untracked files are captured at all, since `git stash` semantics miss precisely the files an agent
most often creates.

[#12820](https://github.com/cline/cline/pull/12820) (a recoverable in-run notice is not a provider
API error — it inflated cline's measured error rate ~9× in a live A/B dashboard) is written up in
`agentic-design-patterns.md` (2026-08-02 §2), because inber's version *routes* on the answer:
`engine/turn_execute.go:54` records a **user cancellation** as a model error in a host-shared
model-store. Note the double-count half of that entry's 2026-08-01 predecessor is now **fixed** —
`agent/chain.go:330` passes `!isError` — so `agentic-design-patterns.md:2206` is stale on that point.

**Held back from the queue this pass (cap is 3/run), recorded so it is not lost.**
**FILED 2026-08-02 as todo `69f05f89` — do not re-file.** The passage is accurate; what it
missed is that the misclassification it hands off to §2 was already live and one-directional.
A `Client.Timeout` error satisfies `errors.Is(err, context.DeadlineExceeded)`, which
`errorIsEvidenceAboutTheModel` excluded outright, so a hung provider on this path recorded
**nothing** — the model never went unhealthy and failover never fired, the opposite of the
inflated-error-rate direction #12820 describes. Fixed in `4f50869`; the timeout's shape and
the discarded `timeoutHint` are the open half and live on the todo.
[#12839](https://github.com/cline/cline/pull/12839) raised cline's Ollama *response-start* timeout
default to 5 minutes because cold model loads exceed anything shorter, and [#12845](https://github.com/cline/cline/pull/12845)
retries empty Ollama responses at the model boundary. inber's version: `agent/openai.go:34` hardcodes
`Timeout: 120 * time.Second` on the `http.Client`, and `agent/clients.go:92` routes **ollama** through
that client — so inber is at 120s where cline needed 300s, and worse, `http.Client.Timeout` is a
**total-request** deadline, not a response-start one, so it kills a legitimately long generation as
readily as a hung connection. When it fires it surfaces as an `apiErr`, which then feeds the
model-health misclassification above. Meanwhile inber already computes a per-model timeout and throws
it away: `engine/turn_execute.go:18` reads `selected, _ := e.selectModel()`, discarding the second
return, which is `timeoutHint` — computed at all three `selectModel` exits (`engine/failover.go:30,37,51`)
by `timeoutFromHealth` (`:78-89`, 3× observed average, clamped 30s–5min) and consumed by **nothing**;
`selectModel` has exactly one non-test caller. A fix must decide whether to split response-start from
total-response deadline (cline's shape — only the former was raised), and whether the health-derived
hint should drive the timeout or be deleted, since its 5-minute ceiling and the flat 120s currently
disagree about what was intended.

## Harness-watch — 2026-08-15: not all JSON repair is equal, and the line is whether content was lost

[cline #13015](https://github.com/cline/cline/pull/13015) adds `hasUnterminatedString()` to
`parseJsonStream()` and rejects truncated tool-call arguments whose string values were cut off
mid-content — while **keeping** `jsonrepair` for single quotes, trailing commas and unclosed
containers. That split is the whole idea. An unclosed `{` or a trailing comma is a *formatting*
defect: every character the model emitted is still present, and closing the brace restores exactly
what it meant. An unterminated string is a *content* defect: the value is a prefix of what the model
was writing, and repairing it produces a syntactically valid object carrying a silently wrong
argument, which then runs. Structural repair is lossless and safe; content repair is a guess
presented as a fact.

**inber does not have cline's bug** — there is no repair library, no bracket balancing, no schema
coercion, and `json.Valid` is called nowhere in the repo. It has the other half of the problem: it
never *detects* truncation either. Three sites, all verified this sweep by reading the code:

- **`agent/agent.go:415`** treats `stop_reason: "max_tokens"` as identical to `end_turn` — returns
  `nil` error, sets no `Incomplete` flag, logs nothing. `engine/turn_openai.go:107-108` is the same
  two lines on the other turn loop. The sibling path fifteen lines up does the opposite and explains
  why: when the *stream* errors, `deliveredText` (`agent/agent_run.go:227-242`) keeps only text
  blocks because "carrying [a cut-off tool_use] into the conversation would leave a tool_use with no
  matching tool_result, which makes the next request invalid", and `agent/agent.go:397-405` appends
  `[response cut off: %v]` and returns the error. A clean stream ending on `max_tokens` is the same
  condition and gets none of it. The damage then splits: the missing `tool_result` **is** repaired
  loudly (`conversation/repair.go:23`, logged at `engine/turn_prepare.go:57-60`), but the truncated
  `Input` is never touched and blows up later at `json.Marshal` with `unexpected end of JSON input`,
  naming neither the tool nor the truncation. **Filed as `123a27c8`.**
- **`server/status_tools.go:35-36`** discards its `json.Unmarshal` error outright, so an unreadable
  `agent_slug` leaves the field `""` — the same value that means "no agent named" — and the tool
  returns the entire roster as a plausible answer to a call it never parsed. The only ignored
  unmarshal error on model-supplied input in the repo. **Filed as `9941a6aa`.**
- ~~**`agent/chain.go:151-155` and `agent/sideband.go:98-102`** return an unparseable input with an
  empty `dropped` reason, the one branch in either function that reports nothing — against
  `extractChain`'s own doc comment at `chain.go:145-150`.~~ **Filed as `a6767846`, fixed 2026-08-16
  in `29adf91`.** The report went where the card's own reasoning pointed — into `executeWithChain`,
  which holds the raw input and can cover the chain and the done/note/split riders in one note,
  rather than into the two extractors saying it separately. The wider half the card raised is
  deliberately still open: an unreadable input still reaches `tool.Run`, and each tool still errors
  in its own words.

**What inber should consider:** adopt cline's *distinction*, not its mechanism. inber has no repair
step to constrain, so the carry-over is that `stop_reason` is already recorded
(`engine/build_hooks.go:193-209`) and already returned by the oneshot API
(`server/api_oneshot.go:102,131`) — nothing branches on it as a problem. Making `max_tokens` a
condition the turn reports is a smaller change than it looks, and the three decisions it forces
(error or completed turn; drop the truncated block or repair it; whether `MaxTokens: 16384` should
come from model-store rather than being hardcoded at `agent/agent_run.go:58` and
`engine/turn_openai.go:71-74`) are on the todo, undecided.

**Held back from the queue this pass (cap is 3/run), recorded so it is not lost.** Two, both
adjacent to the above and neither independently filed. First, `server/api_oneshot.go:117` copies
`block.Input` straight into `out.Parsed`, and the loud check at `:123-126` fires only when there is
*no* `tool_use` — so a *partial* one passes, and `jsonResponse` (`server/api.go:73-76`) discards the
`Encode` error, handing the client a truncated body with a 200. That is the same finding one layer
out, and it should be settled by whatever `123a27c8` decides rather than separately. Second,
`agent/openai.go:62` is a single `c.client.Do` with no retry layer at all, so the openai, google,
openrouter and ollama paths get none of the bounded, exponential, jittered, `Retry-After`-honoring
retry the Anthropic SDK gives the other path (`MaxRetries: 2`, 0.5s×2ⁿ capped at 8s, jittered, and
cancellable on `ctx.Done()`). That is a real asymmetry but it belongs to the standing "OpenAI turn
loop is governed by less than the Anthropic one" decision (`5902f7b9`), not to a new todo.

## Harness-watch — 2026-08-19: a union-typed tool argument must be discriminated on *key presence*, and a binary must not be swapped out from under a live turn

### 1. Discriminating a union on a zero value — cline fails loudly, tool-store destroys the file

[cline #13336](https://github.com/cline/cline/pull/13336) fixes `run_commands`, which accepts each
command as a string *or* as `{command, args?}`. The executor branched on
`typeof command !== "string"` and handed `command` straight to `spawn(..., {shell:false})`, so the
schema-valid `{"command":"echo hello"}` died with `spawn echo hello ENOENT` and *any* command
containing a space failed. The fix is one predicate and its comment states the rule — **"Spawn
without a shell only when the args key is present (even empty), marking input the caller already
split"** — i.e. `directExec = typeof command !== "string" && "args" in command`. **Discriminate a
union on key presence, never on a zero value.** Note the blast radius the PR reports: whole sessions
became unable to run commands once the model settled on that schema shape.

**inber's tool set has the same shape and its failure is silent and destructive.** `write_files` —
registered at `tools/tools.go:35` → `agent/registry/tools.go:27`, implemented in
`~/repos/tool-store/tools/fs.go:163-200` — declares the identical union (a single `{path, content}`
arm or a `files[]` arm) and discriminates it at `fs.go:178-181` with `if in.Path != ""`, a zero-value
test that cannot tell an absent `content` key from an empty one. The loop then calls
`os.WriteFile(f.Path, []byte(""), 0644)`. Two facts make it reachable by construction rather than by
mistake: `fs.go:166` is `schema.Props([]string{}, ...)` — **zero required fields** — and
`schema.Parse` (`~/repos/tool-store/schema/schema.go:18-22`) is a bare `json.Unmarshal` that performs
**no JSON-Schema validation at all**, so the `required: ["path","content"]` published on the
`files[]` items at `fs.go:169` is decorative.

Measured by running the real `WriteFile().Run` against the live tree, not inferred:

```
{"path":"victim.txt"}                           → "wrote 0 bytes to victim.txt"          file now ""
{"files":[{v1,"content":"NEW"},{"path":"v2"}]}  → "wrote 3 bytes to v1\nwrote 0 bytes to v2"  v2 now ""
{"path":"v3.txt","content":null}                → "wrote 0 bytes to v3.txt"              v3 now ""
```

The batch case is the one that matters: one correct write and one destroyed file, returned to the
model as a two-line **success**. Nothing upstream catches it, because `guard.isDangerous`
(`guard/guard.go:329-334`) classifies `write_files` by **name only** — the guard sees a
dangerous-tool call and cannot see that the arguments are the destructive shape. That is the failure
already named at `agentic-design-patterns.md:2015`, "fail-closed on the tool name is not fail-closed
on the argument", now with a data-loss instance attached. `edit_files` (`fs.go:233`) has the same
zero-value discrimination and is saved by accident: an absent `old_text` makes
`strings.Count(content, "")` exceed 1 and the uniqueness check refuses. **Filed as a todo.**

**What inber should consider:** the fix lives in tool-store, not here, and there are two of them with
very different blast radii. Narrow — give `Content` a `*string` or `json.RawMessage` and discriminate
on presence, which forces an answer to what an explicit `{"path":"x","content":""}` means, since
truncating to empty is a legitimate request. Broad — make `schema.Parse` enforce the `required` list
it already publishes, which is one function covering every tool at once and correspondingly riskier,
since any caller relying on a tolerated partial payload starts erroring. inber's own move,
independent of either, is that a name-only dangerous-tool classification cannot see this and never
will.

### 2. The updater must ask whether anything is live

[cline #13233](https://github.com/cline/cline/pull/13233): the background auto-updater installed the
new package while cline was running and restarted the hub, killing live sessions mid-turn with
`code=1006`, because "the running process and the files on disk are now different builds". The rule
is one sentence — **"never install while cline is running"** — and the implementation is the
interesting half: defer the install into the exit sequence, gated on the hub confirming no client is
attached, so "the new binary doesn't exist on disk until every old process has exited". Mixed-version
processes become impossible rather than unlikely.

**inber's deploy never asks.** `deploy.sh:45-46` is an unconditional `systemctl --user stop`, with no
query of live session state anywhere in the script — although the server exposes exactly that
(`GET /sessions`, `server/api.go:38`).

⚠️ **Corrected 2026-09-02. The paragraph that stood here said the graceful path "genuinely waits
… until systemd's stop timeout expires". It does not wait at all, and systemd's timeout is not
what bounds this.** The first two clauses were true and the conclusion did not follow.
`http.Server.Shutdown` closes the listeners *first* and drains afterwards, so `ListenAndServe`
returns `ErrServerClosed` at the moment the listener closes — and `Serve` returns `nil` right
there (`server/api.go:62-65`). The drain continues inside the anonymous goroutine at
`server/api.go:51-54` and **nothing joins it**: no `WaitGroup`, no channel, no returned error.
`Shutdown` blocks the goroutine that calls it, which is not the goroutine that decides to exit.

Measured with a standalone probe copying `api.go:51-54` verbatim, one 3s handler:

```
>>> ListenAndServe returned ErrServerClosed at 0.60s  <-- inber's Serve() returns nil HERE
>>> defers (cancel, pidFile.Release, g.Close) would fire at 0.60s
HANDLER FINISHED at 3.30s
Shutdown RETURNED at 3.82s
```

So `run()`'s defers fire LIFO — `cancel()` (`cmd/inber-server/main.go:109`),
`pidFile.Release()` (`:102`), `g.Close()` (`:95`) — 2.7 seconds before the turn finishes, and the
process then exits. Three costs follow. The in-flight turn is canceled roughly when the listener
closes, so the graceful window is effectively zero and `persistSessionState` never runs for it —
tool calls the turn already made leave side effects with no transcript record. The turn's
request and usage rows are written to a closed `*sql.DB`, since `Server.Close()` shuts
`g.store`, `g.modelStore`, `g.agentStore` and `g.forgeDB` while the handler is still writing to
them. And `pidFile.Release()` deletes the single-instance lock while the process is still alive
and serving, so a start racing a stop passes `Acquire()` and two servers contend on the same
SQLite files.

`deploy/systemd/inber-server.service.template` still sets no `TimeoutStopSec` and no `KillMode`,
but that is now a second-order concern: the process leaves on its own well before any systemd
timeout is reached. Open todo `2a7831d5-07e4-4293-b6d2-19b6e8a915b2` carries the same wrong
claim in its point 2 and should be read against this correction.

Two smaller things fall out of the same read. `Server.Close()` (`server/server.go:166-172`) is the
**one of four sites** that acts on a session without reading `Status` first — `session_release.go:44`,
`session_reaper.go:66` and `api_bridge.go:778` all check `s.Status == Running`. And `close()` →
`stop()` (`server/session.go:329-343`) sets `Status = Completed`, so a killed turn lands in the
*success-shaped* terminal state. **Filed as a todo.**

Worth stating what inber already gets right, because it is the half cline was missing:
`Store.InterruptRunning()` at startup (`server/server.go:111`) means persisted requests do not sit at
`running` forever — they reconcile to `interrupted`. The residual harm is the unrecorded in-flight
turn and the `Completed` mislabel, not an unbounded leak.

### 3. Checked and not worth a finding

- **[cline #13226](https://github.com/cline/cline/pull/13226)** (fail-closed remote config) — the
  headline failure is a network hiccup deleting company policy while reporting success. inber does
  not have it: `reloadRegistry` (`server/api_agent_config.go:176-181`) returns early on error keeping
  the last good map, and `LoadFromAgentStore` (`agent/registry/config.go:94-96`) **errors on an empty
  result** rather than returning an empty map, so a reachable-but-empty store cannot wipe the
  registry. The residual concerns are already filed at `agentic-design-patterns.md:4079-4110`. One
  sub-idea worth holding for the day a permission-store round-trip gates a **deny**: a revocation must
  be evaluated locally *before* any network call, so losing the network cannot silently re-grant.
- **[cline #13293](https://github.com/cline/cline/pull/13293)** (preserve LiteLLM input token limits,
  "avoids fabricating maxInputTokens when no provider metadata exists") — inber already reasons this
  way and writes it down: `agent/models.go:18-27` sets non-zero unknown-model constants precisely
  because *"a zero context window means 'no overflow guard' … answering an unknown model with zero
  would turn a missing registry row into a silently unguarded request"*. Prices at `:94-95,102-103`
  pass through unguarded, which looks like the same asymmetry but is correct — a zero price is
  truthful for a local model, and `MaxCost` should never trip on something free.
- **[cline #13310](https://github.com/cline/cline/pull/13310)** (task-scoped settings overlay
  outliving its task view) — a scope-lifetime leak; inber's nearest analogue cleans up, since
  `Session.turn`'s deferred block resets `Status`/`cancel` and calls
  `requeueInjectionsTheTurnNeverReadLocked` (`server/session.go:167-173`), pinned by
  `session_injection_requeue_test.go`.
- **[cline #13227](https://github.com/cline/cline/pull/13227)**, **[#13230](https://github.com/cline/cline/pull/13230)**,
  **[#13231](https://github.com/cline/cline/pull/13231)**, **[#13075](https://github.com/cline/cline/pull/13075)**,
  **[#13245](https://github.com/cline/cline/pull/13245)** — already covered at
  `agentic-design-patterns.md:4601`, `:4689`, `:4780`, `:4856`, `:5045`, `:5105`.

## Harness-watch — 2026-08-20: a provider's terminal states are a union inber only half-names, and a non-zero exit is not an error anywhere in the pipeline

### 1. Two turn loops, opposite fail modes, for the same unmodeled stop reason

[cline #13300](https://github.com/cline/cline/pull/13300) fixes a regression where `emitAiSdkEvents`
diverted every AI-SDK part with `providerExecuted: true` off the normal pipeline, re-emitted the two it
recognized (`web_search`, `image_generation`) as observational events, and **silently dropped everything
else**. Because `ai-sdk-provider-claude-code` marks *every* tool the CLI runs as provider-executed, whole
sessions read and edited the workspace with no tool activity in events, transcripts or UI. The fix routes
all provider-executed parts onto the observational path and widens `toolName` from the closed
`ModelToolName` union to `string`. The rule underneath: when a provider hands back a variant your
allowlist does not name, the default branch decides whether you lose data or fail loudly — and picking
"drop" by omission is the worst of the two.

inber has no provider-executed tools, so the content-block half does not transfer. The **stop-reason**
half does, and inber holds both wrong answers at once. `agent/agent.go:415` returns on
`end_turn`/`max_tokens`, `:425` loops on `tool_use`, and `:441` is
`return result, fmt.Errorf("unexpected stop reason: %s", resp.StopReason)`. The SDK inber pins —
`anthropic-sdk-go v1.35.0`, `go.mod:6` — declares six, and `message.go:5325-5333` names the two the switch
omits: `StopReasonPauseTurn` and `StopReasonRefusal`. `refusal` is reachable today on any request;
`pause_turn` becomes reachable the moment a server tool is enabled, and its documented handling is
*resume the loop*, which is the branch inber is missing rather than an error. The assistant message is
already in history — `agent/agent.go:412` runs `*messages = append(*messages, resp.ToParam())` before the
switch — but `result.Text` is empty, because text is extracted only inside the `end_turn` branch
(`:416-419`) and `processResponse` (`agent/agent_run.go:263-299`) reads only usage and thinking blocks.
Note the asymmetry with the sibling path fifteen lines up: `agent/agent.go:397-404` works to keep
`deliveredText` when a *stream* errors. A refusal is the same condition and gets none of it.

Whether that error should also mark the model unhealthy is **already an open decision** — todo
`6b4a9ab5`, which `engine/failover.go:160-166` names in a comment beside the code, saying so outright:
"Whether a refusal, or a pause_turn inber has no branch for, is a provider fault, a model fault or a gap
in inber is an open question." Not re-filed.

The OpenAI-served loop makes the opposite mistake in the same place. `mapOpenAIFinishReason`
(`agent/openai_conversion.go:244-254`) is `case "stop"/"length"/"tool_calls"` and then
`default: return anthropic.StopReasonEndTurn` — so OpenAI's `content_filter` is reported to every layer
above as a normally completed turn. `ConvertOpenAIResponseToAnthropic` does it again at `:191-201`: zero
choices returns a message with no content and `StopReason: anthropic.StopReasonEndTurn`. Per
`agent/clients.go:92` that path carries ollama alongside openai/google/openrouter. One loop turns an
unmodeled terminal state into a hard error and a model-health penalty; the other turns it into a clean
success. Neither reports what actually happened.

**What inber should consider:** name the union exhaustively in both loops rather than allowlisting three
cases. **What a fix must decide:** whether `pause_turn` continues the loop (the provider's own contract)
or errors, and whether `refusal` is an error at all or a completed turn carrying `result.Incomplete`,
which `agent/agent.go:403` already sets on the stream path. On the OpenAI side the fix is smaller and
unambiguous: a `default` that silently returns `end_turn` fabricates a canonical value where the provider
supplied a real one.

### 2. A command that exits non-zero is a success everywhere except the prose

[cline #13358](https://github.com/cline/cline/pull/13358) sets `$ErrorActionPreference='Stop'` in the
`run_commands` PowerShell wrapper. ⚠️ **Updated 2026-09-12:** #13815 has since made this entry's
account of *nested* scripts stale — an unwrapped nested script now **inherits** that `Stop`, where
before the nested child ran with its own default `Continue`. See the 2026-09-12 section §1. Without it a pipeline raising a non-terminating error per item emitted
one error record per file — measured at 10,001 stderr lines and 1.3 MB on a 10,000-file tree — **and
still resolved as SUCCESS with exit 0**. Two separable claims: a failure must terminate the command rather
than continue through the rest of the work, and the harness must not report the result as success.

inber fails the second outright and the first for multi-command calls. `shell_commands` is tool-store's
`Shell()`, registered at `tools/tools.go:34,49` and reachable through `engine/build_tools.go:49`. At
`~/repos/tool-store/tools/shell.go:82-86` a non-zero exit is folded into the *text* — `out, err :=
cmd.CombinedOutput()`, then `result = fmt.Sprintf("%s\nexit: %s", result, err)` — and `Run` returns
`(text, nil)` at `:97`. Every consumer downstream derives failure from that discarded Go error and nothing
else. `agent/chain.go:406-410` is `primaryOutput, err := tool.Run(...)` / `if err != nil {...}`, so
`isError` is false; `:416` calls `hooks.OnToolResult(blockID, name, outcome.primaryOutput, false)`;
`engine/build_hooks.go:156-159` increments `e.Turn.ConsecutiveErrors` only `if isError`, so it never
moves; and `agent/agent_run.go:421-423` writes `anthropic.NewToolResultBlock(block.ID, finalOutput, false)`,
putting `is_error: false` on the wire. The counter that stays at zero drives the error-recovery context
ladder at `engine/turn_context.go:12-18` (1 error → 20k recall, 3 → 35k, 5 → 50k), which
`agent/chain.go:336-342` documents as the reason `isError` has to be truthful. So a session whose build
has failed five times running is, to every mechanism inber has, a session in which nothing has gone wrong.

The fail-fast half: `shell.go:68-96` loops `for i, c := range cmds` and the only `break` is `ctx.Err()` at
`:70-73`, so `commands: ["./configure", "make", "make install"]` runs all three after the first fails and
returns one aggregate string with a `nil` error.

**What inber should consider:** the tool-side fix is in tool-store, and **what it must decide** is what
"failed" means for a call carrying several commands — first non-zero stops and the tool errors (cline's
choice, which makes `commands[]` behave like `&&`), or every command runs and the tool errors if any did,
or a `continue_on_error` flag whose default has to be argued for. inber's own half is independent of that
answer: `is_error` and `Turn.ConsecutiveErrors` are derived *only* from a Go-level error, so any tool that
reports failure in-band is invisible to both. Whether the dispatcher may ever read a tool's output to
classify it, or whether every tool must signal failure structurally, is the question — the current
arrangement picks the second and ships a tool that does not obey it.

### 3. The guard's mode reaches the model only as a refusal after the call

[cline #13361](https://github.com/cline/cline/pull/13361) fixes a desktop session where
`autoApproveTools: true` made the generated system prompt describe Yolo mode while the core runtime ran in
Act mode — the prompt advertised a tool (`submit_and_exit`) the session did not have. The correction: the
explicit session `mode` drives both the system prompt and the runtime tool preset, and auto-approval goes
back to being an independent tool policy that changes neither.

inber's equivalent mismatch is total and live. `engine/engine.go:205` builds the guard from the mode the
create request asked for (`e.Guard = guard.New(e.Limits.GuardConfig(mode))`), and `guard.CheckTool`
(`guard/guard.go:165-187`) really enforces it: Observe returns `Denied` for anything not read-only, Assist
returns `NeedsApproval` for the dangerous set. But the mode reaches neither of the two things that tell the
model what it can do. `buildTools` (`engine/build_tools.go:16-21`) holds no guard reference and applies no
filter, so an Observe-mode session is handed `write_files`, `edit_files` and `shell_commands` in its tools
array with their full descriptions; and `engine/turn_prompt.go` contains **no occurrence of the string
`mode` at all** — `BuildSystemPrompt` (`:83`) never states which one is in force. The only path from mode
to model is `buildToolRefusal` (`engine/build_hooks.go:93-101`), returning `"%s mode allows read-only tools
only"` *after* the model has spent a call deciding to write.

The cost compounds rather than repeating. A refusal returns `isError = true` (`agent/chain.go:390-393`), so
unlike the shell case above it *does* increment `Turn.ConsecutiveErrors`, and `engine/turn_context.go:12-18`
widens memory recall from 6k to 20k to 35k to 50k tokens — each step rewriting the cached system-prompt
prefix and re-paying for the whole prompt. An Observe-mode session that keeps trying to write is charged an
escalating cache-busting penalty for failing to guess a policy it was never told.

**What inber should consider:** the mode is the session's contract and belongs where the model reads
contracts. **What a fix must decide:** state it as a named system block, which is cheap and cache-stable
since the mode does not change mid-session, or filter the tools array by mode, which is stronger — the
model cannot call what it cannot see — but makes the tools hash differ per mode, and Assist has no clean
answer because its dangerous tools are *conditionally* available. Either way, decide whether a guard
refusal should count toward `ConsecutiveErrors` at all: it is a policy outcome, not a failure, and it is
currently the one thing driving the recall ladder in a mode where every write is refused by design.

### 4. A settled turn has no terminal state that says it failed

[cline #13330](https://github.com/cline/cline/pull/13330): turns that settled through the event stream
rather than a blocking `send()` RPC had no finalization step — `chat_done` updated the composer status but
never cleared the streaming id or reconciled against the persisted transcript, so the last bubble shimmered
indefinitely and only healed when an unrelated follow-up nudged the hydration path. The shape: the settle
path and the happy path finalize differently, and only one of them was written.

inber's settle path is a `defer`, and it erases the one state the failure path sets.
`server/session.go:166-173` registers a deferred func that takes `s.mu` and sets `s.Status = Idle`;
`:176-183` then runs the turn and, on error, sets `s.Status = Error` before returning. Deferred functions
run after the return values are set, so `:178` is a dead store — **`Error` is written at exactly one place
in the package and unconditionally overwritten microseconds later.** `Error` is a declared `SessionStatus`
(`server/session.go:22`) with a `String()` case at `:33`, surfaced by `GET /sessions`
(`server/api_sessions.go:138`), `server/api_bridge.go:236,521,576` and `server/session_management.go:43` —
and no session has ever reported it. A turn that failed is indistinguishable from one that finished. Same
class as the `Completed`-on-SIGKILL mislabel recorded at `:600-604`, from the other end of the lifecycle.

**What inber should consider:** the mechanical fix (assign in the defer, or drop the early assignment) is
not the decision. **What a fix must decide** is what `Error` means for a session that will accept the next
turn regardless: a *sticky* attribute, which is what a distinct enum value implies and what a reader of
`GET /sessions` would assume, or a transient last-turn outcome belonging on the request record. If sticky,
the next successful turn has to clear it and nothing does. If not, the value should be deleted rather than
repaired — a status nobody can observe is worse than an absent one.

### 5. Checked and not worth a finding

- **[cline #13327](https://github.com/cline/cline/pull/13327)** (skill slash commands load via the skills
  tool instead of being pasted into the user message) — the named live angle, and inber lacks the
  machinery. `grep -ri skill --include=*.go` returns nothing outside vendored paths, and there is no
  slash-command parser: `redact/redact.go:226` is the only `HasPrefix(value, "/")` in the repo and it is
  path detection. Nothing expands a command body into the user message because nothing expands commands.
- **[cline #13331](https://github.com/cline/cline/pull/13331)** (agents create scheduled tasks) — inber
  already ships `scheduler` (`tools/tools.go:45`), and the hazard is **already written down and pinned**:
  `guard/classification_test.go:141-215` names `scheduler` in `unclassifiedToday` with the exact reason —
  an assist session can schedule shell work it is not allowed to run directly, and nothing asks an
  approver. It is not reachable today for a second reason that test does not cover: `agent_tools` in
  `~/.config/agent-store/agents.db` holds **0 rows**, so `e.AgentConfig.Tools` is empty for every agent and
  `buildTools` always takes the `buildDefaultTools` branch, which omits `scheduler` and `browser`. The hole
  opens the first time any agent config names a tool at all.
- **[cline #13336](https://github.com/cline/cline/pull/13336)** — covered 2026-08-19 §1 above (`:530`).
- **[cline #13391](https://github.com/cline/cline/pull/13391)** (@ file mentions break on paths with
  spaces) — inber has no mention syntax; the three `grep -i mention` hits are English prose in comments.
- **[cline #13369](https://github.com/cline/cline/pull/13369)** (strip the `<user_input>` envelope when
  copying a user message) — the principle, that a transport envelope is presentation and must not leak into
  what the user takes away, is the standing entry at `opencode.md:511-535` (2026-06-19) for inber's
  `"[New message from user while you were working]"` wrapper. No new surface: inber has no copy action, and
  `session/prompts_write.go:203` renders `[tool_use: %s]` at the display edge, which is where it belongs.
- **[cline #13413](https://github.com/cline/cline/pull/13413)** (work summary undercounts wall time when
  pre-tool thinking attaches to the answer) — a webview grouping bug plus a projection-ordering fix.
  inber's projection is already in live-stream order for the reason cline had to fix: `processResponse`
  emits thinking (`agent/agent_run.go:290-298`) before `executeTools` (`agent/agent.go:426`) emits any tool
  call. And no inber duration derives from timeline row timestamps — `server/api_oneshot.go:101` uses
  `time.Since(start)` — so there is no figure to undercount.
- **[cline #13179](https://github.com/cline/cline/pull/13179)** (stream run command output) — real gap, no
  finding, because there is nowhere to put it. `tool-store/tools/shell.go:82` is a single buffering
  `cmd.CombinedOutput()`, and inber's tool channel is one `OnToolResult` call at completion
  (`agent/chain.go:416`); there is no partial-tool-output event in `agent.Hooks`. Adding one is a protocol
  change, not a fix.
- **opencode**, whole window — the three non-model-churn candidates (#43099 oversized websocket fallback,
  #43248 malformed model costs, #43188 session request headers) are all covered by the 2026-08-19 entry at
  `opencode.md:570-591`. Everything else in that repo this window is model and pricing churn.

## Harness-watch — 2026-08-21: a synthetic delimiter inber emits is a delimiter a tool result can also emit, and a hook whose output nobody reads cannot honor the contract it advertises

### 1. The hook-context channel, and the injective escape that makes it forgeable-proof

[cline #13297](https://github.com/cline/cline/pull/13297) gives tool hooks a `appendContext` result and
flushes all collected hook text as **one trailing user message after the tool-result messages** — *"A
single trailing user message (rather than text parts inside tool messages, or interleaved user messages)
keeps tool-result parts contiguous and first in the merged user turn, which providers require."* Three
things the body does not advertise are the interesting half:

- each block is stamped `<hook_context source= tool_name= tool_call_id=>`, because *"parallel tool
  execution collects them in completion order, so position alone cannot identify the tool"*;
- attribute values go through an **injective** escape (`_`→`__`, so *"no two distinct ids can collapse to
  the same sanitized stamp"*), and embedded `<hook_context` / `</hook_context` in the body is neutralized,
  *"so neither provider-supplied ids nor hook output can corrupt or spoof the block markup"*;
- the message is minted `displayRole: "system"` — model-visible, transcript-invisible.

inber emits synthetic model-visible wrappers with fixed literal delimiters and no escaping of any kind.
`agent/agent.go:354` appends `"\n\n[New message from user while you were working]\n" + text` **into the
same user message that carries the tool_result blocks** — so the forged and the genuine article would sit
inside one message, adjacent, distinguishable only by which content block they landed in. The same shape
is at `conversation/summarize.go:107` (`[Conversation Summary — %d earlier turns condensed]`),
`server/session_forking.go:63` (`[System] You are a forked sub-agent…`) and
`conversation/message_utils.go:166` (`[tool_use: %s]`, which is the rendering handed to the *summarizing*
model). A `read_files` of a document containing the steer literal is the whole attack.

**Two things checked and found not to be defects, so the next pass does not re-derive them.**
(a) Nothing in inber *parses* these literals: `session/turn_counter.go:21` and
`conversation/message_utils.go:22` only name them in comments, and `StartsUserTurn`
(`conversation/message_utils.go:29`) discriminates on block **type**, not on text. So a forged literal
cannot move inber's turn accounting — only the model's belief. (b) The append at `agent/agent.go:348-359`
targets `messages[len-1]`, which at that point in the loop is always the user message holding the tool
results, so the steer cannot land on an assistant message and be attributed to the model.

**What inber should consider:** #13297's escape is one function and it is the cheap half. **What a fix
must decide:** whether the delimiter becomes a per-session nonce (unforgeable, but it moves the cached
prefix — `agent/agent.go:555` anchors `cache_control` on the last block of this very message) or stays
fixed and the *tool output* is scanned and neutralized on the way in (cache-safe, but it is a scan on
every tool result). Those two have different costs and only one of them is free.

### 2. A fire-and-forget hook cannot honor a control contract

[cline #13298](https://github.com/cline/cline/pull/13298) found PostToolUse hooks running detached with
`stdio: ["pipe","ignore","ignore"]`, so *"their entire JSON output is discarded — contextModification
**and** cancel."* The fix restores blocking execution under the same 120s cap as PreToolUse, and states
the trade-off as a principle rather than a regret: *"The alternative (staying async and dropping output)
is what produced the bug: the documented contract can't be honored without reading the hook's stdout, and
a detached process's exit can't be awaited without blocking anyway."* Note this is the argument in the
**opposite** direction from codex's async-hooks change recorded at
`agentic-design-patterns.md:4017-4019`, and it is this one that transfers, because inber's post-tool hook
already does real work.

inber's channel exists and is narrower than it looks. `agent.Hooks.PostToolResult`
(`agent/agent.go:65`) returns a string that becomes a model-visible injection
(`agent/agent_run.go:426-430`), and `engine/build_hooks.go:167-191` routes it to the workflow hooks
(auto-commit, auto-format, build/test) and the forge hook. But the forge hook's `action` is only
`Log.Info`'d (`engine/build_hooks.go:181-185`) — its `Kind` and `Reason` reach a log line and nothing
else — and the two provider loops disagree about when the hook runs at all. See the sweep entry below:
on the Anthropic path a failed tool call never reaches `PostToolResult`, which is also how the
`toolInputsCache` leak got in.

## 2026-09-01: an abort is a state, not an event — three PRs in one window, at three depths

[#13677](https://github.com/cline/cline/pull/13677) `fix(core): propagate parent aborts to
delegated subagents`, [#13647](https://github.com/cline/cline/pull/13647) `Propagate session aborts
to teammates`, [#13678](https://github.com/cline/cline/pull/13678) `fix(desktop): keep Stop
available for running child agents`.

The first two are the signal traveling down — a parent abort that left delegated children running.
The third is the one worth stealing, because it is not about the signal at all: a Stop control that
disappeared while a child was still running is a system deciding, on the user's behalf, that the
abort is over. Together they say an abort is a state the system has to keep being in, not an event
delivered once.

inber has the cascade and not the state. `StopSession` (`server/session_management.go:82-100`) reads
`s.Children`, recurses depth-first, and stops itself last — the #13647 half is done and correct. But
the child's *return path* has no cascade: `deliverResult` reaches
`server/spawn_delivery.go:101`, `injectIfRunning` returns false for a parent that is no longer
running, and the fallback starts a fresh turn on the session the user just stopped, under
`context.Background()`. Filed as `27dcb8e6-8844-41ef-8960-85feee45ae9d`. Its twin at the entry point
— a child stopped before its turn begins runs the whole task anyway, because `stop()` writes a
status `turn()` never reads — is `7de193b1`, and the two want one answer about whether `Completed`
gates `Session.turn`.

Also this window, and a different lesson:
[#13583](https://github.com/cline/cline/pull/13583) `fix(core): stop an empty capability list from
stripping image input` — an empty list read as a deliberate "supports nothing" rather than "not
configured". inber has no capability list and no image handling, so the subject does not transfer,
but the *shape* does with its polarity flipped: `FilterMessagesForAnthropic`'s assistant branch
(`agent/openai_conversion.go:320-327`) *writes* an empty block list as if it were a message, while
the user branch twenty lines below asks `len(newBlocks) > 0` first. Filed as
`b0f47ede-be6e-4d1d-af81-f5ca1e51943c`.

Routine in the same window, recorded so it is not re-read: desktop marketplace redesign (`#13653`),
shared attachment drop zone (`#13672`), Windows Authenticode signing (`#13607`, `#13021`),
searchable session history (`#13420`), agent-created schedules anchored in `.cline`
(`#13634`, `#13613`). The hook-crash fix (`#13422`) is the 2026-08-30 entry and adds nothing new.

## Harness-watch — 2026-09-02: one rule with three implementations, and the strictest one guards a destructive step

### 1. The model-facing rejection string is load-bearing

[cline #12673](https://github.com/cline/cline/pull/12673): a terse `"User denied the tool
execution"` reads to a model like a system fault, so it retries or routes around. cline
centralised two constants and appends them in one place, `prepareToolExecution()`, so every
client sends the identical *"…rejected by the user and not executed. -- NOT a tool or system
failure. Clarify with user before proceeding."*

inber already has the single-wording half: `agent/chain.go:257-259` `RefuseToolCall` renders
`refused: %s was not run — %s` and is the only refusal wording, used by the primary call
(`:389-391`), the `then` chain (`:437-443`) and each sideband field
(`agent/sideband.go:231`). **What inber should consider:** the missing second sentence — the
explicit "this is not a failure" — belongs in the reason string at
`engine/build_hooks.go:96-99`, which is where the wording is authored.

### 2. Three sentence splitters disagree, and the one guarding a destructive truncation is the strictest

[cline #13584](https://github.com/cline/cline/pull/13584) found three code paths each
translating model capabilities with their own `switch`; builtins emitted `["text"]` where the
others emitted `undefined`, stripping tool definitions from four models. The fix forces one
exported translator with a compile-time decision per capability.

inber has the same shape. `conversation/manage.go` runs auto-save-to-memory and then
truncation over the same assistant text, and each half uses its own splitter:

- `conversation/manage_auto_save.go:122-141` `extractKeySentences` — `strings.FieldsFunc` on
  `.`/`!`/`?`, threshold `len(sentence) > 20`, **no fallback**.
- `conversation/manage_text_utils.go:33-50` — same job, threshold `< 10`, and at `:48-50` a
  fallback: `textutil.TruncateWith(text, 300, "...")`.
- `session/checkpoint.go:219-240` — a rune scan that **keeps** the terminator and thresholds
  at `> 10` on the untrimmed fragment.

All three are live (`engine/build.go:125`, `engine/lifecycle.go:195`, `:233`).

**Measured, not inferred.** Running `extractKeySentences` verbatim over four realistic
assistant openings, two return nil:

```
1. First item. 2. Second item. 3. Third item.       -> 0 frag  DROPPED
I made three changes. 1. Rewrote the parser to ...  -> 1 frag  saved
Deployed v2.1.4 to production. The rollout comp...  -> 0 frag  DROPPED
The migration finished and every row was verifi...  -> 1 frag  saved
```

`FieldsFunc` splits on every `.`, so a numbered list — the most common opening for agent
prose — burns slots on `1` and `2`, and the `i >= maxSentences` break at `:132` counts those
skipped fragments against the budget. `v2.1.4` breaks the third case the same way. On nil,
`manage_auto_save.go:90-92` does `continue` **with no log and without incrementing `saved`**,
and `manage.go:122-132` then truncates that same message to ~300 characters: the detail is
gone from the live conversation and no memory row exists. The file's own comment at
`:109-111` states the rule being broken — *"a save that failed is content leaving the process
for good. Say so rather than counting it and moving on"* — and enforces it only for a
`memStore.Save` error, not for an empty extraction. Every fragment of length 11–20 also lands
in the gap between the two thresholds: kept by the truncator, rejected by the extractor. The
name lies too: it returns up to N of the *first* N fragments clearing a length filter, not
"the first N sentences".

**What a fix must decide:** (a) whether these are one function or two — they answer different
questions, "what stays in context" versus "what gets persisted", so collapsing them is a
semantic claim, not a refactor; if collapsed, whether 10 or 20 wins. (b) Whether
`extractKeySentences` inherits the 300-byte fallback, which turns auto-save from "save facts"
into "save something for every truncated message" — a write-volume decision against
memory-store. (c) Whether an empty extraction should *block* the truncation at
`manage.go:122` or merely log; blocking makes pruning refuse to free tokens, the opposite of
what the caller asked for. (d) Whether `session/checkpoint.go:219` joins the rule at all,
given it keeps terminators on purpose.

### 3. Assist mode cannot tell "the approver said no" from "there is no approver"

`guard/guard.go:177-182` collapses two events into one verdict: `approve == nil` (nobody to
ask) and `approve(...) == false` (a human refused). `engine/build_hooks.go:98` then renders
that single verdict with one hardcoded explanation — *"…and this session has no approver to
ask"*.

**Reported as latent, because it is.** `ApprovalFunc` is set by no production site — only
three test files — so the string is accidentally true today. It becomes false on the first
commit that wires an approver, and fails in the exact direction #12673 documents: a model
told the session has no approver reads a configuration gap, not a decision, and reasonably
tries another route to the same effect.

**What a fix must decide:** whether `ToolVerdict` grows a fourth value (`DeniedByApprover`,
distinct from the policy `Denied`), or whether `CheckTool` returns a verdict plus a reason and
`buildToolRefusal` stops authoring explanations it cannot verify. The first changes an
exported enum every switch must then handle; the second moves the wording to where the fact
lives but away from the other refusal strings. Both must also settle whether a human denial is
*terminal* — cline's answer, "clarify with the user before proceeding", needs a channel inber
does not have.

### Also checked this window, nothing to import

- **[#13626](https://github.com/cline/cline/pull/13626)** — a checkpoint restore now refuses
  when HEAD moved past the checkpoint, reporting the commit count, and uses
  `git update-ref HEAD <new> <old>` as a compare-and-swap. inber's `checkpoint/checkpoint.go`
  is an honest sketch: every method returns `ErrNotImplemented` and the package doc names the
  three open design questions. The transferable rule — a destructive step refuses rather than
  silently skips — is what §2 above violates in a different package.
- **[#13549](https://github.com/cline/cline/pull/13549)** — sanitize credentials at the write
  boundary; clipboards inject newlines, zero-width spaces and BOMs. `agent/clients.go:46-63`
  never trims, and `mc.IsOAuth = strings.HasPrefix(apiKey, "sk-ant-oat01-")` (`:89`, repeated
  at `:114`) fails on a *leading* invisible — silently downgrading an OAuth token to the
  `X-Api-Key` path with different beta headers. Worth a trim at the resolve boundary; folded
  into the credential-lifecycle question in `goose.md`'s 2026-09-02 §3 rather than filed twice.
- **[#13583](https://github.com/cline/cline/pull/13583)** — already covered (2026-09-01,
  `b0f47ede`). Re-verified: inber has no capability or modality gate, and the nearest
  analogue, `agent/agent_run.go:151-153` `toolsWereWithheld`, gets the tri-state right.
- **[#13639](https://github.com/cline/cline/pull/13639)**,
  **[#13744](https://github.com/cline/cline/pull/13744)**,
  **[#13727](https://github.com/cline/cline/pull/13727)**,
  **[#13420](https://github.com/cline/cline/pull/13420)**,
  **[#13017](https://github.com/cline/cline/pull/13017)**,
  **[#13629](https://github.com/cline/cline/pull/13629)**,
  **[#13634](https://github.com/cline/cline/pull/13634)**,
  **[#13565](https://github.com/cline/cline/pull/13565)** — no inber surface: `tools/mcp` is
  stdio-only with zero importers, there is no cross-harness session format, no filesystem
  watcher, no local schedules home, and no token refresh (delegated to auth-store).
- **#13677 / #13647** (parent aborts to delegated subagents) — the whole abort-cascade theme
  was this file's 2026-08-31 entry. Not re-reported.

## 2026-09-08: the guard was written, reviewed, and never once ran — plus what an imported transcript has to survive

Three cline PRs this window, all with the same underlying question: *what does
this component actually know, as opposed to what does it claim?* Written up in
full in `agentic-design-patterns.md` (§ 2026-09-08); the short form:

- **[#13835](https://github.com/cline/cline/pull/13835) (`adbfbd97`) —
  `apply_patch` Add File refuses to overwrite.** The guard
  `if (path in this.currentFiles) throw new DiffError('Add File Error: File already exists')`
  existed all along in `PatchParser.parseAdd`, and had never fired: `loadFiles()`
  populated `currentFiles` only from `extractFilesForOperations(lines, [UPDATE, DELETE])`,
  so an ADD target was never in the map. Silent, total overwrite of an existing
  file. The fix reads ADD targets from disk too and rejects in
  `computePatchChanges`, i.e. before `applyChanges` writes anything, and the
  `DiffError` propagates out of the executor so the model reads
  `Add File Error: File already exists: note.txt` as its `tool_result`.
  cline notes the hole is inherited verbatim from OpenAI's reference
  `apply_patch.py` — **anyone who ported that reference tool ported the bug.**
  The test to copy asserts the rejection *and* that the original bytes are
  unchanged; asserting only the throw passes against a version that threw after
  writing.
- **[#13744](https://github.com/cline/cline/pull/13744) (`b9977a13`) — import
  sessions from Claude Code, Codex and opencode.** No intermediate
  representation by design; all three collapse onto Anthropic's four block
  types. Claude Code's `.jsonl` is a `parentUuid` tree, not a list (a
  user/assistant-only walk collapsed 123 messages to 1). Codex's user-role
  `response_item`s are injected AGENTS.md context and must not be imported as
  prompts. The three-pass `sanitizeImportedMessages` drops orphaned
  `tool_result`s, rebuilds each answer as one consolidated results message in
  `tool_use` order with explicit placeholders, and strips thinking signatures
  because they only validate against the originating session. **History has to
  survive being sent back to a provider.**
- **[#13652](https://github.com/cline/cline/pull/13652) — Hub-managed Agent
  Plugins.** Discovery is limited to `~/.agents/plugins` on the host and
  workspace `.agents/plugins` is *deliberately* ignored, so opening a repository
  cannot activate repository-controlled MCP servers. Containment is re-checked
  after `${...}` expansion, not only before. Snapshot rule, stated: new sessions
  pick up changes immediately, an already-running turn keeps the capabilities it
  started with.
- **[#13649](https://github.com/cline/cline/pull/13649)** retires built-in
  `.clineignore` — it only filtered automatic context loading and any shell
  command walked around it — in favor of a `PreToolUse` hook that cancels the
  call. `.clineignore` itself is write-protected, found when the model edited the
  ignore file to add `!key.pem` and then read the file. **An advisory filter is
  not a control, and a policy file the model can edit is not a policy.**

Checked and thin: **#13816** (silent shell-integration successes reported as
`[Command exited with code 1]` with a clipboard snapshot attached; fixed by
gating the fallback on the OSC 633 `CommandExecuted` marker) carries one real
idea — *"empty output" and "capture failed" are different facts and conflating
them lies to the model* — inside a pile of VS Code terminal plumbing. **#13785 /
#13787 / #13727** are hub version-prompt release engineering; the only durable
line is *don't prompt for something the user cannot act on*. **#13758** restores
the proto3 JSON contract at the dispatcher rather than in every handler —
correct instinct, no Go analogue.

## 2026-09-09: two messages that had to say more — a credential's whitespace, and a tool error the model can act on

Both PRs this window are about a string that was technically correct and useless
to whoever read it next.

**[#13716](https://github.com/cline/cline/pull/13716) — sanitize credential
fields when saving provider settings.** `sanitizeSecret()` now runs over
`apiKey`, `auth.{apiKey,accessToken,refreshToken}`, `aws.*`, `gcp.*`, `sap.*`
and every custom header *value*: it strips `/[\p{Cc}\p{Cf}]/gu` — BOM, zero-width
space, bidi marks, CR/LF — trims, and returns `undefined` if only whitespace is
left. The rationale is the transferable half: *"A pasted credential can carry
invisible control or format characters … that make the provider reject it with a
401 indistinguishable from a genuinely wrong key — while masked rendering hides
the corruption from the user."* Three failures stack — the transport adds the
character, the provider's error does not distinguish it, and the UI's own
masking hides it — so the only place it can be caught is at the boundary where
the value is stored.

The rule: **a credential's whitespace is a property of how it was transported,
not of the secret.** Normalize at the storage boundary — and never let "has
whitespace" silently reclassify the value as not-a-credential.

inber has the same exposure from the opposite end, and it is now measured.
`redact/redact.go:220` refuses any value containing a space, tab, CR or LF, and
`redact/redact.go:121` discards `AddLiteral`'s return value, so a credential
with one trailing newline is dropped from the redactor's literal set in silence.
On this host that particular case is not live, but a worse one is: the literal
set is **empty** (`LiteralCount() = 0`, measured against the live server
environment), because the only environment credential present is
`AUTH_STORE_TOKEN` at 8 bytes against a `minimumLiteralSecretLength` of 12.
Written up in `agentic-design-patterns.md` 2026-09-09 §1 and filed.
`cmd/inber-server/authstore.go:79` is the direct twin of cline's fix — it
`os.Setenv`s the resolved secret with no `TrimSpace` while trimming the *error*
body four lines above at `:57`.

**[#13970](https://github.com/cline/cline/pull/13970) — tell the model how to
recover when `old_text` is null.** The old message was `"Parameter old_text is
required when editing an existing file without insert_line"`: true, and it
produced a loop, because models that fill an optional parameter with `null` tend
to resend the identical call. The replacement names the file, distinguishes
`null` from omitted, states both recovery routes, and ends **"Do not re-send
this call unchanged."**

The rule: **a tool error must name which argument, say what a valid value is,
give the alternate route, and forbid the unchanged retry.** Otherwise the error
is not a signal, it is a loop — and a loop is billed per iteration.

inber's twin is filed. Five server tools hand the stdlib's error straight to the
model (`server/workspace_tools.go:42,128,201`, `server/spawn_tools.go:39,112`),
so the model reads `json: cannot unmarshal null into Go struct field
.workspace_id of type string` — a Go type and a Go field name, no valid value,
no alternate route, no instruction against resending. What makes it expensive
rather than merely rude is what the error is wired into:
`engine/build_hooks.go:157` increments `ConsecutiveErrors`, and
`engine/turn_context.go:11-19` widens memory recall 6,000 → 20,000 → 35,000 →
50,000 tokens at 1/3/5 errors, each rung re-billing the whole prompt by
`agent/chain.go:337-342`'s own account. cline fixed the message; the second half
of the question inber has to answer is whether a malformed-arguments result
should count as an error rung at all.

## 2026-09-11: an acceptance that is one transaction, and a listing window that children crowd out

**[#14039](https://github.com/cline/cline/pull/14039)** — event ingress persisted the event id
*before* matching, so a failure after the first of two matching automations left a `failed`
tombstone the duplicate check read as "processed", and redelivery was refused. Now one
`BEGIN IMMEDIATE` transaction covers the event record, the queued runs, debounce state and the
final status; failure rolls back everything and propagates; the producer can redeliver. The rule:
a dedupe key written before the work it dedupes is a lost-work bug with a retry-proof cover.
inber's bus ingress has no dedupe key at all (`c6c830da` — dropped on a full channel), so it has
the opposite defect; nothing new.

**[#13887](https://github.com/cline/cline/pull/13887)** — "every day all my tasks are gone": the
history list over-fetched 2× the page and dropped child rows client-side; children sort after
their root, so one session with more children than the window pushed itself and every older root
out, and an empty page read as "history exhausted". Checked inber: `/api/sessions/history`
(`server/api_sessions_history.go:104-190`) walks every transcript, sorts, then cuts to `limit`
with **no** child filter, so it cannot lose a root this way — it returns children as peers
instead, which is the bug `e37fc5f4`/`c81c4b63` already describe from the event side.

**[#13886](https://github.com/cline/cline/pull/13886)** — an imported session's provenance was
overwritten with `mode: "user"` on the first resume, "exactly when the errors we want to filter
would happen". inber's `54a046c8` is the same shape one layer up: a revived session re-derives
its role from live config. **[#13969](https://github.com/cline/cline/pull/13969)** — the
mistake-limit stop was silent on desktop because the decision callback the CLI supplies was
missing; a limit with no one to ask defaults to stopping, and stopping looked like a cancel.
inber's `ConsecutiveErrors` has no limit to trip (`engine/turn_context.go:12-19` only widens
recall), so there is no stop to be silent about — see `5a4138e1`.

## Harness-watch — 2026-09-12 (#14025, #13815, #14004, #13974): the wrapper's own parser is a layer the model cannot see, and a dispatcher must never await the work it dispatched

None of these four appears in this file or in `agentic-design-patterns.md`.

### 1. #14025 + #13815 — one change at two depths

`46ba1d32` is the executor half. `ShellInvocation` gains an `executable` field, because unwrapping a
nested shell **can change which binary runs**; `parseNestedPowerShellCommand` strips one redundant
`powershell|pwsh [-flags] -Command "<script>"` layer per pass; `getPowerShellEdition` classifies by
**executable basename only** — `powershell(.exe)` → windows, `pwsh(.exe)` → core — with no version
probe. `decodePowerShellDoubleQuotedString` is edition-sensitive in exactly two places
(`` `u{…} `` and `` `e `` are PowerShell 7 only), and **the decoding edition is the outer shell's,
not the requested inner one**: the parser that owns the string decides.

The unwrap allowlist is narrow and every entry is justified. Only `-NoLogo`, `-NonInteractive` and
`-NoProfile` may precede `-Command`, and **`-NoProfile` is mandatory** — without it the nested shell
would load the user's profile, which the profile-less outer bootstrap cannot reproduce, so it keeps
its own process. `-ExecutionPolicy`, `-File`, `-WorkingDirectory` and abbreviations all abort the
unwrap. `e4f1df2c` is the prompt half: the tool description now names the exact edition and adds
*"Write commands directly; do not wrap them in another `${executable} ${-Command}` invocation."*

The bug underneath is the good part. cline's PowerShell path feeds the command through a **stdin
bootstrap executed as outer PowerShell source**, so a model-written
`powershell -NoProfile -Command "Get-ChildItem | Where-Object { $_.Name -like '*.ts' }"` had `$_`
interpolated to empty **by the outer parser, before the nested shell existed** — one error per
enumerated item, looking like a hang, while the nested child still **exited 0**. Single-quoting
avoids the interpolation but loses embedded double quotes, so there was no correct way to write it.

**The rule: when a harness executes model-written text inside a wrapper it controls, the wrapper's
own parser is a layer the model cannot see — name it in the tool description or collapse the
redundant nesting before parsing, and never let a helpful outer parse silently consume the inner
script's variables.**

Two contrast points are worth more than the PR alone.
⛔ **`:713-717` above is now stale**: that entry (#13358) described the bootstrap setting
`$ErrorActionPreference='Stop'`, and an unwrapped nested script now **inherits** that `Stop` where
before the child ran with `Continue`. And `agentic-design-patterns.md:7510-7512` records codex
#41232 *probing and caching* the PowerShell version; cline decided the opposite — classify by name,
never probe, because a version string is volatile prompt text and a probe is a startup cost. Two
harnesses, opposite answers, one week apart.

- **What inber should consider:** the transfer is thin but real. The anti-wrapper sentence is
  PowerShell/cmd only; the POSIX branch gets no such guidance. inber's shell tool lives in
  tool-store as a hardcoded `bash -c` (`tool-store/tools/shell.go:76`) and its description never
  names the shell, so `bash -c` quoting semantics are undocumented to the model. Not an inber-repo
  defect, so not filed here.

### 2. #14004 — the title under-describes it by about two thirds

"Prevent polling stalls" covers four mechanisms. The dominant one: `tick()` guarded on
`this.ticking`, and the old body was `await Promise.allSettled(claims.map(c => this.executeClaim(c)))`
**inside** the guarded region with `ticking = false` in the `finally` after it. Since `executeClaim`
awaits a whole agent turn, **the runner claimed no new work of any kind while any single run was in
flight.** Fixed by launching executions into a tracked set, releasing `ticking` immediately, and
moving the `allSettled` outside. The other three: `start()` awaited the first tick before installing
the interval; per-spec concurrency was enforced **after** `claimDueRuns` had already burned an
`attempt_count`, and because the claim query was `ORDER BY scheduled_for LIMIT n`, a backlog of
blocked siblings from one saturated spec **starved every other spec** (replaced by correlated
subqueries inside the existing `BEGIN IMMEDIATE`, with the selector re-run `LIMIT 1` in a loop so
capacity is re-evaluated per claim); and after system sleep the runner saw its own live run as
lease-expired and double-started it, fixed by renewing locally-active claims *before* querying for
expired work.

Riding along and arguably better material: **terminal status is now persisted before the report is
written.** Previously `writeCronRunReport` ran first and its path was passed into `completeRun`, so
a filesystem failure meant the run was never marked done, its lease expired, and **the agent turn
re-ran**. Cancellation goes through an `AbortController` and an interrupted run is recorded
`cancelled`, **not requeued** (*"not automatically replayed after possibly performing external
work"*), and run telemetry is wrapped in a bare try/catch because *"observability must never prevent
scheduled work from running or completing."*

**The rule: a dispatcher must never await the work it dispatched — serialize only the claim, enforce
capacity inside the same transaction that hands it out, and persist terminal status before any side
effect that can fail.**

- **What inber should consider:** measured, and the answer is that `~/repos/scheduler` does **not**
  have the dominant stall — `internal/cron/cron.go:65-77` keys an in-memory `inFlight` map per job
  id and robfig runs each entry in its own goroutine, so a long job drops only its own overlapping
  ticks. Single process, no DB claim, no lease, so the capacity-race and sleep/resume classes do not
  apply either. Recorded as a negative result so the next sweep does not re-derive it.

The timezone half carries the better rule and a live scheduler gap:
`timezone` defaults to the resolved local zone **only for recurring** schedules — a one-time
schedule keeps the caller's value untouched, because a one-off carries an absolute instant and a
zone on it would be a lie — and the default is communicated to the model in the schema's
`.describe()` rather than left to inference. `preserveRoutineCron` returns the **original** cron
string when the form's timing fields are untouched, so an unrelated edit cannot downgrade an
advanced expression. **A default is a create-time decision: resolve it once at creation and store
it, because defaulting at read or save time silently rewrites records the user never touched.**
⚠️ `~/repos/scheduler` stores no zone at all — `cron.New()` is called with no `WithLocation`
(`internal/cron/cron.go:46,56,136`) and `grep -rn CRON_TZ --include=*.go` returns nothing, so the
only `CRON_TZ` on this box lives inside job 82's free-text `schedule` string. `cron.ParseStandard`
accepts the prefix but never requires or preserves it, so a `PATCH` that forgets to retype
`CRON_TZ=America/Los_Angeles` silently moves the job to host-local time with nothing reporting it.
Not an inber-repo defect, so not filed here; the fix would have to decide between a zone column
(correct, needs a migration) and a PATCH that refuses a schedule edit dropping a previously-present
`CRON_TZ=` (cheap, catches only the drop case).

### 3. #13974 — mostly plumbing, three axes are not

About 30 of 34 files are skippable — lockfile, a fourth `createOTLP*` in the shape of the existing
three, remote-config schema churn, a RUNBOOK. `langfuse-telemetry.ts` is not, and three of its four
decisions were added as **review-fix commits inside the same PR**, which is the tell:

- **Deterministic whole-task sampling.** `fnv1a32(samplingKey) % 100 >= percent`, key = first
  non-empty of `sessionId` → `conversationId` → `distinctId`. Every request in a task decides
  identically and retries decide identically, so a sampled trace is never a fragment — and below
  100% with no key it stays **off** rather than deciding per request.
- **Fail-closed consent, re-read per stream**, because AI-SDK spans bypass the wrapper that enforces
  opt-out for events and metrics. Only `ENOENT` reads as opted-in; malformed JSON — explicitly
  *"a torn read while the non-atomic writer is mid-rewrite"* — returns opted-out. The comment is the
  rule: *"consent that cannot be verified is not consent."*
- **One export path per host, identified by a marker its creator stamped.** Export fan-out is
  processor-level, so attaching the direct span processor to a host-registered provider ships every
  span twice. The previous structural sniff (`has addSpanProcessor/forceFlush/shutdown`)
  **misclassified a console-only tracer as the relay**; replaced by an `OTLP_TRACE_RELAY_MARKER`
  stamped only when a real OTLP processor was created, parked on the provider reached through the
  OTel API global *"which survives bundled module duplication where a module-level registry would
  not."*

⚠️ Do **not** read the content flag as privacy-by-default: `recordInputs`/`recordOutputs` default
false, but the PR body is candid that rollout ships content **on** from first activation with no
metadata-only phase planned. It is a kill switch, not a posture.

**The rule: a second enablement path for telemetry inherits none of the first path's guards.**
Partial overlap with `agentic-design-patterns.md:6138` (goose #11381, redaction scope) on the content
axis only. inber emits no traces, so there is no direct transfer.

## Harness-watch — 2026-09-16 (#14120, #14141, #14116): a per-token event must not cross a per-event boundary

**[#14120](https://github.com/cline/cline/commit/94980446)** — the hub forwarded every
`AgentRuntimeEvent` to a client-contributed `onEvent` hook as a capability round trip
carrying the full session snapshot, **and the agent loop awaited it**: ~200–300 KB of
serialization, one persisted `capability.requested` row, four log lines and a blocking IPC
hop *per token*. Fixed with a three-name denylist (`assistant-text-delta`,
`assistant-reasoning-delta`, `tool-updated`) checked in `createHookProxies` before the round
trip, plus `PRAGMA synchronous = NORMAL` so the surviving rows stop costing an fsync each.
The rule: **decide which events are payload and which are progress, and let only payload
cross a boundary whose cost is per-event.**

Measured against inber: **already clear on the sub-agent axis** — `server/spawn.go:73-99`
drops `delta`, `tool_call` and `tool_result` from the child→parent forward and relays only
`status`/`thinking`, with the reason written down; `OnThinking` is per-block, not per-chunk
(`agent/agent_run.go:290-297`); the bus fan-out is one marshal and one buffered NATS publish
per delta. **Not clear on the SSE axis:** `server/api_run.go:60-66` writes and flushes per
event synchronously from inside the model-stream read loop, and `server/api.go:42-45` builds
its `http.Server` with no `WriteTimeout` — grepped, there is no read, write or idle timeout
anywhere under `server/`. Filed; the stall was not reproduced, only the absence of every
bound.

**[#14141](https://github.com/cline/cline/commit/e21b5903)** — `firstGeneratedModelId` took
the head of a release-date-ordered catalog mixing tiers, so the default drifted to whichever
free model shipped last; the fix filters on the required tier and the test asserts the tier,
not an id. **The rule: when you take "the first entry" of a catalog you do not own, filter on
the property you actually require — the sort order is not that property.** inber's
`engine/failover.go:47-56` takes the first healthy-or-unknown entry of model-store's
unfiltered `FailoverChain()`; the live chain interleaves `gpt-5` at priority 30 behind five
anthropic rows, so failover can cross providers — and therefore cross *execution loops*.
Recorded as an amendment on todo `905a5e68`, which already names that file.

**[#14116](https://github.com/cline/cline/commit/17529c8c)** (SSH remote environments, ~3,400
lines) — two rules survive the size: a discovery record is reclaimed **only on `ESRCH`**,
because a permission error or a failed probe is not proof of death; and
`assertProfileUpdateAllowed` refuses to change host/user/port of an existing environment at
all, and the identity file while connected — the identity a live resource was reached with is
immutable for its lifetime. inber's `server/pidfile.go:34-36` treats any
`proc.Signal(0) != nil` as "gone", folding `EPERM` into `ESRCH`; unreachable on a single-uid
host, so a note rather than a finding.

Screened, carrying nothing: `36905f11` (#14055) PowerShell prompt wording, same family as the
2026-09-12 entry; `82b8e1fa` (#13368) and `d718dd16` webview catalog filtering and a
TypeScript type-parameter break; `128ec277` decouples a Bedrock test from the generated
catalog (a test must not read its premise from an artifact someone else regenerates — no
inber analogue, its engine tests use fakes); `desktop/*` UI.

## Harness-watch — 2026-09-17 (#14195): arm compaction on the tokens the provider counted, not on an estimate

[`cb0092e3`](https://github.com/cline/cline/commit/cb0092e3) ([#14195](https://github.com/cline/cline/pull/14195)).
cline's compaction trigger compared a ~3 chars/token estimate against the window. Dense
content (disassembly, minified source, image dumps) tokenizes far tighter than that, so
Terminal-Bench runs reached 261,699 of 262,144 real input tokens with **zero** compaction
attempts, and their last turns got 445 output tokens. The fix keeps the estimate as the
floor (it is the only number before the first response) and divides the input budget by
`max(1, actual/estimate)` from the previous request, capped at 4. Scaling the budget rather
than the trigger also shrinks the retention target, so a compaction armed on the real
number does not keep too much and overflow again. The factor only ever tightens. Two
details from the PR matter as much as the idea: the actual count was dropped by a layer
that rebuilt the context field by field, so the first "validation" run armed on the
estimate alone and was reported as proof; and the follow-up gap is that an agentic
summarizer that returns nothing should fall back to mechanical truncation, not retry
every turn.

Measured in inber today (read, not run): every prune gate reads an estimate only.
`engine/lifecycle.go:182` (emergency flush at `TokenBudget*2`) and
`conversation/manage.go:221-226` (`ShouldPrune`'s token branch) both price the message list
with `conversation.EstimateTokens`, which is marshalled JSON through memory-store's
`(len+2)/3` (`memory-store/tokens.go:14`). The previous call's real counts are already in
hand — `agent/agent_run.go:270` records `InputTokens`, `CacheReadInputTokens` and
`CacheCreationInputTokens` per call — and no gate consults them. JSON escaping probably
makes the estimate run *high* on ordinary prose, which is why this has not bitten; it runs
low on exactly cline's dense cases. Not filed as a todo: the gap is already the subject of
open todos `939d5fdc` (no gate can price a whole request) and `0db2e05c` (short heavy
conversations are never pruned), and nobody has measured an inber session that hit the
window under the estimate. Note the trap that `f2282060` already records: Anthropic's
`input_tokens` excludes cache reads, so "actual" has to be the sum of all three fields.

- **What inber should consider:** when `939d5fdc`'s step 2 is decided, feed the gates
  `input + cache_read + cache_creation` from the last call as a tightening factor over the
  estimate, the way #14195 does — and test that the number survives every layer between
  `agent_run.go` and `lifecycle.go`, since that hop is where cline's first attempt lost it.

Screened, carrying nothing new for inber: goose [#12062](https://github.com/block/goose/pull/12062)
(subagent system prompt made byte-stable by moving the session id to the first user
message and sorting tool names out of a `HashMap`) — inber's tool list comes from the
`AgentConfig.Tools` slice in order (`engine/build_tools.go:27`) and `BuildSystemPrompt`
(`engine/turn_prompt.go:83`) renders no session id, so neither cause exists here. codex
#46075 (children take the step's captured model, not the turn's initial one), #46072 (file
images counted in context budgets — inber sends no image blocks), #46044, #46042; goose
#12070 (recipe settings outrank env vars for subagent model), #12094.

## Harness-watch — 2026-12-09 (#15340, #16006, #15551): a cache breakpoint that stands still through a tool loop, and a summarizer shown empty results

[`c4488b45`](https://github.com/cline/cline/commit/c4488b45) ([#15340](https://github.com/cline/cline/pull/15340))
and [`75adcab4`](https://github.com/cline/cline/commit/75adcab4) ([#16006](https://github.com/cline/cline/pull/16006)).
cline's one explicit message breakpoint sat on the last user message. In its message format a
tool result is not a user message, so through a tool loop the breakpoint stayed on the first
prompt, and each round's calls and results were sent again at the full input rate. The PR
measured it on the direct Anthropic route: 3,359 tokens read from cache and none written on
each of three tool rounds. After the fix the reads went 3,361, 6,548, 9,736, with about 3,188
written each round. The request-level `cache_control` field, which asks the API to put a
breakpoint on the last block it can cache and to move it forward on every request, had been
set all along under a key the SDK layer dropped; the fix is the right key. On Bedrock the
checkpoint now counts a tool result as a user message.

inber has the same standing breakpoint by a different cause. It is open todo `a5b91a47`, read
again today and still true: the turn anchor is set once when a turn starts
(`agent/agent.go:522`) and the same index is marked on every call of the loop
(`agent/agent_run.go:143`, `:224`), so a turn of many tool calls pays the full rate on each
call for everything after the anchor. The pinned SDK has the request-level field
(`MessageNewParams.CacheControl`, anthropic-sdk-go v1.35.0) and inber does not set it. Setting
it is not free. By Anthropic's caching reference the automatic breakpoint takes one of the
four a request may carry, and a request that already marks four is refused (read, not
measured). inber marks the tools, the system prompt and the turn anchor, and the frozen
boundary when a session has one (`agent/agent_run.go:36-39`, `engine/turn_prompt.go:219`,
`agent/agent.go:691-716`), so a session with a frozen zone already sends four.

[`6e5075d5`](https://github.com/cline/cline/commit/6e5075d5) ([#15551](https://github.com/cline/cline/pull/15551)).
cline's compaction summarizer was shown an empty result for every command run and every file
read. Those results were lists of objects with no `type` field, and the renderer turned each
into `""`. It now writes such an item as JSON, cut to the same limit as text.

inber's summarizer has the same blank in a narrower case. It renders a tool result from its
text blocks alone, cut to 200 characters (`conversation/message_utils.go:221-234`). Run today
in a throwaway test: a result holding an image and no text reached the summarizer as
`[tool_result: ]`, after a call shown as `[tool_use: generate_image]`. Open todo `a0eee4e7`
names this function and asks what the summarizer should be shown of a call and of a result, so
this is one more case for it and not a new todo.

- **What inber should consider:** when `a5b91a47` is fixed, use cline's table as the test:
  three tool rounds in one turn, and `cache_read_input_tokens` must grow on each. The fix has
  to choose between moving the anchor to the newest message on every call and setting the
  request-level field in place of the anchor; adding the field on top of four marks is a
  refused request. When `a0eee4e7` is fixed, a result with no text should get a line saying
  what it held.

## Harness-watch — 2026-12-13 (#16094): a thinking setting that outlives the model it was set for

[#16094](https://github.com/cline/cline/pull/16094): while a reasoning model was selected, the
desktop composer put a thinking level in the session config. Switching to a model with no
reasoning support left it there, the picker for it was disabled, and Ollama refused every
request until a reload. The composer now clears the level when the selected model reports no
reasoning support, and restores it on the way back.

inber has the same shape. The budget belongs to the engine, not to the model
(`engine/engine.go:360-362`), and the Anthropic builder sends `{type: "enabled",
budget_tokens}` to whatever model the turn runs on (`agent/agent_run.go:92-98`). Anthropic's
reference lists that form as a 400 on Opus 4.7 and every Claude 5 model (read there, not
measured). The 2026-12-10 entry in `opencode.md` found the one budgeted agent on Sonnet 4.6,
which accepts it. The new question is whether a model switch can move that agent's budget
somewhere else without anyone editing the config. On the SQLite model-store path it can:
`selectModel` fails over once a model's last success is 30 minutes old (model-store
`health.go:24-26`, todo `905a5e68`), and where it lands depends on which health rows exist. The
running inber-server reads model-store through llm-bridge-server, where `GetHealth` reports
every model as never tried (`internal/modelstoreaccess/modelstoreaccess.go:163-165`), so it
never fails over and the budget stays on Sonnet 4.6. Added to open todo `c0947fcd`.

- **What inber should consider:** when `c0947fcd` decides where a model's thinking mode is
  recorded, the check belongs at request build, against the model the turn actually runs on
  after failover. Checking only at config time is cline's bug. No new todo.
