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

**2026-12-01 run.** Two papers written up, above. arXiv's API answered 403, so the listing came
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
