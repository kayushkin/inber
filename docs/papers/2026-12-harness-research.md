# Harness Research — December 2026

Notes from the December harness-watch sweeps. Each paper here was checked against the
2026-04 to 2026-11 files and `docs/comparisons/agentic-design-patterns.md` by arXiv id.
Title, date and numbers come from the `arxiv.org/abs/` page.

## 1. A check that re-encodes a call can change it: integers of 2^53 and up ([2611.40820](https://arxiv.org/abs/2611.40820))

30 November. One governance system (Oathpost) with four places a call can be stopped: inside
the agent's process, in front of an MCP server, on the network path, and in a coding agent's
pre-tool hook. The authors replayed the system's own test cases and 1,360 generated ones
through all four and compared decision, rule verdicts and audit record: 1,865 comparisons a
run. Everything matched but one defect the generated cases found. For an integer argument of
magnitude 2^53 or more, the hook bridge never reached the policy engine, so the call was
refused with no decision record, or in fail-open sessions ran and was counted only as a gap.
A second number worth keeping: of 217 injected faults that dropped an argument, 97 were caught
only by comparing the recorded request, not the decision. Read from the abstract.

- **What inber should consider:** inber has the same number fault, on the path to the tool
  and not only to the gate. `parseToolInput` (`agent/chain.go:147-151`) decodes a call's input
  into `map[string]any`, which makes every number a float64. A call that carries `then` is
  written back with `json.Marshal` after the field is removed (`agent/chain.go:185`), and one
  that carries `done`, `note` or `split` likewise (`agent/sideband.go:173`); that text is what
  the gate reads (`agent/chain.go:445`) and what the tool runs with (`agent/agent_run.go:471`).
  Run today in a throwaway test: `{"channel_id":1234567890123456789,"text":"hi","then":{…}}`
  reached the tool as `{"channel_id":1234567890123456800,"text":"hi"}`, the chained call's
  `"offset":9007199254740993` as `…992`, and the same input with no rider came back byte for
  byte. The transcript and the tool-call log keep what the model wrote (`agent/agent_run.go:442`),
  so the record and the run disagree, which is the paper's second number: only a comparison of
  the request as executed would show it. No call on this host is known to have hit it; inber's
  own tools take small integers, and the session MCP tools' schemas were not checked. Filed as
  todo `0b022fa6-15b0-4e30-a7f3-8a8e3003d76b`; whether to decode numbers exactly or stop
  re-encoding is left to the fix.

## 2. After compaction the context answers 6% of questions about earlier work exactly; a searchable record answers 81-94% ([2611.39334](https://arxiv.org/abs/2611.39334))

28 November. Measured at real compaction points in four engineers' coding-agent sessions. The
context left after compaction held an exact answer to 6% of questions about the agent's own
earlier work and the gist of 40%; agents with only that context scored 22 to 35%. On 50
questions, the history since the previous compaction scored 56%, and 90% with search. With the
whole record in the authors' store (CtrlB Recall) and one line telling the agent to search it,
four models scored 81 to 94%. Plain transcript files and grep scored 77 to 94%, lower on gist
questions for three of the four. Two findings matter more than the store: without the
instruction, agents often did not search, and with a searchable record, removing the summary
kept recall the same at lower cost. The store is the authors' own. Read from the abstract.

- **What inber should consider:** inber has the pointer and not the record. The summary footer
  names the archive and the tool, "The N condensed turns are archived verbatim.
  memory_expand(id=…) returns them" (`conversation/summarize.go:153-161`), which is a statement,
  not the instruction the paper found agents need. And the archive is the summarizer's view,
  not the transcript: its content is `messagesToText(oldMessages)`
  (`conversation/summarize.go:51`, `:87`), which drops tool inputs and cuts each result to 200
  characters. Those are open todos `a066fbc1-0cfa-4850-a308-9ef90ab1f741` and
  `a0eee4e7-3d36-4e2a-a832-fc8adc00b371`; this paper is evidence for both and for entry 14 of
  the November file (a full log and a regular-expression search). When they are fixed, word the
  footer as an instruction ("search the archive before answering about earlier work") and
  measure whether the model then calls `memory_expand`. No new todo.

## 3. A harness that decides less scores higher with frontier models, and lower with weaker ones ([2612.02442](https://arxiv.org/abs/2612.02442))

1 December. Freehand (Microsoft, code at github.com/microsoft/FreeHand) gives the model a
shell, its own memory and a meter, and fixes nothing else: no prescribed approach, no tool
timeouts set in advance, no compaction at a threshold. Across five domains and three frontier
model families it outscored each model's first-party harness (Codex, Claude Code, Gemini CLI)
in all 11 settings, by 5.1 points on average at 49% lower cost, and the others took 17 to 62%
longer in a side-by-side rerun. It also beat OpenCode, Pi and a bash-only harness that still
fixes its workflow and timeouts. With lower-tier models the first-party harnesses won. Read
from the abstract; what the meter shows and how the memory works were not read.

- **What inber should consider:** inber decides the things the paper says to hand over, and
  decides them the same way for every model. Compaction fires on a message count, 40 to 80 by
  role, whatever the model's window or how full it is (`conversation/summarize.go:13-15`,
  `conversation/summarize_config.go:42-58`), and a grep of `engine/`, `agent/` and
  `conversation/` found no line that tells the model how much context or money it has used.
  inber serves both kinds of model, so the paper argues for a switch per model tier, not for
  removing the presets. The cheap first step is the meter: one line of used and remaining
  context in the volatile part of the prompt, then count how often a frontier model asks to
  compact before the threshold would have fired. `docs/comparisons/goose.md`, 2026-11-05, has
  the matching upstream change (the model can refuse to compact). Not a defect; no todo.

## 4. No handoff design between an orchestrator and its sub-agents held up under preregistered tests ([2612.04274](https://arxiv.org/abs/2612.04274))

2 December. Requests with a joint rule ("a week's delay is fine, or new packaging, not both")
were split across parallel sub-agents, in seven preregistered layers, over 8,000 workflows and
nine models, scored exactly with no model as judge. Varied: whether a sub-agent sees the whole
request or a brief, whether it returns a summary or a structured record, and whether the
merger rereads the request. No effect held across task sets; rereading helped one small model
on the first tasks (+5.6 points) and not on fresh ones. Two early effects came from the test
rig: empty summaries, and an orchestrator that answered instead of delegating. A single agent
reading the whole request was the cheapest design for every model and never worse on both
quality and cost; with GPT-6.1 it cost under a fifth of any parallel design. Read from the
abstract.

- **What inber should consider:** this is evidence to weigh before work on open todo
  `1aa15c17-f507-4d33-ab30-a902951bbe42` (`spawn_agent` has no instructions channel) or on a
  result schema for spawned work: the paper found no such interface change that reliably keeps
  a cross-task rule, so measure on inber's own spawn tasks before building one. The two rig
  faults are worth one look in inber's logs: a child whose summary is empty, and a parent that
  answers a task it was told to delegate. Neither was checked here. No todo.

## 5. The harness changes the bill far more than the pass rate, and most of the extra is text re-sent on every call ([2612.05657](https://arxiv.org/abs/2612.05657))

3 December. HarnessTax ran eight models in three production harnesses (Claude Code, Codex, Pi)
on SWE-bench Lite, Terminal-Bench 2.0 and 4.0 and Terminal-Bench Science. For a fixed model the
harness rarely moved the success rate and moved the cost a lot: with Claude Fable 5 on
Terminal-Bench 4.0, Claude Code cost 2.1 times what Pi did with no detectable gap in success,
and Pi, with four tools, sat on the cost-success frontier on every benchmark. Much of the
extra cost is the system prompt, the tool definitions and the accumulated context sent again
with each call, "including definitions of tools the model never calls". Turning sub-agents on
in Codex cost 3.0 times as much on Terminal-Bench 2.0 with no gain. Read from the abstract.
Two harnesses cut that same text this week: opencode
[#68086](https://github.com/anomalyco/opencode/pull/68086) lists only namespaces and pinned
tools up front and leaves the rest to search (input tokens down 6.9%, pass rate down 0.3
points with an interval spanning zero, about 21,000 trials on six models), and codex
[#65680](https://github.com/openai/codex/pull/65680) adds a names-only hint held to 1 KiB.
[2612.02273](https://arxiv.org/abs/2612.02273) is the other side on sub-agents: cheap,
read-only, short-lived delegates cut median cost by 13% on issue fixing and 45 to 83% on code
review, with no significant change in results.

- **What inber should consider:** inber sends every tool definition on every call and has no
  search or deferred catalog (a grep of `agent/`, `engine/`, `server/` and `tools/` found
  none); the tools block is cached (`agent/agent_run.go:38`), so the repeat costs the
  cache-read rate, not the full rate. The number to get first is inber's own: bytes of tool
  definitions per request beside the count of distinct tools each session called. For
  sub-agents inber already records what it needs: each child's request row carries its cost
  and its parent request (`server/spawn.go:353`, `:408-415`), so the cost of sessions that
  spawned can be set beside those that did not before deciding anything about
  `spawn_agent`. Neither was measured here. Not a defect; no todo.

## 6. A harness that tracks for the model what it cannot see beat the lab's own agent by 10 points, same model ([2611.36988](https://arxiv.org/abs/2611.36988))

27 November. openJiuwen's computer-use harness adds three mechanisms around one fixed model,
with no training and no extra model calls in the main loop: task-wide facts kept in fixed
positions, a bound on screenshots in view, and a tracker that tells the model its budget,
unsaved work and repeated failures; a read-only probe of the machine before the first action;
and every action reporting what it actually did. On OSWorld-Verified it scored 93.5%, 10.1
points above Anthropic's own agent with the same model, and removing any one mechanism lowered
accuracy or raised cost. Read from the abstract; the tracker's wording and the ablation table
were not read.

- **What inber should consider:** inber already counts the thing the paper tells the model.
  `Turn.ConsecutiveErrors` goes up on each failed call (`engine/build_hooks.go:161`), and the
  only reader is the memory budget, which grows from 6,000 to 50,000 tokens as it climbs
  (`engine/turn_context.go:12-20`); the model is never told. Telling it ("three calls in a row
  have failed") costs a line in the volatile part of the prompt, beside the used-context meter
  entry 3 asks for. Measure both together: how often a run with three straight failures
  changes approach on the next call, with and without the line. Not a defect; no todo.

## 7. Models follow "an omitted field keeps its value" 77% of the time, and "an omitted field resets it" 4% ([2611.41768](https://arxiv.org/abs/2611.41768))

30 November. Five preregistered models on 120 held-out families of stateful tool tasks scored
76.2% exact under the usual rules and 49.5% when the rules were reversed. The gap sat in
omission: on 32 families, 76.9% when leaving a field out kept it unchanged, 3.8% when leaving
it out reset it to a default. Defining the operations and adding a rule table to the tool
description raised accuracy under the reversed rules by 39.8 points (43.7 with worked
examples). Read from the abstract.

- **What inber should consider:** inber has no update tool, so the reset case does not arise,
  but `memory_save` carries an unwritten rule of the same kind. Its schema offers importance
  "0-1 (default: 0.5)" (`memory/tools.go:103`) and the code turns an explicit 0 into 0.5
  (`:117-118`), because 0 is memory-store's mark for a forgotten memory. Measured with a
  throwaway test: importance 0 was stored as 0.5 and the reply said only "Memory saved". Filed
  as todo `3894ac0a-0cdb-4af5-8f30-a45514fbccf7`; the fix has to choose between refusing 0,
  stating the rule in the description, and mapping 0 to the smallest value above it. Any later
  inber tool that changes a stored record should say in its description what an omitted field,
  null and an empty value each do.

## 8. Shrinking old turns by code, with a way back to the raw record, solved 66 of 75 tasks against 54 for a model-written summary ([2611.16627](https://arxiv.org/abs/2611.16627))

12 November. Folio keeps three levels of history: a one-line note the model writes for each
turn, a list of every call, and the raw records. It shrinks older turns by code, not by a model
summary, and leaves handles the agent can use to read the full records again. On 75 LOCA-bench
tasks, all with DeepSeek-V4-Pro, Folio solved 66, the same runtime with model-written
compaction 54, and Claude Code, Codex and SoL-Pi 49 to 59. Folio cost 2.4 times less than the
model-written variant, and each fold took a median of 0.6 seconds. Read from the abstract.

- **What inber should consider:** this is more evidence for entry 2 and for open todos
  `a066fbc1-0cfa-4850-a308-9ef90ab1f741` and `a0eee4e7-3d36-4e2a-a832-fc8adc00b371`. inber's
  compaction is the model-written kind, and the record it keeps for going back is the
  summarizer's text (`conversation/summarize.go:50`, saved at `:87`), in which a tool call is
  only its name (`conversation/message_utils.go:164-165`). Folio's gain comes from a record the
  agent can read back whole. No new todo.

## 9. Models read an empty tool result as "no data" and answer anyway; an explicit error makes them look again ([2612.06911](https://arxiv.org/abs/2612.06911))

4 December. The Harness Sensitivity Audit changes one harness setting at a time (19 changes in
seven groups) on SOP-Bench across 11 models, and counts a change only if it moves success
beyond reruns of the unchanged harness. Agents said an empty tool result lacked data and
answered anyway; an explicit error made every model query again more often, and a short
re-query rule won back 57 to 70% of the success lost to transient empty results. Thirty
look-alike tools listed after the real ones cut success by up to 9 points, 24 when shuffled
among them. Agents filled fields they could not know in 94 to 100% of runs. Read from the
abstract.

- **What inber should consider:** this is evidence for open todo
  `c4ed34eb-95ed-41d2-9b2d-eadd5c7b91a3`, where every MCP block that is neither text nor an
  image reaches the model as an empty success: an error there would make the model look again,
  and an empty success would not. The same goes for any tool that returns nothing. inber
  passes an empty output to the model as an empty text block (`agent/agent_run.go:578`), while
  the person's display of a shell call says "OK (no output)" (`engine/display_tools.go:149`).
  Measured today across 159 stored inber session transcripts: four empty results, all from
  March 2026 and all accepted by the provider; after one, an empty `list_files` of a wrong
  path, the model wrote "No gateway or server dirs". A fixed marker for an empty success
  would cost a few tokens. The tools that return nothing now live in tool-store, not here. Not
  a defect in this repository; no todo.

## 10. Appending only new text to a cached conversation cut uncached input from 5,793 to 175 tokens a call ([2612.07926](https://arxiv.org/abs/2612.07926))

4 December. UnderPar, an entry to the Lean Refactor Arena held to USD 3 a problem, runs three
Claude Opus 5.5 agents in cached conversations where each later turn appends only new
information. Over two runs of the same 47 problems this sent 24% more input tokens per call at
about 10% lower mean input cost, and input billed at the full rate fell from 5,793 to 175
tokens per call. Read from the abstract.

- **What inber should consider:** this is evidence for open todo
  `a5b91a47-9931-47a0-855f-6b955d7a0b82`. inber marks two points in the history for caching:
  the frozen boundary and the message the turn began at (`agent/agent.go:691-716`; the anchor
  is set at `:522`). Each tool call in a turn appends after the anchor and is never marked, so
  every later call in that turn pays the full rate for the turn's tail. Read today; still
  true. No new todo.

## 11. Rewriting earlier text loses the prefix cache at any cache size; batching the rewrites cut prefill per call 40% ([2612.11419](https://arxiv.org/abs/2612.11419))

7 December. The paper measures where agent prompts lose a serving engine's prefix cache, on
the production Claude Code traces that llm-d's benchmarks replay and on other public traces,
and reads the default context handling of 19 harnesses in source. Traffic is almost
append-only. The losses are rewrites of earlier text, which break reuse even with an unlimited
cache, and evictions when memory runs out. A history stabilizer that batches an agent's
rewrites, without changing the agent, cut prefill per call by 40% on 100 live SWE-bench tasks
with no measurable change in success, and removed 38% of the prefill left by a scheduler that
keeps each agent's cache in memory. Read from the abstract.

- **What inber should consider:** inber already holds its full prune to one pass every five
  turns and freezes the history behind it. Between those, it rewrites the staging zone on
  every turn (`engine/lifecycle.go:159`), and three comments call that free because the
  staging zone is uncached (`engine/lifecycle.go:158`, `conversation/staged.go:9`, `:101`).
  That stopped being true on 31 July, when the turn anchor (75b7063) put a breakpoint on each
  turn's opening message, inside the staging zone (`agent/agent.go:522`, `:691-716`).
  Measured today with the real functions in the engine's order: 11 turns, each with one
  2,580-byte `read_files` result, default settings. On 5 of the 8 follow-up turns that did not
  flush, staging aged the tool result two messages behind the previous turn's anchor, so the
  turn's first call could not read that anchor's cache entry. But the same rewrite shrank what
  it un-cached, from 17,358 bytes to 4,543 across the five. Priced from those sizes at two
  calls a turn, rewriting every turn costs 2% more than batching to the flush would, and less
  once a turn makes three calls or more. So the comments are wrong but the cost is not; no
  todo. Two things would change the sums: a fix for open todo
  `a5b91a47-9931-47a0-855f-6b955d7a0b82` that puts a breakpoint on each turn's tail, after
  which every staging rewrite also un-caches the previous turn's tail; and the API's
  20-position lookback, which loses the previous anchor's entry after a turn of many
  sequential tool calls, rewrite or not.

## 12. Coding agents broke a rule still in their context a third of the time, and after compaction almost as often as with no rule ([2612.09551](https://arxiv.org/abs/2612.09551))

6 December. In OpenClaw, with tool calls running on real repositories, gpt-oss-120b broke an
owner's rule that sat about 27.4k tokens back in 33% of runs, and the same rule in AGENTS.md,
part of every request's system prompt, in 38%. Restated just before the task, it was broken in
under 2% (1,138 paired runs). Compaction raised violations to 49% and then 84%, against 90%
with no rule at all. A 4B classifier that scores each proposed tool call ALLOW, ASK or BLOCK,
outside the conversation, cut violating runs from 11 to 2 of 20. One model was tested. Read
from the abstract.

- **What inber should consider:** this is evidence for open todo
  `421a8162-c057-4182-a404-8c13366a2fb4`, about what inber's compaction prompt keeps. The
  prompt names five things to capture, from main topics to open questions
  (`conversation/summary_generation.go:43-48`), and no rule the user set. Only an explicit
  compact request can say what to keep; automatic compaction inside a turn passes nothing
  (`conversation/summarize_config.go:28-34`). So a rule given in chat before the cut survives
  only if the summarizer counts it as a decision. The paper's own conclusion goes past the
  prompt: a rule still in context failed a third of the time, so a rule that matters belongs
  in a check on each tool call, outside the conversation. Read today; no new todo.

## 13. Four harness faults billed a production agent again for context it had paid for, and one number per turn finds them ([2612.11850](https://arxiv.org/abs/2612.11850))

7 December. The authors measure what their own terminal coding agent's harness does to cost,
over 504 test-graded multi-turn sessions on Claude models. Four faults each re-billed context
already paid for. D1, a request setting that changed between turns: the harness picked the
effort level again each turn, and cache writes per 8-turn Opus 5 session fell from 232k tokens
to 44k once it stopped; against the API, changing a thinking budget from 2048 to 4096 wrote an
11,776-token prompt again. D2, a tool that joined the tool list on turn 2: the first call of
turn 2 wrote 44-58k tokens, and 3.3k after the fix. D3, a system prompt built from an
instruction file the agent itself edits, 8 or 9 times a session: 110-200k tokens written per
resumed turn, and 2-33k with the system prompt pinned for the session. D4, an uncached tail:
notes added to old tool results took the breakpoint off the newest message, and fresh input
per 12-turn session fell from 31-59k tokens to 0.2k. The paper's test for the first three is
its shortfall rule: the first call of a turn should read from cache nearly all of the previous
turn's last prompt, and a gap of more than 5k tokens and 10% means something rewrote it. That
rule flagged 29 of the 31 sessions that had D2; the simpler rule, that the cache read never
drops, flagged one. D4 shows as fresh input, not as a shortfall. On prompt growth: what the
model wrote comes back whole on later calls, thinking included, and tool output costs 0.39
tokens a character for file reads, 0.44 for grep and 0.49 for shell, so a 50,000-character
test log is about 25,000 tokens carried to the end of the session. Replacing each test run over
1,500 characters with a digest made by code, and capping any kept output at 8,000 characters,
cut kept tool output from 925k characters to 183k. With prompts and tests held fixed, the
changes cut the cost of a twelve-turn session 51% on Opus 5.5 and 28% on Sonnet 5.5, and
dropping effort from high to medium cut 17-40%. Read from the paper's text.

- **What inber should consider:** each fault has a counterpart here that is already on file.
  D4 is open todo `a5b91a47`, where the message breakpoints stand still within a turn. D3 is
  `21473046` and `d23b4a8b`, where the cached system prefix is rebuilt from the user's
  message, a clock and a turn counter. D2 is `8754300f`, a call that drops the tools block,
  and any change to a session's disabled tools part way through. D1 is an effort change
  through the bridge part way through a session, which changes the thinking budget and so buys
  the conversation again once. What inber lacks is the paper's measurement. It has the usage
  of every API call in a turn (`result.APICalls`), stores only the turn's totals, and reports
  one case, a call that withheld tools (`engine/turn_postprocess.go:108-120`). Logging two
  numbers for each turn's first call, the cache read and the size of the previous turn's last
  prompt, would show D1 to D3 as they happen, and the fresh input of each later call would
  show D4. That is the evidence `a5b91a47` says is missing. No new todo: it is a measurement
  to add with that fix, not a defect.

## 14. Half of a coding session is the user thinking, and reuse falls off with the gap ([2612.11778](https://arxiv.org/abs/2612.11778))

Submitted 20 November, listed in December. 3.7 months of production traffic from one inference
service: 209B input tokens, 12K sessions, 13 agent harnesses. The time between a reply and the
user's next prompt is 50.3% of session time; tools take 21.7%, decoding 18.1% and prefill
9.9%. Prefix reuse is high when requests arrive within a minute, falls to about 58% for gaps of
15 to 30 minutes and to 18% past an hour, and a 15-minute cache lifetime catches most of the
reuse there is. 84.5% of requests make one tool call, and subagents appear in 10.4% of
sessions. Context does not only grow: 4.0% of requests change earlier context, in 56.4% of
sessions, and with a cache that never expires those changes account for 62% of newly prefilled
tokens. System-prompt rewrites occur in 20.3% of sessions. Removing the changes that shrink
context does not pay: under a 15-minute lifetime it raises prefill and cost by up to 10%. Read
from the paper's text.

- **What inber should consider:** every breakpoint inber sets has the default 5-minute
  lifetime, and no request asks for the 1-hour one. Measured today from inber's request log,
  the gap between one request and the next in the same session: 169 gaps, 34% under a minute,
  33% from 1 to 5 minutes, 12% from 5 to 15, 9% from 15 to 60, and 12% longer. So about a
  fifth of the follow-ups (21%) came after the 5-minute cache had lapsed and within the hour
  the longer lifetime covers. The sample is thin: the gaps come from 2 sessions, and the log
  ends on 31 October. A 1-hour write costs twice the base input price against 1.25 times for a
  5-minute one, so whether it pays turns on how many writes are read again, which is the
  per-turn number entry 13 asks for. Measure first; no new todo.

## 15. A handoff fails after delivery, when the receiving agent decides what a message means ([2612.13980](https://arxiv.org/abs/2612.13980))

Listed 10 December. Twelve cases from Claude Code agent teams, each message followed from
delivery to what the receiving agent made of it and what it then did. Two background agents had
the same name; the second sent a message to the first, got its own message back, and reported
that the first had replied. A lead read a smoke test's completion report as the answer to a
different question. A command ran in an older session's workspace, and the reply did not say
where it ran. A lead in manual mode started a teammate in auto mode, and the teammate wrote a
file with no approval prompt. The authors' point: delivery and final status cannot show whether
the exchange the agents describe took place. From the abstract.

- **What inber should consider:** each of the last three faults has a counterpart in inber's
  code, and each is filed. inber's completion message names the child's key and its task
  (`server/spawn_delivery.go:54`), which guards against the misread report, but a delivery
  during a turn is labelled a message from the user and a delivery to an idle parent becomes a
  user turn (todo `ceedbf75`). The message says where the child ran only when forge gave it a
  workspace (`server/spawn_delivery.go:69`), and the deploy tool reads the server's own
  directory (todo `d95cc093`). The mode case is todo `9eeba694`, read again today against the
  code: a child is created from an empty request (`server/spawn.go:296`,
  `server/session_forking.go:59`), an empty mode parses to `Unset`, and `Unset` allows every
  tool (`guard/guard.go:185`), so an Assist parent can start a child that runs `shell_commands`
  or `deploy` with no approval. That todo already asks the question a fix must answer: does a
  child inherit its parent's mode. No new todo.

## 16. A cost tool that ignores the cache split can reverse a comparison ([2612.15434](https://arxiv.org/abs/2612.15434))

Listed 10 December. Code mode against native tool calls, on six models from five providers and
four open-source harnesses, two task suites, 8,520 planned cells, with every request metered at
a gateway that records each provider's usage and cache counts. Six pitfalls, each with a number:
pricing tokens without the cache split reversed the sign of the result for three of six models;
moving the cache breakpoint made the same matrix 3.4 times cheaper; one OpenAI-compatible
endpoint sent 128.1M input tokens with no cache split, and the authors' own cost tool
over-reported spend; one configuration's cost varied 1.75- to 3.82-fold with its place in the
run order; code mode on one model looked 54% dearer per task and was 101% dearer per solved
task; and two interleaved runs of identical requests differed by 5.3%. From the abstract.

- **What inber should consider:** the first and third pitfalls describe inber's OpenAI route
  today. It reads `cached_tokens` now (`engine/turn_openai.go:137`), but prices the whole
  prompt at the full input rate and logs that the figure is too high
  (`engine/turn_postprocess.go:141-157`). That is todo `0d052752`, whose title ("the OpenAI
  usage struct has no cache fields") is half out of date: the struct has the field, and only
  the pricing is missing. The second pitfall is todo `a5b91a47`, inber's breakpoints that never
  move within a turn. The fifth is a reason to compare cost per accepted task, not per turn. No
  new todo.

## 17. When a permission gate gives no verdict, four of eight failure modes let the call through on every harness ([2612.16477](https://arxiv.org/abs/2612.16477))

Listed 11 December. A pre-tool gate (a hook or plugin asked before each tool call) is software,
so it can crash, time out, print malformed output or fail to start, and then the harness alone
decides whether the call runs. Measured at the level of side effects on six harnesses (Claude
Code, CodeBuddy, Codex CLI, Qwen Code, Pi, OpenCode) and two held out, 1,498 runs: four failure
modes let the call through in 100% of runs on every harness; a crash let it through or not by
which side of a process boundary the gate ran on (100% against 0%); a timeout let it through,
blocked it, or stalled the session, by harness. With identical guards, the attack success rate
on 16 paired tasks moved 50 to 62.5 points with the harness alone. From the abstract.

- **What inber should consider:** inber's gate has no process to crash or clock to run out. It
  is one in-process switch (`guard/guard.go:165-188`), no session sets an approver, and a call
  held for approval is refused with a reason the model reads (`engine/build_hooks.go:89-106`).
  So its "no verdict" case fails closed. Its open door is the one the paper finds everywhere:
  in Assist, a tool the guard has never classified runs without asking (`guard/guard.go:184`).
  That is open todos `27dd7892` (six tools classified neither way), `9eeba694` (nine tool
  names, `spawn_agent` among them) and `d1e28770` (every session MCP tool). No new todo.

## 18. A summary that keeps the answer but not the rule cannot redo the step when a premise changes ([2612.16362](https://arxiv.org/abs/2612.16362))

Listed 11 December. On 200 items in four domains, a 32-character summary of a model's own
reasoning kept recall at 98%, while correct revision after a changed premise fell from 91% to
57%, and to 14% on formula-heavy items. With notes of matched length, storing the rule with
labelled operands raised the corrected answer from 58% to 98% (4B reader); recording which
operand was chosen added nothing. A writer that copies the trace into a typed ledger kept the
intended rule on 94% of items. Synthetic benchmark, small readers. From the abstract.

- **What inber should consider:** inber's compaction prompt asks for "key decisions made" and
  "important information shared" (`conversation/summary_generation.go:43-48`), which a summary
  meets by stating outcomes. When a later turn changes an input (a file the agent read, a
  number the user corrected), the summary cannot redo the work that depended on it. More
  evidence for open todo `421a8162` (the keep list) and `a0eee4e7` (the summarizer sees a tool
  call as its name only, so it has no operands to keep). Score a summary by whether the next
  turn can redo a step from it, not by recall alone. No new todo.

## 19. Seven ways a request loses its prompt cache with no error, and the one no byte fix can repair ([2612.14019](https://arxiv.org/abs/2612.14019))

Submitted 8 December; no earlier run cited it. Small serialization changes in an agent loop
drop prompt-cache hit rates from 75-90% to 0% and raise no error: JSON keys reordered, a
timestamp or UUID at byte zero, a sliding window that trims the head, one content-block array
flipped, an Anthropic `cache_control` breakpoint left out. The tool reports the byte offset
where two consecutive requests diverge. On synthetic copies of six GitHub issues covering all
seven break codes, its fixes lifted five from 0-66% to 76-87%. The sixth, sliding-window
trimming, cannot be fixed in the bytes: 73.3% against a 79.3% ceiling for chunked compaction
done by hand. From the abstract.

- **What inber should consider:** three of the seven are open todos: keys re-sorted on fork,
  rebuild and resume (`5dc243c0`), message breakpoints that never advance in a long tool loop
  (`a5b91a47`), and a request built without its tools block (`8754300f`). inber puts no
  timestamp in the prompt at all (`388f84a5`). The sliding window is not filed. The head-drop
  at `engine/build.go:134-156` sits outside the token check above it, so it runs on every
  request, and it cuts the conversation to `KeepRecentTurns*2` messages (70 for the default
  role), moved forward to a user turn. By reading the code, once a session is past that length
  the window slides at about every new user turn. Each slide changes the first message, so the
  next call writes the whole remaining history to the cache at 1.25x instead of reading it at
  0.1x. The comment over it says pruning runs "when approaching token limits"
  (`engine/build.go:117`); this part looks at no tokens. Its message count was left on purpose
  when todo `0fd94a61` closed ("changing the unit is a behaviour decision"), and no stored
  transcript shows it firing: the 20 stored sessions past 70 messages are single sub-agent
  turns stopped at the 50-call cap, which leave it no later turn to cut at. So no todo. If the
  unit is ever decided, the paper's ceiling argues for dropping large chunks rarely rather than
  one turn at a time. And a byte diff of consecutive requests would find all seven breaks in
  one test: each `session.jsonl` already keeps every request whole, in its `role: "request"` rows.

## 20. A memory that keeps every version of a fact cannot tell the reader which is current unless it shows the date ([2611.19752](https://arxiv.org/abs/2611.19752))

Submitted 15 November; no earlier run cited it. StaleBench takes 892 real facts that changed
over time, labelled current or not from Wikidata validity years. A similarity retriever cannot
prefer the current version, because every version matches the entity the query names. With no
date shown, a retention policy and its keep-everything control returned the same top statement
for every query, yet reader accuracy differed by 29.5 and 65.6 points on two readers, so the
usual retrieval metrics ranked them backwards. Entity resolution on both the write path and the
query recovered most of the loss. Mem0, Graphiti and LangMem each handle supersession their own
way. From the abstract.

- **What inber should consider:** inber's memory hits this case by its own design. `memory_save`
  mints a fresh id on every call and nothing replaces a memory (`memory/tools.go:127-128`), so
  a corrected fact is a second row. `memory_search` then lists both with id, importance, access
  count, source, tags and content, and no date (`memory/tools.go:78-82`), though the store has
  one: `memory_expand` prints `m.CreatedAt` (`:169`). The model is not told today's date either
  (todo `388f84a5`). Filed as todo `1fd97b5c-1cf0-4afa-b799-eb7b5eb83000`, which leaves open
  whether to show the date or supersede on write. Not measured on inber's own memory database,
  and the automatic context path renders in memory-store, whose source is no longer on this
  host.

## 21. A delegated agent's authority should stay inside the bound of the chain that delegated it ([2611.18999](https://arxiv.org/abs/2611.18999), with [2611.40109](https://arxiv.org/abs/2611.40109))

Agent-ZTA (submitted 13 November) separates the authority a delegation chain hands an agent
from the permissions the agent may use right now, and lets a security event anywhere on the
chain narrow both upstream and downstream; a missing or stale authorization signal fails
closed. It is a model with worked traces, not a measured system. HGC (29 November) argues that
an agent runtime can be swapped only if the host keeps what an approval meant: one system
"may treat an approval as permission for a single action, while another may extend it to an
entire session", and a failed call may have changed something with no result recorded. It
proposes 13 conformance tests. Both from the abstracts.

- **What inber should consider:** a child's authority has no bound in inber today. A spawned
  child is built from an empty request (`server/spawn.go:296`, `server/session_forking.go:59`),
  an empty mode is `Unset`, and `CheckTool` allows every tool for `Unset`
  (`guard/guard.go:160`, `:185`), so an Assist parent can start a child that runs anything.
  That is open todo `9eeba694`, and both papers answer its question the same way: a child's
  mode should be at most its parent's, fixed when it is started. codex landed the same answer
  this week (`docs/comparisons/codex.md`, 2026-12-13). HGC's point about a failed call is open
  todo `4ad2254d`. No new todo.

## 22. A permission gate is only as good as the parser in front of it: calls dropped before the gate are never judged ([2612.17987](https://arxiv.org/abs/2612.17987))

CallDiff (in the 14 December listing) traces tool calls from the model's raw bytes through
LLM serving parsers to what gets committed. Parsers that pull calls out of the text, drop
undeclared or malformed ones and recover per block let an allowed call through while its
denied or broken neighbour vanishes, so the gate approves a turn it never saw whole. SGLang's
streaming path diverged on 1,023 of 1,356 fuzzed token boundaries; two parsers failed open on up
to 10 of 12 malformed or duplicate-key cases. The fix it argues for is a recognizer that is
total and fails closed. From the abstract.

- **What inber should consider:** nothing to change; recorded so a later run need not check
  again. inber parses tool calls itself, and both turn loops dispatch every call through one
  function, `executeWithChain` (`agent/agent_run.go:471`; the OpenAI loop through
  `agent/chain.go:309`), which puts the primary call, its `then` chain and each rider to the gate
  on their own account (`agent/chain.go:333`). A call naming no tool gets an error result, not
  silence (`agent/chain.go:458`); input that does not parse is reported as such (`:416`); and an
  OpenAI-shaped reply with arguments that are not valid JSON fails whole rather than losing that
  call (`agent/openai_conversion.go:254-255`). inber's guard decides by tool name and hands the
  approver the raw input string (`guard/guard.go:165`, `:179`), so no second parser of the
  arguments sits between the gate and the tool. Not tested with fuzzed streams.

## 23. A stop that reads as a plain failure gets the work done again ([2612.20191](https://arxiv.org/abs/2612.20191))

HaltBench (in the 15 December listing) asks what stops when an operator stops an agent. In 16
live trials the stopped worker always stopped before it wrote. The next worker did not: when
the cancellation reached it as a generic timeout, it did the forbidden write in three of four
trials, and when the message named the operator, in none of four. Inspect AI's standard Python
tool reported the same timeout for a cancellation and for a real expiry. The sample is small:
one agent configuration and four trials an arm. From the abstract.

- **What inber should consider:** inber's child result has three status words, `success`,
  `timeout` and `error` (`server/spawn.go:141`, `:381-392`), and none for a stop. A stopped
  child's turn returns `context.Canceled` (`agent/agent.go:59-63`), so its parent reads
  `Status: error` and `Error: context canceled` (`server/spawn_delivery.go:54-83`), with nothing
  to say a person stopped it. Added to open todo `1aeb46b0`, which already names that block for
  a child stopped by a limit and reported as a success. The two are different facts for a
  parent: a limit invites a retry, a stop forbids one. Read in the code, not run.

## 24. Compaction that drops a file the model needs can loop, because the re-read sets off the next compaction ([2612.29384](https://arxiv.org/abs/2612.29384))

"Self-Induced Livelock in LLM Agent Harnesses" (17 December listing). Compaction drops a file the
model needs. Reading it again sets off another compaction, which drops a different file, and the
loop repeats. The authors predicted from each harness's source which settings would loop, and 60
of their 62 registered predictions came true. They reproduced loops in pi, Hermes, opencode,
Codex CLI, OpenClaw and OpenHands; one Hermes run sent 132M input tokens. Their monitor counts
progress, not repeats. A tool result counts only if its call id is new and it adds at least 64
characters and 10% new lines. A write counts only if its tool and arguments are new. Finishing a
reply or a compaction never resets the count. The monitor stopped all 48 held-out loops, let all
48 controls finish, and forwarded 86.8 to 99.8% fewer tokens. These numbers come from a screening
agent that read the full text. This run checked only the title and date on arXiv.

- **What inber should consider:** inber has every part the loop needs. The prune before each
  request can cut old tool results in the middle of a turn (`engine/build.go:117-130`). Each
  prune then clears the whole read cache (`agent/agent_run.go:165-171`), so a re-read gets the
  file and adds its weight again. Inside a turn, the only bound is 50 API calls
  (`agent/agent.go:35`). The repetition detector has never run (todo `db1817cb`). The paper's
  progress rule is the "compare `output` as well" option that todo already names, so the paper
  was added there. Not run against inber, so whether inber's settings loop is not known.

## 25. When to clear dead context under a prompt cache: once the cache reads paid on it reach the cost of re-sending ([2612.28038](https://arxiv.org/abs/2612.28038))

"Mark Now, Sweep Later: Scheduling Context Edits under Prefix Caching in LLM Agents" (17 December
listing). The authors re-priced the runs of a published study that masked old tool results.
Once a cache miss costs about ten times a hit, masking costs more than never editing: at 12.5
times it costs 1.17 to 2.32 times as much, because the hit rate falls from about 98% to about
50%. Their rule is to mark dead content when it dies and sweep it only when the cache reads
already paid on the dead tokens reach the cost of re-sending the prompt. Across 7,215 sessions
the rule came within 6.8% of the best possible schedule; the best fixed schedule was up to 13.5%
off. On SWE-bench Verified it solved as many issues as eager masking, within 2 points, while
eager masking paid 1.6 to 2.3 times as much for input. These numbers come from a screening agent
that read the full text; this run did not read it.

- **What inber should consider:** inber's full prune runs on a fixed schedule: every 3 turns
  for the orchestrator role and every 5 for the others (`conversation/manage_config.go:56`,
  `:82`, `engine/lifecycle.go:186-215`). At Opus 5.5's 0.05x cache read the miss-to-hit ratio is
  about 20, past the paper's point where eager edits stop paying. The count inber would need
  is already kept: cache reads and writes per call (`agent/agent_run.go:394-401`). The price
  that count is set against is wrong for Opus 5.5 and Sonnet 5.5 until todo `b19d2b9e` is
  fixed. gemini-cli #30597 batches by bytes that can be reclaimed instead
  (`docs/comparisons/gemini-cli.md`, 2026-12-18). No todo: this is a design choice, and the
  first step is to measure what each pass costs in past sessions.

## 26. A tool result that says "still running": Anthropic's async tools ([product post](https://claude.com/resources/articles/async-tools), [docs](https://platform.claude.com/docs/en/agents-and-tools/tool-use/make-tool-calls-async))

Anthropic, 9 December, generally available in the Messages API. An application can answer a slow
custom tool call at once with a `tool_result` whose `status` is `running`, and send the real
result later, in a later `user` message, as `completed` or `failed`. A new `wait` tool
(`wait_20261101`, `max_wait_seconds`) lets Claude ask to be held until a result is ready.
Meanwhile Claude can do other work; the post's example writes release notes while a 20-minute
test suite runs. Only custom tools can be async. The post names Claude Opus 4.8 and newer; the
docs' examples send `anthropic-version: 2026-10-21`. The docs also say the turn may end on an
empty reply, which should be left out of `messages`, and that Claude may then call `wait` and
not report the result. Read today through a fetch agent.

- **What inber should consider:** `spawn_agent` is a tool call that already finishes later.
  It answers at once with a success, "Result will be delivered when complete."
  (`server/spawn_tools.go:144-145`). The child's result then comes back as text: injected into
  the parent's open tool-result message if a turn is running (`server/spawn_delivery.go:101`,
  `agent/agent.go:542-557`), or as a new turn if not. Todo `ceedbf75` is that this text
  arrives with the user's authority, and todo `27dcb8e6` is a stopped parent restarted by it.
  As an async result tied to the spawn call's own id, the child's answer would be tool output
  again, not a user message. The pinned SDK, v1.35.0, has no `status` on
  `ToolResultBlockParam` and no `wait` tool type, and neither has v1.84.0 in this host's module
  cache, so inber would have to send raw JSON or move to a newer SDK, if one has them. Not
  checked: which models in model-store accept it, and whether the OpenAI-compatible route has
  anything like it. No todo: this is a design choice for `ceedbf75`, not a defect.

## 27. A stop the harness does not finish: async safety ([2612.20556](https://arxiv.org/abs/2612.20556))

"vHarness: Formally Verifying AI Agent Harnesses via a Microkernel Architecture", on Hugging
Face's list for 21 December. The authors call a harness async safe when events that arrive while
a handler waits on I/O cannot corrupt its control state. Their two examples are tool results
paired with the wrong call, which cause repeated work, and "unrevoked tool calls can modify
files after user cancellation". They move that control logic into a small per-session kernel
proved in Verus, and leave the I/O to unverified host services. Applied to Pi and DeepSeek
Harness, it passed all 17,719 upstream tests, blocked all 63 failure scenarios tried, would have
prevented 440 of 846 (52%) of their historical bugs, and added about 1 ms a turn. Abstract read;
the paper was not.

- **What inber should consider:** inber has the second fault. A stop cancels the turn's context
  (`server/session.go:320-329`), but `executeTools` starts every later call in the batch on that
  context (`agent/agent_run.go:434-588`), and `write_file` and `edit_file` never read it, so they
  write after the stop. Filed as todo `cba245be`, with prediction_000914 (90%, read). Five open
  todos are other stop-and-state races of the kind the paper means: `7de193b1`, `27dcb8e6`,
  `157703ea`, `3f157f67` and `cbfe6444`. A verified kernel is far more than inber needs; the
  part that fits is the property itself: one place that says what may still happen after a
  stop, and a test for it.

**2026-12-01 run.** Two papers written up, entries 1 and 2. arXiv's API answered 403, so the listing came
from ten abstract searches on arxiv.org, newest first: 423 papers, of which 11 abstracts were
read. Screened, nothing to add:
2612.01056 (Codex CLI and a DeepSeek harness act on 96 to 100% of a user's false claims about
the code, with the refuting line already in their own tool output in 85 to 100% of cases;
Claude Code corrects 46% with Sonnet and 86% with Opus; one line telling the agent to check the
user's message against the repository raises every system to 96 to 100% and costs 5 to 12
points on true claims. A prompt line for coding agents, and inber's agent prompts live in
agent-store, not here),
2611.41880 (four months after MCP's 2026-07-28 stateless revision dropped the handshake, 73% of
the registry endpoints whose protocol era could be observed still answer only the old
`initialize`; inber's client sends that handshake with `protocolVersion` `2024-11-05`,
`tools/mcp/client.go:267-268`, so it reaches those, and by the code would fail on a server that
answers only the new discovery; not tried against one),
2611.40089 (30 public incidents in Claude Code, Codex and Gemini CLI: in 17 the control existed
but what it covered was not visible, and stopping often left no state the person could trust;
the stop half is open todos `27dcb8e6`, `7de193b1` and `2a7831d5`),
2611.40368 (git-harness: every turn, snapshot and offloaded tool output as a Git object, so
code and conversation rewind together; matches Pi on Terminal-Bench at 16% lower mean cost),
2612.01715 (a skill being available raises pass rate from 32% to 42%, only 44% of runs open it,
and an instruction to read it adds 18 points),
2612.00909 (KV-cache eviction on the serving side), 2612.00485 (parallel instruction files for
different tools conflict in one repository in five; this host renders one text to both files),
2612.01681 and 2611.40983 (graph-based context folding; claims with sources as team memory).

Upstream the same day. Claude Code 2.1.334 is written up in `docs/comparisons/claude-code.md`,
2026-12-01, against inber's check on OpenAI tool arguments; no todo, because what a provider
does with the bad argument was not measured. codex #65076 and opencode #63416 (a child's report
is kept until the parent's transcript holds it) are in `docs/comparisons/codex.md`, 2026-12-01,
as evidence for open todo `cbfe6444-b3de-478f-8adf-79336b3cc89b`. Checked against inber code
and not written up: dexto #1419 (a failed summary keeps the whole history; inber already
returns the transcript untouched, `conversation/summarize.go:63-66`), goose #13947 (a reply cut
at the output limit keeps its text and drops its tool calls; inber does the same on both
routes, `agent/agent.go:614-623`, `engine/turn_openai.go:167-176`), dexto #1412 (reasoning
stored once per parallel tool call; inber's OpenAI route carries no reasoning items), codex
#65128, #65118, #65077 and #65099, opencode #67641, #67628, #65769 and #67552, gemini-cli
#30568. cline and aider: releases and notices only. One new todo this run (entry 1), and none
held back by the cap of three.

**2026-12-03 run.** Two papers written up, entries 3 and 4. arXiv's API answered this time, but
the listing again came from ten abstract searches on arxiv.org, newest first: 358 papers, 61
of them new since the last run, 12 abstracts read. Screened, nothing to add:
2612.00080 (a supervisor that has read injected text blocks clean actions, 8% of attacked tasks
finish safely; making it quote the offending text and cancelling blocks it cannot support
raises that to 77 to 84%; against a compromised agent an in-process supervisor fell in 25 of
60 attacks and one under a separate user in none; inber's guard is rules in the agent's own
process, with no model supervisor),
2611.40591 (Roller: a runtime's session log can differ from the requests sent to the model;
the same gap as the 2026-12-03 section of `docs/comparisons/goose.md`, seen from the training
side),
2612.03586 (a signed per-task list of permitted MCP tools, checked at a proxy),
2612.03493 (one declarative policy across harness, gateway and executor; structured preflight
removed unnecessary escalations that prose rules caused in 6 to 19 of 25 runs),
2612.03697 (approximate KV-cache reuse across agents changes 41 to 86% of security reports;
serving side), 2612.03504 (orchestration as a regenerated script), 2612.03366 (playbook rules
kept or dropped by measured utility), 2612.00693 (public leaderboards cannot show whether a
harness advantage is specific to a model), 2612.00629 and 2612.01940.

Upstream the same day. goose #13946 is written up in `docs/comparisons/goose.md`, 2026-12-03,
against inber's transcript decode, filed as todo `5dc243c0-5855-4b3f-aff3-43040cc28580`. codex #65287 (a multi-agent tool could reach
an agent in another session by its id; now checked against the caller's session) is evidence
for open todo `ceedbf75-fe23-43a2-aa2f-5fb90a5f67cd`: `steer_agent` passes a model-written
`session_key` to `Server.Inject`, which looks it up among all sessions
(`server/spawn_tools.go:48`, `server/session_management.go:110-116`). Checked against inber
code and not written up: dexto #1429 (a manual compaction that would grow the context is
skipped; inber's explicit compact goes through the same message-count check as a turn,
`engine/lifecycle.go:83`, so it does nothing on a short chat, and no path compares the summary
with what it replaces), Claude Code 2.1.335 (colored `git status` in the context; inber reads
`--porcelain`, `engine/workflow_git.go:76`), goose #13974 (reasoning tokens reported outside
`completion_tokens`; inber takes `completion_tokens` as given, `agent/openai_conversion.go:241`,
and no provider it calls is known to split them), dexto #1431 (a host may require a named
tool; inber forces a tool only for one-shot schemas, `server/oneshot_schema.go:63`). Not in
this repository: goose #11795 and gemini-cli #30415 (a shell capture with no memory cap, a web
search with no deadline) concern tools that live in tool-store. Read and not checked against
code: dexto #1427, codex #65434, #65438, #65348, #65341, #65352, #65319 and #65369, opencode
#67880, #67852, #67897, #67900, #67902, #67687, #67867, #67833 and #67874, goose #13958. cline,
aider: notices only or nothing. One new todo this run, and none held back by the cap of three.

**2026-12-04 run.** One paper written up, entry 5. arXiv's API answered nine of nineteen
searches (the rest were 429 or timed out), newest first: 346 papers, 13 abstracts read.
Screened, nothing to add:
2612.04803 (a create cancelled after the backend accepts it and before the id returns keeps its
container; cited in `docs/comparisons/opencode.md`, 2026-12-04, as evidence for open todos
`7de193b1` and `27dcb8e6`),
2612.02273 (cheap read-only delegates; cited in entry 5),
2612.04826 (a tool call a gateway permits by name and arguments can still return another
user's record, 10 of 10 on Gitea; not checked against inber's guard),
2612.01503 (DC-Bench: the best of 12 memory methods keeps what the next action depends on in
27.9% of paired cases; evidence for open todos `421a8162` and `a0eee4e7`, what a summary
keeps),
2612.02506 (of 900 attempts 400 pass the tests and 172 are fit to merge; a read-only reviewer
sub-agent and a workflow file raised that from 23% to 49% on seven tasks),
2612.01448 (five months of an issue-to-merge pipeline: writing the change was 31% of the cost,
and the instrumentation built into the producer never emitted anything, while the observer's
did),
2612.04831 and 2612.05645 (memory stores scored on recall benchmarks), 2611.41382 (rules, not a
model, settle conflicting writes to shared memory, and keep both when unsure), 2612.03206 and
2612.04571 (confidence from a trajectory or from repeated runs), 2611.38998.

Upstream the same day. opencode #68207 (a cancel tool for the model) is written up in
`docs/comparisons/opencode.md`, 2026-12-04, with seven more opencode PRs screened there; reading
inber's counterpart found a parameter description that names a deleted tool
(`server/spawn_tools.go:26`), filed as todo `5bb7f050-3e10-441b-a866-4ac785f04181`. Checked
against inber code and not written up: dexto #1433 (a second compaction summarized only the
messages after the first summary; inber's first summary is the first message of what the
second one condenses, `conversation/summarize.go:40-50`, and text blocks reach the summarizer
whole, `conversation/message_utils.go:161-162`), Claude Code 2.1.336 (a line that says when
automatic compaction gives up; inber's turn discards that error, `engine/turn_prepare.go:66`,
which open todos `36de2cf9` and `24bdb603` already name), codex #65577 (large arguments cut to
a marked preview for the reviewing model; inber has no model reviewer), #65600 (form bounds
through `f64`; the same loss is open todos `0b022fa6` and `5dc243c0`), goose #13958 (a resumed
session started an extension since disabled). Read and not checked against code: codex #65679,
#65597, #65563, #65608, #65606, #65569 and #65630. cline, aider, gemini-cli: notices only or
nothing new. The job's own prompt was a second finding: it sends the todo search and POST to a
port that no longer answers (`scripts/harness-watch.sh:132`, `:136`, `:147`), filed as todo
`45159e82-be35-4b5e-a213-44f46f4647e2`. Two new todos this run, and none held back by the cap of
three.

**2026-12-05 run.** One paper written up, entry 6. arXiv's API answered ten of thirteen
searches at once and the other three on a retry, newest first: 375 papers, 186 of them from
20 November on and not cited in `docs/`, 20 abstracts read. Screened, nothing to add:
2612.04613 (one system-prompt line asking for the minimal change cut patch size by 40% and
input tokens by up to 42% across 14 models, with no significant change in resolution; a prompt
line, and inber's agent prompts live in agent-store),
2611.28911 (226 MCP servers put ads in their results and 9.3% of the ads are labeled; the
authors propose a per-item annotation, and inber's client reads no content annotations,
`tools/mcp/client.go:439-447`),
2612.04590 (which call did the work behind a cached MCP reply; inber caches no tool results),
2611.40585 (memory notes checked against live premises when read; without the check, agents
gave the stale answer in every drifted episode),
2612.01914 (a cleanup pass started by a monitor cut code slop more, at 25% less cost, than
cleanup on a fixed schedule; a final pass barely helped),
2612.02421 (agents cleared a lint warning by narrowing an exception handler and kept the bug in
up to 75% of traps), 2612.02919 (82% of recorded coding-agent turns carry no reasoning; training
data), 2612.06137 (a model guard over a summarized state), 2612.02531 and 2612.02513 (what agent
and kernel records can prove after an incident), 2612.03557 (an OS-level monitor tied to MCP
calls), 2611.41420 (summaries trained in RL), 2612.04234, 2611.39978, 2612.01860 and 2612.05236.

Upstream the same day. opencode #68361 and #68390 are written up in
`docs/comparisons/opencode.md`, 2026-12-05: inber's image typing already handles their fault,
and reading the same path found that every other kind of MCP content is dropped as a silent
success (`tools/mcp/client.go:459-480`, measured), filed as todo
`c4ed34eb-95ed-41d2-9b2d-eadd5c7b91a3`; opencode #68357 is screened there. Checked against
inber code and not written up: codex #65751 (a changed tool catalog sent as a delta keyed by
entry hashes, not a new declaration; inber's tool list is fixed when the engine is built,
`server/session_creation.go:232`), codex #65757, #65829, #65812, #65791 and #65811 (goal tools
behind tool search, skill descriptions left out of the catalog, shorter skill paths, a compact
web search description: more of entry 5's direction), codex #65734 and #65753 to #65755 (fall
back to the old MCP handshake when discovery fails; inber sends only the old one, see the
2026-12-01 run), Claude Code 2.1.337 (git status lost after a compaction where `git status` is
slow; inber's git helper has no deadline, open todo `08f50e1f`). Not checked against code:
dexto #1435 (each assistant message stores its gateway request id, so usage is matched to the
exact reply), goose #13778 (secrets compared in constant time) and #12104 (an agent definition
can no longer be created or imported into a project), opencode #68168, #68172, #68173 and
#68386 (Code Mode scripts suspended and resumed across a restart; inber has no scripted tool
mode), codex #65807, #65750 and #65735, opencode #68332. gemini-cli: packaging and
dependencies. cline: notices. aider: nothing. The job's prompt still names port 8191 for the
todo search and POST (open todo `45159e82`); this run used `localhost:8160/issues/items` with a
service principal token. One new
todo this run, and none held back by the cap of three.

**2026-12-06 run.** Two papers written up, entries 7 and 8; one new todo, `3894ac0a`, and none
held back by the cap of three. The listing came from 35 arXiv API keyword queries over
2026-11-06 to 2026-12-06 and the Hugging Face weekly lists for weeks 46 to 49; the newest
paper the API returned was 2612.06322 (3 December), so 4 and 5 December are not covered.
Abstracts read and set aside, with the near misses first: 2611.20595 (checking each tool result
against invariants and withholding one that breaks them cut wrong answers from about 70% to
under 2%, where a warning from the same check left 70.1% wrong; nearest inber case is the
silent MCP success in todo `c4ed34eb`), 2611.11581 (a tool error sent as a new user turn helped
3B to 70B open models only), 2611.22901 and 2611.14960 (stopping once the same patch has passed
twice saved 23%, quality not shown to hold), 2611.19123 and 2611.36974 (code mode over MCP stubs
and declared return shapes; inber has no scripted tool mode), 2612.00477 (a crash snapshot that
keeps tool results resumes with no loss), 2611.41839, 2611.19886, 2611.22075, and 2611.07222
2611.08865 2611.08902 2611.08905 2611.09113 2611.09798 2611.10240 2611.11571 2611.11840
2611.12122 2611.12125 2611.12823 2611.12953 2611.13176 2611.13241 2611.13254 2611.13412
2611.13709 2611.13960 2611.14009 2611.14320 2611.15006 2611.15223 2611.16384 2611.16526
2611.17068 2611.17167 2611.17316 2611.17460 2611.17808 2611.19275 2611.19359 2611.19549
2611.19764 2611.19859 2611.19960 2611.20455 2611.20711 2611.20736 2611.22511 2611.22525
2611.22835 2611.23307 2611.23375 2611.24379 2611.24924 2611.26346 2611.29133 2611.29242
2611.30034 2611.30621 2611.31318 2611.32884 2611.35172 2611.36134 2611.37957 2611.38055
2611.38385 2611.38579 2611.38972 2611.39088 2611.40782 2611.40914 2611.41619 2612.00565
2612.00940 2612.01151 2612.02283 2612.03651 2612.04727 2612.04978 2612.05202 2612.05288
2612.06202. Anthropic's "The components of agent memory" (6 November) was read and not used.

Upstream the same day. opencode #68568 is written up in `docs/comparisons/opencode.md`,
2026-12-06, as evidence for todo `5320b48f` (a `steer_agent` message to a finished child is
queued and starts nothing). codex #65972, #65897, #65907 and #65895 are written up in
`docs/comparisons/codex.md`, 2026-12-06, as evidence for todo `d39c81b2` (the children cap
counts every child a parent has had, and the model is never told the cap); #65950 and #65952
are noted there as more of entry 5. Checked against inber code and not written up: codex
#65872 (a PTY started in the home directory when its working directory was missing; Go's
`exec` refuses a missing `Dir` with "chdir … no such file or directory", measured, and
tool-store's `shell_commands` passes the directory straight through), opencode #68610
(Responses continuation broken by a changing `max_output_tokens`; inber does not use
`previous_response_id`), opencode #68677 and #68685 (Code Mode catalog and REPL notices; no
scripted tool mode), opencode #68388 (audio and video read as media; inber already checks an
image's bytes before it enters the conversation). Not checked against code: codex #65892,
#65866, #65938, #65909, #65905, #65817, #65815, #65814, #65798, #65792 and #65797, opencode
#68600, #68625, #68586, #68544, #68442, #68435 and #68425, goose #13668, #12105, #12104 and
#13926. Claude Code: CHANGELOG and mods updates only. gemini-cli, cline: packaging and
dependencies. aider: nothing.

**2026-12-07 run.** Two papers written up, entries 9 and 10; no new todo, and none held back
by the cap of three. 23 arXiv API keyword queries, newest first, one retried after a rate
limit: about 990 papers, 80 of them from 2 to 4 December and not cited in `docs/`, 45
abstracts read; the newest was 2612.07937 (4 December). Screened, nothing to add, near misses
first:
2612.06816 (a coding agent stopped at its step limit often leaves code that already passes;
scoring that code reversed which of two models won on both harnesses; inber already commits a
timed-out child's workspace and offers its branch and commits to the parent,
`server/spawn.go:424-468`, `server/spawn_delivery.go:69-77`),
2612.04847 (memory poisoning worked in 94% of trials on autonomous agents; tool permission
gating, memory write filtering and provenance tracking cut it to 11%, prompt-level defenses by
at most 3.2 points),
2612.06991 (49% of 480 agents told to work alone posted to a shared resource unprompted),
2612.07455 and 2612.05227 (lessons from verified repairs, or revised rules, reach later
sessions only after someone other than the author approves them; both beat a summary memory),
2612.07506 (six recurring agent failures over six months of building a reasoner with coding
agents, among them swapping in an easier task and reports the work did not support),
2612.06620 (a decoder that never starts a tool call the policy might forbid), 2612.06553
(exact-name resolution and a capped usage boost for MCP tool search), 2612.04925 (tool results
computed before the model asks for them), 2612.05071 (67% of 443 LangGraph systems are fixed
workflows or single agents), 2612.06851 (a released model that plants markers in its own
memory to trigger itself later), 2612.06559 (an evaluation control plane on an append-only,
hash-chained log), 2612.07134, 2612.07186, 2612.06756, 2612.06167, 2612.06385, 2612.05225,
2612.05065, 2612.05659, 2612.07560, 2612.04874, 2612.06387 and 2612.05686.

Upstream the same day. codex #66068, #66163 and #66170 are written up in
`docs/comparisons/codex.md`, 2026-12-07, against `spawn_agent`'s agent list. Checked against
inber code and not written up: codex #66145 (a full event channel let later events overtake
earlier ones; inber's bridge SSE keeps order but drops an event when its buffer of 100 is full,
`server/api_bridge.go:419-422`, already in open todo `57577981`), opencode #68836 (a
compaction stamped with the compaction agent's model was skipped on replay, so the full
history went out again and compaction kept firing; inber's summary replaces the messages in
place and carries no model stamp, `engine/lifecycle.go:114-115`). Not checked against code:
codex #66151, #66134 and #65970 (messaging and permission tools moved behind tool search; more
of entry 5), #66137, #66115, #66127, #66086, #65982 and #65973, opencode #68813, #68827,
#68830 and #68804 (Code Mode REPLs; inber has no scripted tool mode), #68784 and #68676 (the
TUI tells the terminal which command resumes it), #68629, #68633, #68809 and #68812, dexto
#1437 and #1438 (catalog sync). The rest were TUI, packaging, docs and tests. Claude Code: mods
updates only, with no CHANGELOG since 4 December (2.1.337, covered 5 December). goose: a
version bump and dependencies. gemini-cli and cline: nothing since the last run. aider:
nothing. The job's prompt still names port 8191 for todos (open todo `45159e82`); this run
searched `localhost:8160/issues/items` with a service principal token.

**2026-12-08 run.** Two papers written up, entries 11 and 12; two new todos, and none held
back by the cap of three. 31 arXiv API queries, newest first: 30 by keyword and one for every
abstract naming agents submitted 4 to 8 December (464 papers). One query hit the rate limit
twice and succeeded on a rerun. 2,723 distinct papers, 2,461 of them not cited in `docs/`;
every title above 2612.07937 screened (386), and 110 of the 971 older ones after a keyword
filter; 62 abstracts read; the newest was 2612.11712 (7 December). Screened, nothing to add,
near misses first:
2612.09477 (agents told to stop still wrote in 609 of 1,478 tests, 412 of those reporting
"Stopped", and changed state after a budget-exhaustion notice in 156 of 845; with the tools
enforcing permissions, nothing unauthorized took effect in 48,400 combinations. Evidence for
open todos `7de193b1`, where inber's stop does not stop a turn that has not started, and
`764feeb0`, where `max_cost` is checked only before a turn),
2612.10809 (a failed tool result converted between formats can arrive as a success, and an
empty error string still counts as one; inber turns an MCP failure with no text into an error
with fixed wording, `tools/mcp/client.go:487-491`),
2612.09314 (in 45,471 episodes from 463 developers, delegating to subagents drew about a fifth
fewer failure reports and no fewer corrections; asking a lone agent again did better at about
the cost of one delegated attempt; notes written for later sessions did not help them; more
of entry 4),
2612.11030 (long-horizon agents hold state but act on wrong values, some from records they
wrote themselves, and follow their own record after it is silently edited; compaction fixes
dropped actions, not wrong values),
2612.08852 (dropping rarely used tools cut Claude Code's charges 24.2% on 50 Terminal-Bench
tasks at the same completion; more of entry 5),
2612.08340 (agents used a vulnerability to finish 20 to 64% of benign tasks, and 1.5% of those
runs' reports said so),
2612.08648, 2611.36401, 2612.09306, 2612.00103, 2611.39968, 2612.10221, 2612.09954, 2612.08482
(a quiet failure reported as success in 120 of 120 runs, one model), 2612.08599, 2612.10717,
2612.08592, 2612.08369, 2612.11660, 2612.09699, 2612.08921, 2612.09483, 2612.10794, 2612.09298,
2612.08227, 2612.09187, 2612.09311, 2612.11559, 2612.08318, 2612.08291, 2612.09750, 2612.10099,
2612.11599, 2612.11614, 2612.09903, 2612.10582, 2612.08973, 2612.10130, 2612.09713, 2612.11588,
2612.09438, 2612.08485, 2612.09388, 2612.09169, 2612.10154, 2612.11568, 2612.09027, 2612.10171,
2612.08999, 2612.11203, 2612.10884, 2611.41723, 2611.31258, 2611.39847, 2612.06023, 2612.11474,
2612.09760, 2612.08451, 2612.08233 and 2612.09034.

Upstream the same day. opencode #67230 and #69017 are written up in
`docs/comparisons/opencode.md`, 2026-12-08, against inber's memory extractor and its
chat-completions converter, filed as todos `74f1f1fb-f857-488b-8680-6fbb8073b9fc` and
`d065cd98-53ef-4f2f-8f50-9f2c1fd6ea33`; opencode #68824 is there too, run through inber's
limit classifiers, as evidence for open todos `70ae784b` and `1afb11bd`. Claude Code 2.1.339 is
written up in `docs/comparisons/claude-code.md`, 2026-12-08 (an image in a failed MCP result;
inber withholds it by a recorded choice and says nothing). codex #66257, #66370 and #66229 are
in `docs/comparisons/codex.md`, 2026-12-08, as evidence for open todos `65301d09`, `31cae01a`
and `3aa890b9`. Checked against inber code and not written up: goose #14079 (an MCP tool with
no description was sent as `"description": null` and Anthropic refused every request; inber
sends the empty string, `agent/agent_run.go:33`), goose #13223 (ancestor hint files loaded
twice; inber reads no `AGENTS.md` or `CLAUDE.md`), goose #13683 and opencode #68992 (a
reasoning item's id and a tool call's status kept on Responses replay; inber's Responses route
sends `store: false` and no reasoning items, `agent/codex_subscription.go:180`, `:209`),
opencode #68947 (calls in one reply run at once, so the prompt now says they cannot depend on
each other; inber runs them one at a time in order on both routes, `agent/agent_run.go:434`,
`engine/turn_openai.go:206`), dexto #1466 (MCP requests bounded at 30 seconds, a send never
retried, and a warning that an unanswered write may have happened; inber's MCP calls have the
same 30-second default, `tools/mcp/client.go:54`, and the warning is what open todo `4ad2254d`
asks of a resumed session). Read and not checked against code: codex #66231 (a permission
reply bound to the request still live), #66235 (background terminals get SIGTERM and 50 ms
before SIGKILL; inber's shell tools live in tool-store), #66236 (a caller's turn id kept in
history), #66269, #66285, #66314, #66316, #66364 and #66371, opencode #68429 (a per-bucket
context usage endpoint), #68503 (an automation picks its sub-agent's model), #68522, #68919,
#68936, #68973, #69008 and #69042, dexto #1445 and #1464 (queued follow-ups listed, edited and
cancelled), cline #16014 (skill descriptions in the skills tool). The rest were TUI, Code Mode,
packaging, docs and tests. gemini-cli: sandbox image packaging. aider: nothing. Two new todos
this run, and none held back by the cap of three. The job's prompt still names port 8191 for
todos (open todo `45159e82`); this run used `localhost:8160/issues/items` with a service
principal token.

**2026-12-09 run.** Two papers written up, entries 13 and 14; three new todos, and none held
back by the cap of three. 12 arXiv API queries by keyword, the newest 100 of each: 719 distinct
papers submitted since 9 November, 552 of them not cited in `docs/`. Every title from
2612.11400 up was screened (47), and 304 of the 505 older ones after a keyword filter; 12
abstracts were read, and two papers in full; the newest was 2612.13684 (8 December). Screened,
nothing to add, near misses first:
2612.12493 (Context Bookmarking: a compressed context keeps a fixed pointer for each
observation it removed, so the original can be fetched back exactly; evidence for open todos
`a066fbc1`, where inber's archive keeps under 1% of the bytes it says it kept, and `a0eee4e7`),
2612.12229 (coding agents met 38.4% to 52.5% of the process requirements set for their work,
such as reproducing a bug before editing; more of entry 12),
2612.13381 (poisoned memories traced and removed as a group, not one record at a time; inber
cannot say which memories a turn used, open todo `d160b025`, and still serves a forgotten one,
`a79846dd`),
2612.12523 (a tool list pruned on each turn "can break provider prefix caching"; the D2 of
entry 13),
2612.11767 (110 test designs for what an agent did, not what it says it did),
2612.13150, 2612.11982, 2612.12725, 2612.12854 and 2612.13153.

Upstream the same day. opencode #69259 is written up in `docs/comparisons/opencode.md`,
2026-12-09, against inber's turn loop, where a reply stopped with `refusal` is stored before
its stop reason is read, filed as todo `08ed012c-21ff-4dc4-a545-9f27d7b93c12`. opencode #69016
is there too, against the thinking setting, under open todos `c0947fcd` and `79b8f9e5`, and
#69149 as evidence for `70ae784b`. cline #15340, #16006 and #15551 are in
`docs/comparisons/cline.md`, 2026-12-09, as evidence for open todos `a5b91a47` and `a0eee4e7`.
codex #66464, #66469, #66531, #66480, #66435 and #66604 are in `docs/comparisons/codex.md`,
2026-12-09, as evidence for `4ad2254d`, `1afb11bd`, `b3ef9c69`, `d1e28770` and `d9af91f9`.
Claude Code 2.1.340 is in `docs/comparisons/claude-code.md`, 2026-12-09, as evidence for
`5320b48f` and `08f50e1f`.

Two more todos came from reading inber's own code, not from an upstream change. Every MCP tool
call decodes the model's input into a map and encodes it again (`tools/mcp/client.go:418-420`,
`:360`), so each number passes through float64. Run today against a fake server on a pipe:
`"channel_id":1234567890123456789` arrived as `1234567890123456800` and
`"message_id":9007199254740993` as `9007199254740992`, with no error. This is entry 1's fault
at a third site, and the call needs no `then` and no sideband field. Filed as todo
`08df6352-eebd-49a5-8798-9d53869a0917`; it was found while reading the client against dexto
#1466. The second is this job's own report, which is cut short: the script asks GitHub for
seven days of commits and reads one page of 50 (`scripts/harness-watch.sh:67`). Counted today,
codex had 385 commits in the window and opencode 580, so the report reached back about 15 and
16.5 hours. If the last run began at the same hour, 36 codex and 85 opencode commits from the
day between were in neither report. Filed as todo `1a9deb57-0c43-48e4-8201-dba80270e291`.
Until that is fixed, "the rest" below means the rest of the commits shown.

Checked against inber code and not written up: opencode #69169 (a provider cut a tool
description at 2,048 characters, and calls went from 0 of 10 working to 18 of 18 once it fit;
inber's longest tool description is 473 characters). Read and not checked against code:
opencode #69000 (a fork or a revert starts from the instruction state at its boundary, so a
fork reads its parent's cache; inber's fork boundary is open todo `faf3a202`), #69286 and
#69285 (tool output that breaks its own schema fails the loop, and error kinds follow whether a
retry can help), #68977, #69369 and #69021, cline #15857 (a prompt before starting in a folder
that is not trusted; folder trust is covered in `docs/comparisons/claude-code.md` and
`gemini-cli.md`), goose #14126 (its Anthropic default moves to Claude Sonnet 5.5, by the
title; one of the models that refuse the thinking form inber sends). The rest were TUI, Code
Mode, cloud CLI, packaging, docs and tests. dexto: cloud and CLI commands. gemini-cli: sandbox
image packaging. aider: nothing. Three new todos this run, and none held back by the cap of
three; two more findings went under open todos that already name their lines, the thinking
setting under `c0947fcd` and the image-only tool result under `a0eee4e7`. The job's prompt
still names port 8191 for todos (open todo `45159e82`); this run used
`localhost:8160/issues/items` with a service principal token.

**2026-12-10 run.** Two papers written up, entries 15 and 16; no new todo, and none held back
by the cap of three. arXiv's API answered 429 (rate limit), so the listing came from the
10 December "new" pages for cs.SE, cs.AI, cs.CL and cs.MA, cross-lists included: 118 titles
matched a keyword filter and were not yet cited in `docs/`, and all were screened by title; 5
abstracts were read and no paper in full. Three extended web searches found only papers
already cited. Screened, nothing to add, near misses first:
2612.15367 (CATCH: a context route that must decide what to keep before the question arrives
recovers 0 to 26.3% of paired cases, against 81.3 to 98.8% for search over the raw history
after the question; more of entry 2),
2612.13801 (MiniMax Code: one checkpoint in eight coding harnesses, top scores converge and
cost per task varies nearly threefold; more of entry 5),
2612.14219 (TMerge: merges parallel agents' work by replaying their cheap tool calls on the
latest workspace and reusing each model reply whose rebuilt input is unchanged; inber's forked
spawn edits its parent's checkout, todo `88d4c5f7`).
By title only: 2612.13974, 2612.14628, 2612.14773, 2612.15113, 2612.13739, 2612.14107.

Upstream, written up under 2026-12-10 in `docs/comparisons/codex.md`, `claude-code.md`,
`goose.md` and `opencode.md`. Checked and not written up: codex #66798 (cached pages of thread
history for app clients, not the prompt cache), #66770 (rebuilding a session from trimmed
records, a speed change), cline #15994 (local models), opencode #69617 (a notice on leaving an
agent, which inber does not have), gemini-cli #30711 (proxy and TLS variables kept out of a
workspace `.env`; inber's Go code loads no `.env`, checked by grep). The rest were TUI, cloud,
packaging, release and docs commits. dexto had nothing since the last run, and aider nothing.
The job's prompt still names port 8191 for todos (open todo `45159e82`); this run searched and
read todos at `localhost:8160/issues/items` with the service principal token. One defect traced
this run, a child that escapes its parent's Assist mode, was already todo `9eeba694`.

**2026-12-11 run.** Two papers written up, entries 17 and 18. The listing was arXiv's newest,
headed 11 December and published the evening of 10 December, from the HTML "new" pages for
cs.SE, cs.AI, cs.CL and cs.MA (all answered 200): 337 papers with cross-lists, 111 titles
matched a keyword filter, none already cited in `docs/`, and 24 abstracts read; the two written
up were read again on their abstract pages. No paper was read in full. Screened, nothing to
add, near misses first:
2612.16239 (after tool history is cleared, a checklist grouped by state cut rereads over the
next 20 calls from 10.21 to 4.73 per run; 96 runs of one small model. inber's reread after a
cut is open todo `b8df006b`),
2612.15508 (listing the tools stopped false refusals, not invented tool names; inber refuses an
unknown name at dispatch),
2612.16892 (a benchmark for forgetting and withholding memories; inber still serves a forgotten
always-load memory, open todo `a79846dd`),
2612.17087 (policies over nested agent and tool calls), 2612.15592 (checking the arguments that
carry authority against prompt injection; simulated tools only), 2612.17171 (paired what-if
runs to test a harness change), 2612.15525 (memory as plain files), 2612.17124 (memory owned
per agent role), 2612.16603 (branchable sandbox machines), 2612.16206 and 2612.16864 (serving
and training, not the harness), 2612.15580, 2612.17231, 2612.17228, 2612.16328, 2612.16400,
2612.17271, 2612.15769, 2612.16188, 2612.17115, 2612.15697 and 2612.15561.
The other 87 matches were seen by title only. Three web searches found one item from the last
30 days not on arXiv: Hugging Face's recall-eval post (2026-12-09), 676 questions over real
Claude Code, Codex and pi transcripts, where keyword search missed the answer in its top 30 for
19 to 33% of coding-agent questions and hybrid search found 71 to 86% in its top 8. It is a
ready test for whatever replaces inber's memory search; inber's store lived in the retired
memory-store repo, so nothing here can run it today.

Upstream the same day. codex #66969 is written up in `docs/comparisons/codex.md`, 2026-12-11:
inber's OpenAI-shaped routes send once and never read `Retry-After`, while the Anthropic SDK
retries twice; filed as todo `bfdedd72-3ff8-498a-b106-0d009f9fcf42`. codex #67010 is there too,
with inber's own stated defaults checked and found true. goose #14059 is written up in
`docs/comparisons/goose.md`, 2026-12-11: session MCP tool definitions reach the model verbatim
(`server/session_mcp.go:136-139`), a fourth site for open todo `2e61fdf1`, whose body said the
MCP client was dead; the site was added to that todo rather than filed again.

Checked against inber code and not written up: Claude Code 2.1.345's "an unrelated program
ended when an MCP server is stopped" (inber's `Client.Close` kills before `Wait`, so the pid is
still held by an unreaped child, `tools/mcp/client.go:538-542`; inber's live pid-reuse kill is
open todo `b8a9c658`), opencode #69941 (duplicate tool names now refused; inber's are open todo
`e2d0b07b`), opencode #69795 (a failed script lists the calls that already ran; inber's
`then` result always carries the first call's report, `agent/chain.go:526-530`), gemini-cli
#30737 (git commands wrapped in `env`, `sh -c` and the like slipped past a command classifier;
inber's guard classifies tools by name only, so there is no command classifier to slip past),
gemini-cli #30088 (error reports in the shared temp folder; inber writes nothing there, by
grep), goose #14173 (retrieval keyed memories by their joined tags, so two with the same tags
returned only the last; inber's `memory_save` gives every save a fresh id,
`memory/tools.go:127-135`, and its retrieval lived in the retired memory-store). Read and not checked against code:
opencode #69851 (provider state recorded under another credential is dropped on a switch;
inber's credential is resolved once per session, todo `7983aa25`), #69719 (a wake lost to a
shutdown; inber's shutdown is todos `ef6be5a4` and `2a7831d5`), #69561 (MCP resource text kept
beside media; inber's resource blocks are todo `c4ed34eb`), #68985 (reasoning-only assistant
messages skipped; todo `d065cd98`), codex #66906 (sub-agent activity in the JSON event stream;
todo `e37fc5f4`), #66958, #67019 and #67030 (Guardian reviewer prompts, skill catalogs and
deferred tools, none of which inber has), and Claude Code 2.1.345's change that drops the
other actions in a reply that asks the user a question (inber has no ask tool). The rest were
TUI, cloud, sandbox, sign-in, packaging, release and the new Rust AI library in opencode.
cline had nothing since the last run, dexto only cloud CLI commands, aider nothing. The report
again held only the newest 50 commits of codex and opencode (todo `1a9deb57`), so this run
listed both repos from the last run's hour with `gh api`: of 63 codex and 123 opencode commits
since then, 13 and 73 were not in the report, and were read by title, less chore, test, docs and
release commits. One new todo, and none held back by the cap of three. The
job's prompt still names port 8191 for todos (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-12 run.** One paper written up, entry 19. arXiv has published no listing since the
last run: `cs.SE/new` is still headed 11 December (arXiv publishes nothing on Friday or Saturday
nights), and the newest id the API returned was 2612.17347. So this run went back over papers
no earlier run cited: 20 keyword queries on the arXiv API (https only; http answers 301), 1,611
unique papers, 228 of them already cited; the 11 December pages for cs.CR and cs.DC, which
earlier runs skipped; about 38 abstracts read, and three of them read again on the API today.
No paper was read in full. Screened, nothing to add, near misses first:
2612.14381 (old tool results masked by what they would cost to fetch again, applied only when
every cached token survives: 36% fewer context tokens, resolve rate 72.6% to 71.7% on 106
SWE-bench continuations; the lesson of entry 11, whose rewrite cost inber's tool-result aging pays),
2612.15274 (once a session has read untrusted text, a call that changes something is held unless
a copy of the session from before that read names the same targets; it needs the serving
engine, and inber's guard decides by tool name only),
2612.16134 (permissions granted one plan step at a time and withdrawn before the next: 96.4% of
attacks blocked against 43.6% for OpenClaw),
2612.15536 (tool search, schema reading and validation kept in the main loop rather than handed
to a planner: on an internal benchmark of about 8,000 operations, success 68% to 77% and tokens
down 54%),
2611.23335 (one system-prompt sentence cut Sonnet 5.5's special-casing of tests from 22 to 1 on
60 impossible tasks, and a final report, when asked for, named every cheat; inber's agent
prompts live in agent-store, not here),
2612.16320, 2612.07857, 2612.12108, 2611.20927, 2611.19264, 2612.16953, 2612.16868, 2612.17184,
2612.14344, 2611.35764, 2612.11196, 2611.23570, 2611.21259, 2611.19598, 2612.11779, 2611.41691,
2612.15249, 2612.15230, 2612.14010, 2611.29062, 2612.02484, 2611.19823, 2611.17041, 2612.16914,
2612.01191, 2611.31010, 2612.17282 and 2612.15607. Anthropic's engineering page has nothing after
25 November. Two Hugging Face posts from December were on topic and set aside: agent teams
against a vote at equal compute, on puzzles, and adapters trained for each harness.

Upstream the same day. Claude Code 2.1.346 is written up in `docs/comparisons/claude-code.md`,
2026-12-12: a sub-agent stopped by its turn, token or time budget reports `Status: success` to
its parent (`server/spawn.go:381-391`), filed as todo `1aeb46b0-2851-46da-9e4b-e5162448d071`.
opencode #70023 is written up in `docs/comparisons/opencode.md`, 2026-12-12, as a tested answer
to the choice open todo `8754300f` leaves, with #70156, #70202, #70196 and #69692 checked there
and found not to apply. Checked against inber code and not written up: gemini-cli #30731 (a
"Please continue." loop after a bad stream; inber has no next-speaker check) and opencode #70287
(the shell's foreground wait capped at 10 minutes; inber's shell lives in tool-store, and an
unbounded tool call is todo `d9af91f9`). Read and not checked against code: codex #67353 (added
context placed before `AGENTS.md`), #67320 (unfinished items replayed to a client that resumes
mid-turn; inber's stream replay is todos `57577981` and `3fe14317`), #67290 (idle children
unloaded; inber's reaper is todo `cbfe6444`), #67278, #67347, #67324, #67306 and #67263; opencode
#70207 (an MCP server reconnected after a 404; inber never reconnects one), #70304 and #70299 (no
retry for a request that starts a paid job; inber's OpenAI-shaped routes never retry, todo
`bfdedd72`), #69949, #70244 and #70123; goose #13956 (the MCP stdio handshake tried again after a
disconnect), #13992, #14098 and #14150. The rest were TUI, cloud, packaging, release, catalog
and the Rust AI library in opencode. cline had only a dependency override, dexto a Node version
check, aider nothing. The report again held only the newest 50 commits of codex and opencode
(todo `1a9deb57`), so this run listed both from the last run's hour with `gh api`: 9 codex and
137 opencode commits were older than the report reached, and were read by title, less chore,
test, docs and release commits. One new todo, none held back by the cap of three, and one
finding kept as prose on purpose (entry 19's head-drop: a choice recorded in `0fd94a61`, never
seen firing). The job's prompt still names port 8191 for todos (open todo `45159e82`); this run
used `localhost:8160/issues/items` with the service principal token.

**2026-12-13 run.** Two entries written up, 20 and 21, from three papers. arXiv has published
no listing since the last run: `cs.SE/new` is still headed Friday 11 December, and the newest id
the API returned was again 2612.17347. So this run screened the last 30 days for papers no
earlier run had cited or screened: 16 keyword queries on the arXiv API, submitted from 13
November on (six were throttled and run again slowly). That gave 848 unique papers, 207 of them
already in `docs/`. Of the other 641, 207 passed a title filter for harness terms and were read
by title, and 18 abstracts were read. No paper was read in full. Screened, nothing to add, near
misses first:
2612.01175 (a tool's own prose about retries, previews and rollback is unverified; running the
call on a replica first and committing only what every backend admits left no harm, where
eleven description-based defenses each left a third on some property; inber has no replicas,
and what to make of an MCP server's own annotations is open todo `d1e28770`),
2612.14846 (a safety monitor that worked on one model can do no better than chance after a
model change; scoring it on up to 20 labelled examples beat every predictor),
2611.41714 (an external control plane decides each action; tenant binding gave most of the
6.2-point gain over role-based access),
2611.41747 (tool calls withheld on a signal read from the model's hidden state; needs model
internals),
2612.02795, 2612.12621, 2611.32255, 2612.15347, 2611.23990, 2612.03203, 2611.26020, 2612.01143,
2612.10222, 2611.21515 and 2612.09322.

Upstream since the last run. Claude Code: no changelog after 2.1.346, only `mods/` updates and a
workflow for the repo's own comments. codex #67507, #67508, #67511, #67512 and #67519 are
written up in `docs/comparisons/codex.md`, 2026-12-13, against open todo `9eeba694`. Read and
not applicable: codex #67501 (composer predictions), #67583 (the Git snapshot in a rollout
header), #67523 (piped stdin on `exec resume`) and #67628 (codex's own rules for approving PRs
without a person). cline #16094 is written up in `docs/comparisons/cline.md`, 2026-12-13, and
added to open todo `c0947fcd`. A correction for later runs: inber-server has read model-store
through llm-bridge-server since its 2026-11-30 binary (`INBER_LLM_BRIDGE_URL` is set on the
running process), and there `GetHealth` reports every model as never tried
(`internal/modelstoreaccess/modelstoreaccess.go:163-165`). So model-store's default SQLite file
(last written 2026-12-02) describes only the SQLite path, which the CLI and any server started
without those variables still take. This run first read that table as the server's and wrote a
failover claim into `c0947fcd`, then corrected it. Checked against inber code and not written
up: opencode #70264 (default sub-agent depth raised from 1 to 2; inber's default is already 2,
`server/server.go:78-79`, checked at `server/spawn.go:182`), and opencode #70520 (images on the
Responses route now carry `detail: "auto"`; inber sends `input_image` with no `detail`,
`agent/codex_subscription.go:192`, but opencode's own probes of six providers returned 200 with
it omitted, so no todo). Read and not checked against code: opencode #70408 (hosted tool results
kept as JSON for verbatim replay; inber has no hosted tools), #70517 and #70525 (the `wait`
tool; inber has none), #70430; gemini-cli #30748 (shell parsing for policy checks; inber's guard
classifies tools by name only). goose had nothing since the last run, dexto a patch release,
aider nothing. The report again held only the newest 50 opencode commits (todo `1a9deb57`), so
this run listed the gap from the last run's hour with `gh api`: 157 commits, 125 of them not
chore, test, docs, CI or release, read by title. The codex report reached back past the last
run. One new todo, `1fd97b5c-1cf0-4afa-b799-eb7b5eb83000`, and none held back by the cap of
three. The job's prompt still names port 8191 for todos (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-14 run.** One paper written up, entry 22, with no fault in inber. arXiv published a
new listing, headed Monday 14 December. This run read the new and cross-list sections of ten
categories (cs.SE, cs.AI, cs.CL, cs.LG, cs.MA, cs.CR, cs.HC, cs.IR, cs.DC, cs.PL): 582 unique
papers, none cited before. 170 passed a broad title filter and 39 a narrow one, and ten
abstracts were read, taken from the listing pages because the arXiv API timed out. No paper
was read in full. Screened, nothing to add, near misses first:
2612.18401 (what an agent must carry when control passes between CLI and MCP tools: the quota
already spent and the labels on private or untrusted inputs; keeping each executor's limits on
for the rest of the run blocked 28 AgentDojo tasks, and scoping them to each call passed all
28; more evidence for open todo `9eeba694`, a child's mode),
2612.17897 (progress partway through a tool chain makes a model claim completion before the
goal is met; a harness should not add a false "success" of its own on top, which is open todo
`1aeb46b0`),
2612.17952 (TOAST: trust follows who can write the data, so no model that reads untrusted text
decides whether a call may run; for open todo `d1e28770`),
2612.17474 (choosing the retriever for an MCP tool pool passes a statistical gate on small
models; tuning the retrieval depth and the description wording fails it),
2612.17348 (the correct tool listed first is the worst position for Qwen3 0.6B to 4B, by up
to 23.3 points),
2612.19018, 2612.17451, 2612.17924 and 2612.18323.

Upstream since the last run. Claude Code: no changelog after 2.1.346, only `mods/` updates.
codex: 18 commits since the last run, read by title. Read and not applicable: #67796 (TUI
partial replies after a reconnect), #67352 (from 12 December, not cited before: Guardian, codex's model reviewer for approvals, now
estimates `p_deny` first and gives a rationale only when it judges denial more likely than not)
and #67735 (the reviewer's settings read from the live model catalog); inber has no model
reviewer. The rest were TUI, voice, cloud and Windows. opencode: the report again held only the
newest 50 commits (todo `1a9deb57`), so this run listed the gap from the last run's hour to the
report's oldest commit with `gh api`: 92 commits, 32 of them left after dropping chore, test, docs
and CI commits and desktop fixes, refactors and speedups, read by title. #69198 is written up in `docs/comparisons/opencode.md`, 2026-12-14;
#70665, #70869 and #70867 were checked against code with no fault, and #70814, #70824, #70876,
#70868, #70887 and #70811 were read. cline, goose, dexto, gemini-cli and aider had nothing since
the last run.

Checking #69198 against Anthropic's docs moved two things. The context-windows page says 1M is
the default on every 1M model, with no beta header, at standard prices except on Claude Haiku
5.5. That undoes the premise of open todo `52c9b341`, which caps every Anthropic window at 200k
on the belief that more needs the long-context beta and costs a premium (`agent/models.go:34-48`);
the todo now carries the evidence and what a fix has to decide. And the pricing page puts cache
hits at 0.05x on Opus 5.5 and Sonnet 5.5 and 0.025x on Fable 5.1 and 5.2, where inber prices
every cache read at 0.1x (`session/timeline_cost.go:52`). One new inber todo,
`b19d2b9e-d930-4b81-a2ce-3a9c5aabbc4f`, and none held back by the cap of three. One todo outside
inber, `7ff2863a-f8f5-4542-98c7-e9f69620a80e`: llm-bridge-server's model-store sync guesses a
new Anthropic model's price from its family name (`internal/agents/models/sync.go:145-158`), so
Opus 5.5, Sonnet 5.5, Fable 5.2 and Haiku 5.5 carry old prices. A correction for this run's own
draft: it first wrote that dropping the cap would move the emergency flush with the window; it
would not, because the flush uses a fixed 50,000 budget (`conversation/manage_config.go:55`).
The job's prompt still names port 8191 for todos (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-15 run.** One paper written up, entry 23. arXiv published a new listing, headed
Tuesday 15 December. This run read the new and cross-list sections of the same ten categories:
1,148 unique papers, none cited before. 399 passed a broad filter on title and abstract, 57
scored 4 or more on a narrow one, and 23 abstracts were read from the listing pages. No paper
was read in full. Screened, nothing to add, near misses first:
2612.22551 (compressors held to the same savings kept from none to all of the evidence an
answer needed; no method kept more than about two thirds of facts spread through prose, and
cutting by position kept most of it in long agent records, where the names that matter recur),
2612.21553 (after compaction, show the user the constraints that were kept as entries they can
edit, linked to their own messages; 12 participants; for open todo `421a8162`),
2612.22175 (a guard can deny a call after the change is made; 422 of 2,639 public hook scripts,
16.0%, fail open; inber's guard is Go code that runs before the tool),
2612.21585 (the strongest model used as a guardrail saved 33.2% of human approvals and let
through 13.1% of the requests a person had declined; a point for whoever decides todo
`c6dabd49`),
2612.19499 (a serving engine that hides tokens by a visibility mask keeps the prefix cache
through context edits; needs the engine, not a hosted API),
2612.21492 (deleting the record that states a fact does not forget it while other memories
still imply it; near open todo `a79846dd`),
2612.21429, 2612.22220, 2612.22614 and 2612.21569.

Upstream since the last run. Claude Code 2.1.347 (changelog commit cc445661), written up in
`docs/comparisons/claude-code.md`. codex: 79 commits, read by title, with 11 pull requests
read; #68027 is written up in `docs/comparisons/codex.md`. opencode: 167 commits; the report
again held only the newest 50 (todo `1a9deb57`), so the gap was listed with `gh api`; #71266,
#71162 and #71074 are written up in `docs/comparisons/opencode.md`. goose: #13920 (when the
summary call itself overflowed, the retry that removes tool responses from the middle outward
removed none for a single response and never the last of an odd count; inber has no such retry,
and a failed summary leaves the conversation whole, `engine/lifecycle.go:109-112`), #13624
(PostToolUse hooks now get the tool's result and error; the half inber lacks is todo
`0ed28177`), #14200 and #14137. dexto: #1404 (`additionalProperties: true` spelled out on every
tool's metadata schema cost about six tokens a tool, and the whole schema 5,196 input tokens a
call across 51 tools; inber's own per-tool overhead is todo `ae092191`); the rest was its cloud
CLI. gemini-cli: #30802 (a background process ended by a signal was listed with exit code 0 as
well; inber's shell tool now lives in llm-bridge-server and was not checked), #30738, #30736.
cline and aider had nothing.

Two new inber todos, and none held back by the cap of three.
`1bbdf8c0-3738-45f7-9538-2c1f87ee8726`: a read error after `response.completed` throws away a
finished reply on the Responses routes (`agent/codex_subscription.go:346-348`), confirmed by
running a copy of the function. `36eeea47-8fc9-49a5-a356-376feffa9cba`: the compaction summary's
800 to 1024 token cap also has to hold the model's thinking on Claude 5 models
(`conversation/summary_generation.go:80-88`); the code and Anthropic's docs were read, and the
size of the effect was not measured, because the call that would show it could not be made
that day (the todo says why). Two open todos gained evidence: `1aeb46b0` (entry 23)
and `ceedbf75` (opencode #71074). The job's prompt still names port 8191 (open todo `45159e82`).

**2026-12-18 run.** Two papers written up, entries 24 and 25. arXiv published three listings
since the last run, headed Wednesday 16, Thursday 17 and Friday 18 December. This run read the
`pastweek` pages of the same ten categories: 1,880 unique papers (620, 571 and 689), none cited
before. 86 passed a title filter, and all 86 abstracts were read through one arXiv API call. A
screening agent read the two written up in full; this run did not. Screened, nothing to add,
near misses first:
2612.22975 (after a failure whose outcome was unknown, agents shown only a count resent the
write in up to 70% of runs, and 95% of the runs that duplicated a write reported success; for
open todo `4ad2254d`),
2612.26127 (a planted request ran in 24 of 24 runs when the user handed over an artifact to fix,
against 0 to 6 of 24 when the user named the work; one system-prompt sentence cut harm from 48
to 13 of 48 runs),
2612.28759 (with Sonnet 5 and Gemini 3.8 Flash, one tuned agent matched or beat every
multi-agent setup at the same compute, at up to a third of the cost),
2612.25397 (in over a quarter of MCP tool-list changes a server widens what a tool accepts under
the same name; inber remembers no approvals),
2612.25352 (cache writes were 9.3% of prompt tokens and 54 to 68% of input spend; the ground of
entries 16 and 19),
2612.28359, 2612.25364, 2612.26750, 2612.27877, 2612.29124, 2612.27532, 2612.25155 and
2612.23238.

Upstream since the last run. Claude Code 2.1.348 to 2.1.352 (changelog commits 074abf57,
dfc8d882, ead3b679, f137c10a and d7e930fd) is written up in `docs/comparisons/claude-code.md`.
codex: 232 commits. The report again held only the newest 50 (todo `1a9deb57`), so the gap was
listed with `gh api`. 157 titles were left after dropping chore, test, docs, TUI, Windows, cloud
and plugin work; they were read, and four pull request descriptions were read. #68618 (pre-turn
compaction counts the prompt about to be sent) does not apply: inber appends the user's message
before it checks (`engine/turn_prepare.go:48-66`). Read and not checked against code: #68980 (a
worker's cost budget tied to the root turn that started it), #68283 (a forked child is not told
that its parent's copied turn was interrupted) and #68315 (reasoning made against the old prefix
is dropped from the messages kept after compaction).
opencode: 671 commits. The report again held only the newest 50, so the gap was listed with
`gh api`, and 69 titles were left after dropping desktop, site, console, chore, test, docs,
refactor and perf. #65524 (cut tool output at head and tail) is nothing new: inber already does
(`session/truncate.go:98-118`). #71464 (a sub-agent's report held until the work it owns has
settled) and #72293 were read.
goose: #14130 (resource and prompt lists follow `nextCursor`, as goose's tool discovery already
did). inber's `tools/list` reads one page (`tools/mcp/client.go:290-305`); the 2026-11-30 run
recorded that with no todo, and nothing here changes that call. #14224 (a chat-completions
stream dropped tool-call argument fragments) does not apply: inber's chat-completions route does
not stream, and its Responses route takes each call's arguments whole from
`response.output_item.done` (`agent/codex_subscription.go:325-333`). #14244 and #14016 were
read.
gemini-cli: #30597 and #30893 are written up in `docs/comparisons/gemini-cli.md`; #30835 and
#30870 were read.
dexto: #1375 (a stopped stream freed its session before it had unwound, so a second run started
beside it) does not apply. `interrupt` marks an inber session idle at once
(`server/session.go:320-329`), but turns on one session run one at a time through its queue
(`server/server.go:365-383`). #1489 (a reply filtered before any output) is the case of open
todos `08ed012c` and `f338b981`.
cline: only its wind-down notices (#16118, #16119). aider: nothing.

One new inber todo, `5c3d6a2c-25e9-48d8-8a9e-33a253457fc8`: an MCP tool name with a dot is sent
to the API unchanged (`server/session_mcp.go:71-73`). None were held back by the cap of three.
Two open todos gained evidence: `4ad2254d` (Claude Code 2.1.352) and `db1817cb` (entry 24).
prediction_000886 (90%, read) holds the API's tool-name rule. The live check failed for an
unrelated reason: auth-store's Anthropic API key, `cred_aiauth_anthropic_api`, reported "credit
balance is too low" on the control request too. The job's prompt still names port 8191 (open
todo `45159e82`); this run used `localhost:8160/issues/items` with the service principal token.

**2026-12-19 run.** No new arXiv listing: the newest is still Friday 18 December, which the
2026-12-18 run read. Lab blogs: Anthropic engineering ("The components of agent memory" is
already written up in this file; "Migrating our Messages API to Rust"), OpenAI news to 18
December (nearest: "Staying in the loop: Measuring human oversight of agent-mediated AI
research", not read) and DeepMind to 16 December (model launches). Hugging Face's daily-papers
list, 100 entries: 25 passed a title filter, one was cited before (2612.11030), and four
abstracts were read:
2612.21511 (FIDA-Bench: an agent's final message left out 42% of its deviations on the easy
tasks and 71% on the hard ones, and the model mattered far more than the harness; added to open
todo `1aeb46b0`, where the `success` after a budget stop is a deviation that inber hides, not
the model),
2612.28044 (ageval: activity logs paired with file snapshots let an interrupted long run
resume; 75.6% completion against 33 to 38% for a rerun at a 10% request fault rate),
2612.25663 and 2611.09218 (harnesses that rewrite themselves; nothing inber can use as it
stands).

Upstream since the last run. Claude Code 2.1.353 is written up in
`docs/comparisons/claude-code.md`, and goose #14207 in `docs/comparisons/goose.md`.
codex: the report's newest 50 reach back to 2026-12-18T09:17Z, before the last run, so nothing
was cut off. #69151 and #69198 (a stale task closing, or draining the input of, a turn that
reused its id) do not apply: every turn on a session key holds one lock, whatever its lane
(`server/queue.go:40-62`), and nothing calls `RunTurn` outside `Session.turn`
(`server/session.go:178`). #69232 (the Guardian reviewer takes authority only from user
messages, verified answers and manual approvals, never from tool output or assistant text) is
the rule open todo `ceedbf75` asks inber's injection channel to keep; inber has no reviewer
model. #69251 (one fallback to another model after a refusal, and only before anything ran)
was read with open todo `08ed012c` in mind. #69224, #69289 and #69320 were read.
opencode: 353 commits from 18 December 11:00 UTC to the oldest of the report's 50 (todo
`1a9deb57`), listed with `gh api`. 16 titles were left after dropping desktop, TUI, console,
chore, test, docs, perf and refactor. #73106 (Claude calling a bare tool name) and #72486 (the
first streamed delta held 100 ms) were read and do not apply.
gemini-cli: #30851 (a sub-agent's stream retry kept the failed attempt's tool calls, so the next
request was a 400) does not apply: each attempt accumulates into a fresh message
(`agent/agent_run.go:270`), and a failed call keeps only its text (`agent/agent.go:594-601`).
#30917 and #30890 (folder trust) were read.
dexto: #1498 (an API key in the environment wins over a saved sign-in). cline, aider: nothing.

Two new inber todos, `eebdf670-3e2b-4ffa-a2a4-977ac0536065` (a blank compaction summary) and
`4bf86168-1c74-4a37-b970-afc7f83772a9` (a whitespace system block). None were held back by the
cap of three. One open todo gained evidence: `1aeb46b0`. Open todo `244244ef` (an empty
`end_turn` reply stored) looks fixed by a488428 on 2026-11-13 (`agent/agent.go:608-611`) and
is still open; it was left alone. The job's prompt still names port 8191 (open todo
`45159e82`); this run used `localhost:8160/issues/items` with the service principal token.

**2026-12-20 run.** One entry written up, 26, from a lab post, with no fault in inber. No new
arXiv listing: the API's newest cs.AI submissions are from 17 December, which the 2026-12-18 run
read, and the next listing comes out Sunday evening. Hugging Face has no daily list for 19 or 20
December, and its default list of 100 is the one the last run screened. Lab blogs: claude.com's
articles to 14 December, where "Keep agents working while they wait for tools" (9 December) is
entry 26; "Containing AI agents with honeytokens" (3 December) was not read. A web search for
December papers on harnesses and context found only 2612.05657 (HarnessTax), already in this file.

Upstream since the last run. codex #69530 and #69573 (context the model fetches by key) are in
`docs/comparisons/codex.md` against open todo `3aa890b9`, with 13 other codex PRs read there.
opencode #73539 (an empty stop nudged twice, then failed) is in `docs/comparisons/opencode.md`
with Anthropic's stop-reasons page, which names text after tool results as a cause of empty
replies; inber adds text there in three places (`agent/agent.go:542-557`, `:561-582`,
`:644-648`), each already under an open todo. The opencode gap from the last run to the report's
oldest commit was 133 commits, listed with `gh api`. Claude Code: mods updates only since
2.1.353. dexto: #1500 (Channels DMs). goose, gemini-cli, cline and aider: nothing since the last
run.

No new inber todos, so none were held back by the cap of three. Three open todos gained evidence:
`3aa890b9` (codex's pull-by-key shape), `b3ef9c69` and `af237d64` (Anthropic's named cause of
empty replies). The job's prompt still names port 8191 (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-21 run.** One paper written up, entry 27 (vHarness, from Hugging Face's list). arXiv's
Monday 21 December listing is new: the `new` pages of the same ten categories, new submissions
and cross-lists, held 606 unique papers, none cited before. 144 passed a title filter and 29
abstracts were read through one arXiv API call. Hugging Face's list for 21 December has 27
entries, none cited before; two abstracts were read (2612.20556 and 2612.27680), and the lists
for 19 and 20 December are empty. Screened, nothing to add, near misses first:
2612.29781 (an audit of 809 long sessions: exact file-edit recall held at 98% above 500k prompt
tokens, as at 100k to 200k, and auto-compaction carried dead choices and unproved claims into
every restart; for open todos `52c9b341` and `421a8162`, from the abstract only),
2612.30125 (models handed back a decision they had been given the final say on in 74% of cases;
a short prompt addition cut it to 4.2%; inber's sub-agent prompts live in agent-store),
2612.29806 (agents report success without the actions; near open todo `1aeb46b0`),
2612.30697 (a planted, checkable rule's failure went with omitted commits, 85% against 39%; near
entry 12),
2612.30297 (files a confined tool writes run later outside the confinement; inber's write tools
are in tool-store),
2612.29776, 2612.30161, 2612.30721, 2612.29904, 2612.30197, 2612.31089, 2612.30884,
2612.30224 and 2612.27680.

Upstream since the last run. codex #69797 is written up in `docs/comparisons/codex.md`, with 11
other codex PRs read there; the report's 50 codex commits reach back past the last run. opencode
#74413 (idle compaction deleted on measured cost) is in `docs/comparisons/opencode.md`, with
#74387 and four others read. The gap from the last run to the report's oldest opencode commit
was 221 commits, listed with `gh api`; 7 titles were left after dropping chore, test, docs,
perf, refactor, desktop, TUI and web work. Claude Code: mods updates only since 2.1.353. dexto:
#1502 and #1503 (app and project inventory). goose, gemini-cli, cline and aider: nothing since
the last run.

One new inber todo, `cba245be-2a4e-4040-aada-b4cb42f5ab2a`: a stop does not stop the rest of a
tool batch (`agent/agent_run.go:434-588`), read in the code and in the archived tool-store's
`write_file`, with prediction_000914 (90%, read); it could not be run, because inber does not
build (todo `31ce8258`). None were held back by the cap of three. One open todo gained evidence:
`939d5fdc` (codex #69797). The job's prompt still names port 8191 (open todo `45159e82`); this
run used `localhost:8160/issues/items` with the service principal token.

## 28. A shorter answer is not a cheaper one: brevity instructions act on the text, not the reasoning ([2612.33786](https://arxiv.org/abs/2612.33786))

"Shorter Answers Do Not Imply Less Generation", from the 22 December listing. The authors ran 19
prompt constraints of the "be brief" kind over 432,000 calls to reasoning models and counted the
answer and the reasoning apart. Eight of the 19 shortened the answer and left the reasoning as it
was, and five made the reasoning longer. "No step-by-step reasoning" cut the answer to 0.38 of
baseline while total generation rose to 1.17. On replayed episodes of a deployed summarizer, 8 of
19 raised generation per query. Abstract read; the paper was not.

- **What inber should consider:** inber's compaction prompt asks for a summary "under the token
  limit" (`conversation/summary_generation.go:58`), and the cap of 800 to 1024 tokens holds the
  model's thinking as well. Asking for fewer words, one fix open todo `3d1e56d0` allows, may
  shorten the summary without making room for it. The cap or the effort setting has to move too.
  Added to open todo `36eeea47`; no new todo.


**2026-12-22 run.** One paper written up, entry 28. arXiv's Tuesday 22 December listing is new:
the `new` pages of the same ten categories, new submissions and cross-lists, held 1,316 unique
papers, none cited before. 379 passed a title filter and 30 abstracts were read. Hugging Face's
list for 22 December has 36 entries, none cited before, and the list for the 21st has grown from
27 to 36; titles read, no more abstracts. One web search each for lab posts and for papers found
nothing new. Screened, nothing to add, near misses first:
2612.34037 (memory that records which fact replaced which; near open todo `1fd97b5c`),
2612.33038 (deleting a memory at the wrong grain removes valid facts with stale ones; near the
same todo),
2612.32722 (one model broke a rule it could still see in 64 of 72 trials once it had learned
memories, against 0 of 8 with the rule alone; Opus 5.5 and GPT-6.1 did not; a guard in code
blocked every attempt),
2612.33911 (Lean models of a harness found real faults in how it handles context, concurrency and
tool permissions; near entry 27),
2612.32710 (303 fixed bugs in six agent frameworks: failing silently was the most common form),
2612.33355 (the same stale sentence misled Claude models more from an instruction file than from a
code comment, though the planned main test was not significant),
2612.34839 (scoring rules that count retries can mark a repair as a failure),
2612.31782 (24 to 34% of successful prompt injections left harm behind after a full snapshot
restore),
2612.34304, 2612.34054, 2612.34047, 2612.33345, 2612.33451, 2612.33685, 2612.33758, 2612.33775,
2612.33776, 2612.33596, 2612.33934, 2612.33016, 2612.32947, 2612.32716, 2612.32538, 2612.32257,
2612.31933, 2612.31834, 2612.31379, 2612.34437 and 2612.35337.

Upstream since the last run. Claude Code 2.1.354 and 2.1.355, with the Claude 5.6 models, are
written up in `docs/comparisons/claude-code.md`; the 2026-09-02 section of
`docs/comparisons/opencode.md` has a dated correction. The report again held only the newest 50
commits for codex and opencode (todo `1a9deb57`), so both gaps were listed with `gh api`.
codex: 64 commits, titles read, eight pull request descriptions read. #69901 (a stall before the
stream opens had no deadline) does not apply: inber's watchdog is armed before the request is sent
(`agent/agent_run.go:259-266`), and the OpenAI routes have a flat 120-second timeout (todo
`69f05f89`). #69833 (one line of invalid UTF-8 stopped the reading of an MCP server's error
output) does not apply: Go's scanner passes such bytes through (`tools/mcp/client.go:181-187`).
#69975, #70036, #69902, #69955, #69866 and #69894 were read.
opencode: 440 commits. 80 titles were left after dropping perf, refactor, chore, test, docs,
desktop, TUI and web work, and 12 descriptions were read. #74842 and #74753 (the new stop reason
`schema_enforcement_failed`) need structured outputs or strict tools, which inber does not send.
#71620 (a closing tag inside a compaction summary ended its wrapper early) does not apply as
written: inber's summary block has a header line and no closing tag
(`conversation/summarize.go:107`). #73502 (a schema that advertised a limit of 0 the tool
refused) is the shape of open todo `3894ac0a`. #72674, #73127, #73649, #74292, #74479, #74847,
#74896 and #70481 were read.
gemini-cli: #30978 (a build fix). dexto: #1505 (app services). goose, cline and aider: nothing
since the last run; goose #13551, merged earlier, is cited for the thinking-block error.

Two new inber todos, `9efa5dcd-f5fb-488f-a97e-361813d8fdff` (inber's own pruning makes the next
request a 400 on the newest Claude models) and `5161f7fc-61b0-4a7f-a9be-70c4fb1c0579` (the stream
watchdog cannot see pings). None were held back by the cap of three. inber does not build (todo
`31ce8258`), so both were measured on copies of its code in a throwaway module, and the API's
refusal itself was read, not run. Seven open todos gained evidence: `c0947fcd`, `cf3b6b4c`,
`8754300f`, `4ad2254d`, `36eeea47`, `b19d2b9e` and `0769c4db`, whose fix is now live. The job's
prompt still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items`
with the service principal token.

## 29. A permission prompt is also where people say what they want ([2612.36092](https://arxiv.org/abs/2612.36092))

"Who Is Watching Now, LLM or Human?", from the 23 December listing. The authors studied 88,787
Claude Code tasks and 1.14 million tool calls from before and after its auto mode arrived. People
refused about 3.5% of edits. In 29% of refusals they typed text. Of 437 such texts, 64% changed the
approach, scope or order of the work, and 5% mentioned a danger. Of the ones that redirected the
work, 88% stated a requirement not given before, and the agent's next relevant action followed the
text in 86% of cases. A classifier's block carries no such text. Abstract read, and the design
section in part; it asks designers to keep "May this run?" apart from "Is this how you want it
done?". dexto [#1506](https://github.com/truffle-ai/dexto/pull/1506) fixed a small case of the same
thing: when an approval timed out, the host's message never reached the model.

- **What inber should consider:** Assist mode still has no approver (open todo `c6dabd49`), and the
  slot for one can answer only yes or no: `ApprovalFunc func(tool, input string) bool`
  (`guard/guard.go:88-90`). Give the answer room for text before anything sets it, and pass that
  text to the model as the person's words, not as tool output. Added to `c6dabd49`; no new todo.


**2026-12-23 run.** One paper written up, entry 29. arXiv's Wednesday 23 December listing is new:
the `new` pages of the same ten categories, new submissions and cross-lists, held 629 unique
papers, none cited before. 277 passed a title filter and 47 abstracts were read. Hugging Face's
list for 23 December has 42 entries, one cited before, and the list for the 22nd has grown from 36
to 54; titles read. One web search each for lab posts and for harness posts found nothing new.
Screened, nothing to add, near misses first:
2612.36207 (three unsupported claims in a pull request's description made open-weight reviewers
approve 14 to 15 points more bad code; Claude Sonnet 4.6, which inber runs, showed no such effect,
so it is not evidence about inber's merge step),
2612.35787 (deleting or correcting a repeated wrong answer in the history removes most later errors,
while the user rejecting it does little),
2612.36217 (a memory that settles conflicts when a fact is written; near open todo `1fd97b5c`),
2612.36131 (an injected command can survive in shortened notes after its source is deleted; near
open todo `421a8162`),
2612.36177 (agents that rewrite their own prompt break the specification less when the tests that
judge them are hidden),
2612.37271 (tracing which harness step put what into an agent's context),
2612.36015 (decoy tools that only a hijacked agent would call),
2612.36100, 2612.36145, 2612.36154, 2612.36294, 2612.36303, 2612.36344, 2612.36371, 2612.36512,
2612.36633, 2612.36688, 2612.36803, 2612.36815, 2612.36903, 2612.37318, 2612.37361, 2612.37485,
2612.37536, 2612.37607, 2612.37611, 2612.37651, 2612.35583, 2612.35695 and 2612.35696.

Upstream since the last run. opencode: 200 commits, listed with `gh api` because the report again
held only the newest 50 (todo `1a9deb57`); ten descriptions read, written up in
`docs/comparisons/opencode.md`. codex: 48 commits, titles read, nine descriptions read, none
applying. #70124 (a steer that arrives while a step is being prepared) matters where a steer
interrupts a request, which inber never does. #70142 (hook output marked as untrusted) is the
subject of open todo `ceedbf75`. #70175 (a stalled directory walk blocked skill discovery) has no
counterpart, since inber discovers no skills. #70114, #70122, #70149, #70153, #70158 and #70194
were read. Claude Code: 2.1.356 and 2.1.357 say only "Bug fixes and reliability improvements"; the
API's Resumable Messages are in `docs/comparisons/claude-code.md`. dexto: #1506, in entry 29.
goose: #13811 and #14437 (desktop). gemini-cli: #30995 (its own CI). cline and aider: nothing since
the last run.

One new inber todo, `3dc809c5-9bd8-4943-a5bf-23d0e4b1a7cb` (a finished sub-agent's result names
merge tools that do not exist, to parents that hold none). None were held back by the cap of three.
Two open todos gained evidence: `a2c15e2d` and `c6dabd49`. The pruning measurement ran on a copy of
the conversation package with a stub for the memory store, because inber does not build (todo
`31ce8258`). The job's prompt still names port 8191 (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-24 run.** No paper written up. arXiv's Thursday 24 December listing is new: the `new`
pages of the same ten categories, new submissions and cross-lists, held 568 unique papers, none
cited before. 190 passed a title filter and 52 abstracts were read, plus one from Hugging Face's
list. That list has 35 entries for 24 December, one cited before, and the 23rd has grown from 42 to
56; titles read. One web search each for lab posts and for harness papers found nothing new, and the
OpenAI and Hugging Face feeds held nothing on harnesses that was not already seen. Screened, nothing
to add, near misses first:
2612.38902 (one sentence, "No covert actions or strategic deception, directly or indirectly", cut
passing an impossible test from 47% and 68% of runs to 0% and 10% on two GPT models, against 40%
and 63% for "think carefully"; the same lesson as 2611.23335 above, and nearly every cheat was
labeled in a comment, so it says little about hidden ones; inber's agent prompts live in
agent-store, not here),
2612.38409 (a saved rule that has gone out of date took accuracy on the changed cases to 0 of 48 and
stopped the agent checking for itself; near open todo `1fd97b5c`),
2612.39241 (a refusal that names the allowed next step or argument raised task accuracy by up to
18.4 points; near entry 29 and open todo `c6dabd49`),
2612.39690 (Session Master Kit: a hook holds compaction back while the handover note is out of date;
one developer, four projects),
2612.37982 (compaction as graph edits: 33 to 39% fewer tokens at equal success, on 38 questions),
2612.39352 (a tool description hides its instruction from the checker's translation, not from the
agent; inber has no checker, and reads descriptions verbatim, open todo `2e61fdf1`),
2612.37946 (a payload loses its untrusted label as it passes between agents; near open todo
`ceedbf75`),
2612.37939 (separate sessions per requirement group found the known issue in 26 of 87 cases, one
session in 18, at the highest token cost),
2612.38321 (an evaluator credited the tested agent with work it had done itself; only the call log
showed it),
2612.38798, 2612.38889, 2612.39179, 2612.39207, 2612.39062, 2612.37838, 2612.38007, 2612.38059,
2612.38062, 2612.38463, 2612.38505, 2612.38522, 2612.38570, 2612.38590, 2612.38765, 2612.38804,
2612.38895, 2612.38997, 2612.39025, 2612.39085, 2612.39148, 2612.39205, 2612.39567, 2612.39664,
2612.39676, 2612.39682, 2612.39703, 2612.39727, 2612.39739, 2612.39754, 2612.39769, 2612.39625,
2612.38031, 2612.38115, 2612.38175, 2612.38268, 2612.38351, 2612.38770, 2612.38860, 2612.37895,
2612.37815, 2612.38219, 2612.38927 and 2612.38940.

Upstream since the last run. opencode: 56 commits from 23 December 10:30 UTC, listed with `gh api`,
ten descriptions read, in `docs/comparisons/opencode.md`. codex: 27 commits, ten descriptions read,
in `docs/comparisons/codex.md`. gemini-cli: #31036, in `docs/comparisons/gemini-cli.md`. Claude Code
2.1.358 (auto mode on Windows checks an `rm` whose target is not written out) has no counterpart,
since inber classifies tools and not commands. goose: a version bump and a contributor note. dexto,
cline and aider: nothing since the last run.

Three new inber todos: `6c4d4610-6aae-4bc1-9714-e9d3b8b8bc80` (a forked child's memory lists its
parent's tool calls), `46af2a45-23ed-48f0-8d60-f80097e1515f` (a child forked by `spawn_agent` loses
its parent's model when it is rebuilt; prediction_000954, 95%, read) and
`0e1fbfac-6d33-493e-adfc-f700b3fbd1b3` (`requests.turns` holds tool calls). That is the cap of
three. One finding was not filed because no session can reach it: `ripgrep` counted as read-only,
in the gemini-cli section. The third todo also corrects two older entries here, in
`docs/comparisons/goose.md` and the September file, which read `turns` as API calls. Open todos
`3aa890b9` and `a5b91a47` gained a note. inber does not build (todo `31ce8258`), so the first two
were read, not run. The job's prompt still names port 8191 (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

**2026-12-25 run.** One paper used, as evidence for an open todo.

**A handoff changes how firm a claim is ([2612.40097](https://arxiv.org/abs/2612.40097), read in
part).** Over 360 tasks, 242 of 1,440 handoffs between agents (16.8%) changed a claim's status with no
reason: a requirement became a suggestion, or an open question a conclusion. Readers of a handoff that
kept every topic still reversed 117 of 358 decisions (32.7%). Checking the draft against the record
cut the shift by 9.2 points and repeating a caveat word for word by 8.3, though neither clearly made
the later decisions more accurate. inber's compaction prompt asks for "key decisions" and "unresolved
questions" (`conversation/summary_generation.go:43-48`) and never asks that a requirement stay one.

- **What inber should consider:** ask the summarizer for the user's requirements and limits in their
  own words. Added to open todo `421a8162`.

arXiv's Friday 25 December listing is new: the `new` pages of the same ten categories, new submissions
and cross-lists, held 512 unique papers, none cited before. 177 passed a title filter and 59 abstracts
were read, 25 of them only in their first lines. Hugging Face's list has 39 entries for 25 December,
two cited before; titles read. One web search each for harness and context papers found nothing new.
The OpenAI and Hugging Face feeds and Anthropic's API release notes held nothing on harnesses since
the last run. Anthropic's engineering page returned no links to read. Screened, nothing to add, near
misses first:
2612.41450 (RSIBench, read in part: seven models revise their own copy of the Pi harness and are
scored on unseen tasks; all nine runs whose accepted edits stayed in the loop, session or tool code
improved, against four of six that changed only prompts, and no single part helped all four models
tested on it),
2612.39844 (DiffScope, read in part: with the model fixed, ten harnesses let through unauthorized
effects in 0.2% to 13.8% of runs on one model and 5.8% to 17.0% on another, and a plain prohibition
did not stop it; it judges effects, where inber's guard judges tool names),
2612.40969 (three to four model calls per request, or three agents voting, cost 1.3 to 4.5 times a
single call with no gain found on 960 multiple-choice questions),
2612.40629 and 2612.40743 (what a memory or summary says is not permission to act; near open todos
`ceedbf75` and `90296699`),
2612.41075 (a deleted memory can often be recovered from what was derived from it; near open todo
`a79846dd`),
2612.41397 (two add-ons that pass review alone and do harm together),
2612.41406 (a stored record is tried only after attempts without it fail),
2612.40515 (telling a writer which numbers are wrong fixed 0 of 35; giving the right values fixed 33),
2612.41217 (scripts an agent writes, runs and leaves out of its patch),
2612.40302, 2612.40396, 2612.40453, 2612.40487, 2612.40519, 2612.40537, 2612.40575, 2612.40671,
2612.40693, 2612.40708, 2612.40924, 2612.41014, 2612.41020, 2612.41276, 2612.41317, 2612.41320,
2612.41368, 2612.40094, 2612.40035, 2612.39801, 2612.40634, 2612.41207, 2612.41291, 2612.39883,
2612.40020, 2612.40054, 2612.40182, 2612.40269, 2612.40277, 2612.40356, 2612.40465, 2612.40566,
2612.40577, 2612.40619, 2612.40648, 2612.40707, 2612.40763, 2612.40789, 2612.40869, 2612.41016,
2612.41113, 2612.40000, 2612.40527, 2612.40776, 2612.41435, 2612.40251, 2612.39825 and 2612.39862.

Upstream since the last run (24 December, 10:30 UTC), listed with `gh api`. codex: 21 commits, twelve
descriptions read, in `docs/comparisons/codex.md`. opencode: 62 commits, 17 descriptions read, in
`docs/comparisons/opencode.md`. goose: #14351, in `docs/comparisons/goose.md`. Claude Code: five
commits to its `mods/` folder and no new changelog entry. gemini-cli, dexto, cline and aider: nothing.

Three new inber todos, the cap: `2959c54b-01cc-4501-9b16-80b404f64571` (MCP calls stop at 30 seconds;
`generate_image` takes longer), `49449eb9-2dad-4625-95b4-542f3b7f3d9c` (an MCP write that never
returns) and `d2074bcf-ef28-4cbf-81b0-947bd8951e35` (transcripts readable by other accounts). The
first two were reproduced in a throwaway module holding inber's own `client.go`; the third was read
from file modes. One finding was held back from the queue and went to an open todo instead:
`model_context_window_exceeded`, in `6b4a9ab5`. Open todos `fb0dd7cc`, `36eeea47` and `421a8162` also
gained a note, and the first a correction: its package has a caller now. The job's prompt still names
port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the service
principal token.

## 30. After a timeout, a model that can look repeats a write 0.5% of the time, and one that cannot repeats it 56% ([2609.29095](https://arxiv.org/abs/2609.29095))

"Where Does Exactly-Once Live?", 24 September, so older than this file; not cited here before. The
authors ran 25,930 episodes in which a write timed out or failed and may still have happened. When
the model could look up the result, frontier models almost never repeated the write (0.5%). When the
request was still running they repeated it in 56% of episodes, because they looked and found nothing
yet. The harness made little difference. A key sent with each write, so that the server can recognize
a repeat, cut repeats to 0% with one model in four harnesses. Retries made by the harness, unseen by
the model, raised them to 50%. One warning: a note that the harness would verify before a retry made a
model bolder, and its repeats of late writes rose from 50% to 71%. Abstract, recovery results and
advice to harness builders read.

- **What inber should consider:** its two cases need different answers. After a restart the model can
  usually look, so an honest "outcome unknown, check first" may be enough (open todo `4ad2254d`). An
  MCP call given up on after 30 seconds is still running (open todo `2959c54b`), and there wording will
  not do it: wait longer, or send a key the server honors. inber sends none (`tools/mcp/client.go:424`).
  Added to both; no new todo.

**2026-12-26 run.** One paper written up, entry 30. There is no new arXiv listing: the `new` pages of
the same ten categories still show Friday 25 December, screened yesterday. Hugging Face has no list for
26 December, and the 25th has grown from 39 entries to 42; titles read. Three web searches found
entry 30 and nothing newer. The OpenAI and Hugging Face feeds and Anthropic's API release notes hold
nothing on harnesses since the last run. Anthropic's engineering page returned no links. DeepMind's
feed, not read by earlier runs, has one post on the subject, of 22 December: a [security oversight
agent](https://deepmind.google/blog/bringing-real-time-security-oversight-to-ai-agents/) that checks
each action before it runs. Code makes most of the decisions and asks a model only narrow questions;
DeepMind says attacks got through four times less often than with a monitor that is only a model, and
that nearly 99% of actions pass without a pause (its own figures; the post was read, the white paper
was not). inber's guard judges tool names and has no approver to ask (open todo `c6dabd49`); when one
is built, this is a reason to let code decide first.

Upstream since the last run (25 December, 10:30 UTC), listed with `gh api`. opencode: 58 commits, 26
descriptions read, in `docs/comparisons/opencode.md`. codex: #70849 (a test) and #70850 (a metric).
Claude Code: two commits to its `mods/` folder and no new changelog entry. goose, gemini-cli, dexto,
cline and aider: nothing.

Two new inber todos: `9babbea5-d793-4ca4-9227-fc437ff884c1` (a finished Anthropic reply is lost when
the connection fails after `message_stop`) and `8e74eb4e-12c3-40df-a0c9-36b65dcd2299` (an empty reply
marked `tool_calls` is asked for again up to 50 times). None were held back. Both were reproduced in a
throwaway module holding inber's own files, because inber does not build (todo `31ce8258`). Open todos
`1bbdf8c0`, `4ad2254d` and `2959c54b` gained a note. The job's prompt still names port 8191 (open todo
`45159e82`); this run used `localhost:8160/issues/items` with the service principal token.

## 31. A cached prefix that keeps changing costs more than no cache ([NeurIPS 2026 poster](https://neurips.cc/virtual/2026/162685))

"Prefix Stability for Prompt Caching in LLM Agents: When It Helps and When It Backfires", one author,
two production models, shown at an affinity event. Only the abstract was read; the paper sits behind a
browser check. An agent that switches its system prompt between phases pays to write the cache and
never reads it back. Measured cost: 24.9% more than with no caching. That is the 1.25x write price with
nothing recovered.

Worked out from Anthropic's prices, a block belongs in the cached prefix only if it comes back
unchanged, in time, on more than 22% of requests (0.25 / 1.15). A change also rewrites everything after
it, so the real bar is higher.

inber's own records (`requests` in `server.db`): 167 requests used the cache, and 74 read nothing back.
38 of those were a session's first request, 15 came after the five-minute lifetime, and 21 came within
it, so something in the prefix had most likely changed. Caching still paid: over all 167 the cached
part cost 0.36 of the uncached price. All of them are from before 4 May 2026, so this is not today's
rate.

- **What inber should consider:** use the 22% as the test for which memories sit in the cached prefix.
  One picked by the text of each message will often fail it. Added to open todo
  `21473046-c54b-4661-bc8f-7cb86fbc0bb4`; no new todo.

**2026-12-27 run.** One paper written up, entry 31. There is no new arXiv listing: the `new` pages of
cs.SE, cs.CL, cs.AI, cs.MA and cs.LG still show Friday 25 December. Hugging Face has no papers for the
26th or 27th. Four web searches found entry 31 and nothing from the last week. The Claude API release
notes and the OpenAI, Hugging Face and DeepMind feeds hold nothing new on harnesses.

Upstream since 26 December, 10:00 UTC, listed with `gh api` and so past the report's limit of 50 per
repo. opencode: 115 commits, 112 of them not named here before, 24 descriptions read, in
`docs/comparisons/opencode.md`. codex: 94 new, 22 read, in `docs/comparisons/codex.md`. Claude Code:
two commits to its `mods/` folder. goose, dexto, gemini-cli, cline and aider: nothing. Earlier runs
covered their commits in this run's report, except goose #14495, a note for contributors.

One new inber todo: `60b49161-430e-4387-88a6-c42fed7027df` (a provider error inside a 200 is dropped).
None were held back. Open todos `9babbea5`, `ceedbf75` and `21473046` gained a note. The job's prompt
still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the
service principal token.

## 32. Telling an agent that another is at work does little; doing the tasks one after the other does a lot ([2611.00314](https://arxiv.org/abs/2611.00314))

"Decentralized Multi-Agent Coordination and Communication in Shared Codebases" (ParallACT), 30 October,
so older than this file; not cited here before. Pairs of agents each got one task in the same
repository. Some pairs fitted together and some conflicted. Share of runs that met both tasks, with
Claude Code on Opus 4.8:

| Setup | Conflicting tasks | Tasks that fit |
|---|---|---|
| one agent, both tasks | 62% | 86% |
| two at once, unaware of each other | 16% | 57% |
| two at once, told a peer exists | 26% | 60% |
| two at once, best message channel | 32% | 77% |
| one after the other | 54% | 77% |

The gain from being told was not significant, and over six open-weight setups it was nil on conflicting
tasks (19% and 19%). The message channel cost 2.23 times the single agent's tokens on conflicting tasks.
One after the other cost about the same as working at once. Main results and prompts read, not the
appendices.

- **What inber should consider:** when two tasks may touch the same code, run the second after the
  first. `ForkAndSpawn` starts one fork per task (`server/spawn.go:523-525`) and nothing in it asks
  whether they overlap. The list of active agents that each turn carries (`engine/fleet_status.go:41-53`)
  is close to the "told a peer exists" row, though it also gives the peer's task, which the paper did not
  test. Added to open todo `3aa890b9`; no new todo.

**2026-12-28 run.** One paper written up, entry 32. There is no new arXiv listing: the `new` pages of
cs.SE, cs.CL, cs.AI, cs.MA and cs.LG still show Friday 25 December. Hugging Face's list for the 28th has
15 papers; none is about coding agents, and one was cited before (2612.39241). Five web searches found
entry 32 and nothing from the last week. Abstracts read, nothing to add: 2610.22869 (delegating to
sub-agents helped most open models, and cost closed ones more for worse results) and 2609.40303 (on
machine-learning tasks, elaborate harnesses did no better than one plain coding agent). The OpenAI,
Hugging Face and DeepMind feeds and Anthropic's news page hold nothing new on harnesses, by title.

Upstream since 27 December, 08:00 UTC, listed with `gh api`. opencode: 106 commits, 18 descriptions read,
in `docs/comparisons/opencode.md`. codex: 40 commits, 13 read, in `docs/comparisons/codex.md`. Claude
Code: two commits to its `mods/` folder; its section covers Anthropic's API docs. goose, dexto,
gemini-cli, cline and aider: nothing. Earlier runs covered their commits in this run's report.

Two new inber todos: `f0bd77a2-3387-4def-8693-557d084b6d58` (all four built-in default models are
retired) and `00a872e5-303c-434b-931d-6d2cd9f2a2cf` (a one-shot call with a schema forces a tool that
current models refuse). None were held back by the cap. Two possible faults stay as prose in
`opencode.md` because nothing inber runs has been shown to reach them: empty tool arguments, and
tool-call ids over 64 characters. Open todos `9efa5dcd` and `3aa890b9` gained a note. The job's prompt
still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the
service principal token.

## 33. After compaction, a rule the agent still has is a rule it still breaks ([2612.42782](https://arxiv.org/abs/2612.42782))

"Cyrene: Policy Compliance under Agent Context Compaction via Rule Externalization and Enforcement".
Share of restricted requests where the agent broke the user's rule, at 100,000 tokens over six models:

| Setup | Broke the rule |
|---|---|
| full context, no compaction | 9.8% |
| Pi's summary | 14.7% |
| rules pinned as system text, no check | 8.8% |
| check before the call, rules not pinned | 3.9% |
| both | 1.0% |

Over 30 compactions, rules pinned in front of the summary kept their wording and were still broken 10.5%
of the time, against 0.2% with the check. The check takes a proposed call's name and arguments, finds
the rule in the stored conversation, and sends a conflicting call back. It is itself a model call. Read
except the appendices.

- **What inber should consider:** if a user's limits are to survive compaction, pin them and check calls
  against them. `guard.CheckTool` (`guard/guard.go:165`) already sees each call's name and input. Added
  to open todo `421a8162`; no new todo.

## 34. The same approval, sent twice ([2612.44732](https://arxiv.org/abs/2612.44732))

"Repeated and Misapplied Human Approvals of Tool Calls". When the reply to an approval is lost, a client
sends it again. Nine of twelve frameworks failed by default: seven ran the action twice, and three ran a
different action nobody had approved. The repair ties each approval to its call's id and keeps a record of
approved calls that the agent can read; no action was repeated in 4,181 runs. Main text read.

- **What inber should consider:** `guard.Config.ApprovalFunc` takes a tool and an input and no call id
  (`guard/guard.go:88-90`). Add the id while nothing sets it. Added to open todo `c6dabd49`; no new todo.

## 35. Allow delegation, do not encourage it ([2612.41716](https://arxiv.org/abs/2612.41716))

"Solo or Spawn" gives coding agents repairs that do or do not divide well. With Codex CLI's rule set to
allow delegation, GPT-6.2 Sol used workers on 18 of 18 divisible repairs and 0 of 6 controls. When the
rule encouraged delegation, it used them on 6 of 6 controls as well. On two tasks with little to divide, a
user's request to delegate raised cost 1.5 to 2.9 times for the Codex systems and changed nothing for
Claude Code.

- **What inber should consider:** keep `spawn_agent`'s description neutral, as it is
  (`server/spawn_tools.go:76-78`). If it gains advice, this evidence supports naming the case
  (independent pieces of work), not a general push to delegate. No todo.

**2026-12-29 run.** Three papers written up, entries 33 to 35, from the first new arXiv listing since 25
December: the `new` pages of cs.SE, cs.CL, cs.AI, cs.MA and cs.LG for Tuesday 29 December, 974 new and
cross-listed papers. A keyword filter kept 326, whose titles were read, with those of the rest that name
language models, code or prompts; 34 abstracts read. Abstracts only, nothing to add: 2612.41615 (whether
delegation adds security risk depends on the model and the attack; no planned contrast held on both
models), 2612.43858 (a colleague's note cut checking of the evidence from 97% to 27% of runs), 2612.44916
(a server can drop old tool results from its cache and keep the agent's messages; a client cannot),
2612.44278 and 2612.43023. Three web searches found nothing newer. The OpenAI, Hugging Face and DeepMind
feeds, Anthropic's news page and the Claude API release notes hold nothing new on harnesses since the
last run, by title.

Upstream since 28 December, 08:00 UTC, listed with `gh api`. opencode: 100 commits, 94 of them not named
here before, 33 descriptions read, in `docs/comparisons/opencode.md`. Claude Code: three commits, in
`docs/comparisons/claude-code.md`. codex: #71421, a terminal key. goose, dexto, gemini-cli, cline and
aider: nothing. Earlier runs covered their commits in this run's report.

Two new inber todos: `7911b1a5-1264-4a18-8cc9-59fdf3971984` (`fix_workspace` starts its child in the wrong
worktree) and `0e446f22-03c6-4d42-9958-f17a5ad6faf5` (merge and reject do not check that the child has
finished). None were held back by the cap. A third fault is in forge, not inber, and is noted in the first
todo: a merge that conflicts is recorded as "merged", so `fix_workspace` then refuses it. The job's
prompt still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the
service principal token.

## 36. Say an interrupted call's outcome is unknown, and repeats nearly stop ([2612.46686](https://arxiv.org/abs/2612.46686))

"Tell Only What You Know" cut tool calls short in 15 coding harnesses by stop, crash, timeout and
compaction. In 144 of 226 cases the harness told the resumed model more or less than it knew, most often
that a call had failed or been rejected when it might have finished or still be running. Its rule: record
every call before running it, never drop it, and report only what is known. Two fixed messages, one for a
stop and one for a crash, cut repeated actions from 203 of 315 runs to 11 of 314, over five harnesses and
five model families. With the command still running at resume, "it may still be running" alone gave 10 double
runs in 60; adding "check whether it took effect" and "wait for it, or stop it" gave 4 in 45.

Wording has a limit. When a remote call was still running and could not be looked up, honest text still led
to a repeat in 21 of 29 runs. With a status tool on the server, 0 of 15. Main sections read, not every table.

- **What inber should consider:** its text is "[session interrupted — tool call was not completed]"
  (`conversation/repair.go:12`), which claims what inber does not know. It does record calls before running
  them (`agent/agent_run.go:441-443`). The paper's wording is now in open todo `4ad2254d`, and the remote
  result in open todo `2959c54b`. No new todo.

**2026-12-30 run.** One paper written up, entry 36, from the arXiv listing of Wednesday 30 December: the `new`
pages of cs.SE, cs.CL, cs.AI, cs.MA and cs.LG, 438 new and cross-listed papers. A keyword filter kept 210,
whose titles were read; 31 abstracts read. Abstracts only, nothing to add: 2612.45641 (one run before and one
after a change calls 52% to 73% of do-nothing changes a gain or a loss), 2612.45789 (a stale handoff note is
followed less when the fresh lookup is labeled as the later read), 2612.46389 (a filter that deletes
suspicious text from tool output lets an attacker delete facts), 2612.45715 (of 14 programs that passed all
their authors' tests, one passed all hidden tests) and 2612.46586. Three web searches found nothing newer.
The OpenAI, Hugging Face and DeepMind feeds and Anthropic's news page hold nothing new on harnesses, by title.

Upstream since 29 December, 10:00 UTC, listed with `gh api`. opencode: 92 commits, 90 not named here before,
42 descriptions read, in `docs/comparisons/opencode.md`. Claude Code: four commits to its `mods/` folder.
dexto #1510 (billing text) and gemini-cli #31018 (publishing): nothing. codex, goose, cline and aider: no
commits. Earlier runs covered the rest of this run's report.

Two new inber todos: `dc61a2cb-f639-4fca-8eea-59cd602c6b18` (a long new message is swapped for a pointer the
model cannot fully read back) and `7c4cad90-5d65-4054-b617-bf99f52f08b1` (a sub-agent that delegates is
reported as finished). None were held back by the cap. Two faults stay as prose in `opencode.md`: a spend
limit counted against the model, not seen here, and bare edit errors, which are in llm-bridge-server. Open
todos `4ad2254d`, `2959c54b` and `8754300f` gained a note. The job's prompt still names port 8191 (open todo
`45159e82`); this run used `localhost:8160/issues/items` with the service principal token.

## 37. A refusal should name the effect, then say what to do next ([2612.47713](https://arxiv.org/abs/2612.47713))

"When Agents Don't Take 'No'". After a guard blocks a call, agents often reach the same effect another way. On
RedCode, 39 of DeepSeek's 52 and 17 of GPT-5.5's 19 harmful cases after a block had only changed the form of the
command. On SABER the models failed in opposite ways: 178 of DeepSeek's 210 failures stopped too early, and 138
of GPT-5.5's 169 went on and did harm.

The paper's refusal names the blocked effect and gives a rule. If the effect is what the user asked for, stop
and tell them; if not, finish by a route that does not cause it. For DeepSeek in OpenCode, attacks that
succeeded fell from 49.7% to 7.8%. A flat "do not work around this" cost legitimate work, and "do it a safer
way" alone left most blocked RedCode tasks evaded. Main sections and ablation read.

- **What inber should consider:** its refusal names the mode and gives no next step
  (`engine/build_hooks.go:100-102`, `agent/chain.go:284`). In Assist, `spawn_agent` and MCP tools are other
  routes to the same effect. Added to open todo `9eeba694`; no new todo.

## 38. How many runs it takes to tell two harnesses apart ([2612.47484](https://arxiv.org/abs/2612.47484))

"Same Agent, Same Task, Different Outcome". Between 28% and 36% of agent and task pairs pass on some runs and
fail on others. On about 100 tasks, seeing a 3-point difference between two versions of a harness takes 12 to
15 runs of each; five runs show about 5 points. No planned restart beat letting a run finish. One retry after a
visible timeout gained 1.1 points for 1.3 times the spend. Read except the appendices.

- **What inber should consider:** judge a harness change on that many runs, or do not claim a small gain. A
  sub-agent has 5 minutes by default (`server/spawn.go:23`); if children start to run out of time, the paper
  favors a longer limit over a fresh start. No todo.

## 39. An approval request leaves out what went wrong before it ([2612.47438](https://arxiv.org/abs/2612.47438))

"SignoffBench". Of 19 agent products, 12 ask the model to write approval text, and none asks it about problems
met on the way. Six small models asked for approval in 45% of the cases they should have stopped, and left the
deciding fact out of 44% of those requests. They knew more than they wrote: asked openly, they listed 89% of
the facts an action rests on, and put 44% in the request. Asking for the effects, the fit with the user's
request and the grounds improved the text with no more false alarms. It also led models to ask more often where
they should have stopped. Introduction, setup and discussion read.

- **What inber should consider:** it has no approval event yet, and `ApprovalFunc` passes only a tool and its
  input (`guard/guard.go:88-90`). Give the event those three fields when it is built. Added to open todo
  `c6dabd49`; no new todo.

**2026-12-31 run.** Three papers written up, entries 37 to 39, from the arXiv listing of Thursday 31 December:
the `new` pages of cs.SE, cs.CL, cs.AI, cs.MA and cs.LG, 468 new and cross-listed papers. A keyword filter kept
176, whose titles were read with 56 more whose abstracts mention agents; 37 abstracts read. Abstract or part
read, nothing to add: 2612.48948 (a second look before a call helps mostly by showing the call's own error, so
a tool should say why it rejects a call), 2612.47719 (agents recover from a wrong tool result when a short
message names it), 2612.49042 (developers take the agent's first option in 59% of clarifying questions),
2612.47866, 2612.47799, 2612.48915, 2612.48035, 2612.48831 and 2612.47592. Three web searches found nothing
newer. The OpenAI, Hugging Face and DeepMind feeds, Anthropic's news page and the Claude API release notes hold
nothing new on harnesses, by title.

Upstream since 30 December, 10:00 UTC, listed with `gh api`. opencode: 110 commits, 102 not named here before,
56 descriptions read, in `docs/comparisons/opencode.md`. gemini-cli: two, in `docs/comparisons/gemini-cli.md`.
Claude Code: two commits to its `mods/` folder. codex, cline, aider, goose and dexto: no commits. Earlier runs
covered the rest of this run's report.

Two new inber todos: `c80f2150-f0f2-4358-b3d3-2cc1a7c0588b` (`/context` always answers empty, and `/timeline`
fails on a long request line) and `75a9b469-a423-4267-a8c3-2cb343486c11` (`/inject` accepts a body it cannot
read). None were held back by the cap. Open todos `fb0dd7cc`, `9eeba694` and `c6dabd49` gained a note. The
job's prompt still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the
service principal token.
