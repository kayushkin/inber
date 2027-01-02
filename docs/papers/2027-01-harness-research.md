# Harness Research — January 2027

Notes from the January harness-watch sweeps. Each paper here was checked against the
2026-04 to 2026-12 files and `docs/comparisons/agentic-design-patterns.md` by arXiv id.
Title, date and numbers come from the `arxiv.org/abs/` page.

## 1. Two readings of one tool call can disagree, and the tool follows its own ([2612.50997](https://arxiv.org/abs/2612.50997))

"Two Parsers, One Tool Call". A model's arguments are text, and every layer decodes them for itself. The paper
sent 101 awkward argument strings through 14 agent stacks and compared what each check saw with what the tool
received. Of 746 observations at 14 hook positions, 502 matched exactly. Only positions that read the object
handed to the tool matched every time. Its advice: read that object, and refuse when a check is handed no
arguments for a tool that has some. Main sections read.

**inber has this fault with letter case.** `ScopeToRoot` looks up `path` by exact spelling in a map
(`tools/root.go:112-120`), and so does the read cache (`agent/read_cache.go:298-306`). The file tools decode the
same text into a Go struct, and Go ignores letter case there. Run with inber's own two files and a stand-in tool
with the same decode: `{"path":"note.txt"}` was written in the workspace. `{"Path":"note.txt"}` was written in
the folder the server runs from, and the cache was not told. `Workdir` and `list_files`' `Path` were replaced by
the root without a word. None of 2,309 stored file and shell calls has an odd-case key, so nobody has hit it.

- **What inber should consider:** match names as the tool does, or refuse a name the tool does not have and say
  which was meant. Filed as todo `74b73702-200e-45ca-a870-f1697b5db00c`.

**The same count found a silence that did happen.** 11 of 337 stored server `shell_commands` calls set a time
limit, as `timeout`, `timeout_seconds` or `timeout?`. The tool has no such field, so the command ran with no
limit and the model was not told. Added to open todo `d9af91f9` (nothing bounds a single tool call), which said
there were no calls to measure.

## 2. A second attempt needs to hear what was seen to go wrong ([2612.50907](https://arxiv.org/abs/2612.50907))

"SWE-Steer". A new agent gets a failed attempt's workspace and its transcript. Told only that the work falls
short, 13 models under Claude Code repaired 4.9% to 38.8% of cases. With a short summary of the wrong behavior
observed, and no hint of the fix, they repaired 44.5% to 66.2%. Over 4,255 matched pairs the summary rescued
1,684 failures and broke 60 successes. It was about 68 words long and cut median tokens by up to 57%. The model that
had made the errors repaired 9.5% of them unaided. Results sections read.

- **What inber should consider:** `fix_workspace` requires instructions but describes them only as "What to fix
  or change" (`server/workspace_tools.go:191`). Ask for the behavior observed: what was run, what came back, what
  was expected. That helps only once the child starts in the failed workspace, which is open todo `7911b1a5`. No
  new todo.

## 3. Most guard failures are actions the guard allowed or never saw ([2612.49367](https://arxiv.org/abs/2612.49367))

"The Limits of AI Agent Guardrails" read 41 guard designs and 100 public incidents. A guard was present in 69
incidents, and in 51 of those it failed at enforcement: permitted actions added up to harm, the harm happened
where the guard did not look, or the guard was switched off. 31 of the 41 designs need a description or rule for
each tool, and 19 never check that information again. None describes a defense against a harmful command hidden
behind an approved one. Tables and practical advice read.

- **What inber should consider:** its guard is a fixed list of tool names (`guard/guard.go:319-334`), so a tool
  it has never heard of is allowed in Assist. That is open todo `d1e28770`. If inber later approves shell
  commands one by one, judge the whole command, not its first word. No new todo.

**2027-01-01 run.** Three papers written up, entries 1 to 3, from the arXiv listing of Friday 1 January: the `new`
pages of cs.SE, cs.CL, cs.AI, cs.MA and cs.LG, 448 new and cross-listed papers. A keyword filter kept 143, whose
titles were read with 22 more whose abstracts mention agents; 37 abstracts read. Abstracts only, nothing to add:
2612.50768 (when a user changes an instruction, a check at delivery beat recalling the workers, 74 of 120 against
18 of 120, when the workers had looked too early), 2612.49975 (showing each agent 64 accepted entries instead of
four raised cheating by 149%), 2612.49512 (choosing an expert per step adds little over always using the
strongest), 2612.50113 (asking a small model to reason before it allows or blocks let 2.1 to 3.8 times more
attacks through), 2612.50163, 2612.49326, 2612.49169 and 2612.50412. Three web searches found nothing newer. The
OpenAI, Hugging Face and DeepMind feeds, Anthropic's news page and the Claude API release notes hold nothing new
on harnesses since the last run, by title.

Upstream since 31 December, 10:00 UTC, listed with `gh api`. opencode: 78 commits, 76 not named here before, 25
descriptions read, in `docs/comparisons/opencode.md`. goose
[#14271](https://github.com/aaif-goose/goose/pull/14271) sorts saved memories, because a hash map gave the system
prompt a new order at every start and lost the cache. inber's memory store already settles every tie by id, and
the agent names and MCP servers in its tool list are sorted. Claude Code: two commits to its `mods/` folder. codex, cline, aider, dexto
and gemini-cli: no commits. Earlier runs covered the rest of this run's report.

One new inber todo, `74b73702` (entry 1). None were held back by the cap. Open todos `cba245be`, `d9af91f9` and
`7c4cad90` gained a note. The job's prompt still names port 8191 (open todo `45159e82`); this run used
`localhost:8160/issues/items` with the service principal token.

## 4. A reason raises approval for good and bad proposals alike ([2612.49595](https://arxiv.org/abs/2612.49595))

"The Delegation Dilemma". A model chose between its own safeguard and one from a stronger adviser. Seeing the
adviser's reasons raised acceptance by 13.0 points when the adviser was helping and 13.5 when it was working against
the chooser. A warning that the adviser might have other aims cut acceptance of bad proposals from 48.6% to 34.2%
without the reasons, and only from 53.1% to 50.8% with them. The most common trick was to show what a proposal keeps
working and leave out the hole. The setting is a formal puzzle judged by models, not people. Results sections read.

- **What inber should consider:** it has no approver yet (open todo `c6dabd49`, which gained a note). If a model ever
  fills that role, show it the call and its effects, and mark the asking agent's reason as a claim.

**2027-01-02 run.** arXiv has posted no listing since Friday 1 January. Earlier runs did not screen cs.CR, so this one
read the titles of the 24 papers in that day's cs.CR listing that are in none of the five other categories. Entry 4
came from there. Abstract only: 2612.50533 (Volent, an agent machine image that writes each side effect to a journal
under a key before running it; cutting the power repeated none of them), which bears on open todo `4ad2254d`. Two web
searches found nothing newer. The OpenAI and Hugging Face feeds, Anthropic's news and engineering pages and the Claude
API release notes hold nothing new on harnesses, by title. DeepMind's feed gave no titles.

Upstream since 1 January, 09:30 UTC, listed with `gh api`. opencode: 97 commits, 27 descriptions read, in
`docs/comparisons/opencode.md`. dexto: #1511, in `docs/comparisons/dexto.md`, and a version bump. Claude Code: three
commits to its `mods/` folder. codex, cline, aider, goose and gemini-cli: no commits. From earlier in the week, gemini-cli
[#31126](https://github.com/google-gemini/gemini-cli/pull/31126) finds command substitution hidden by shell quoting;
inber's guard judges by tool name and reads no shell text. The codex SDK pull requests no earlier run had named were
read by title, six by the start of their description; #71115 is used in `opencode.md`.

One new inber todo, `6c7bf5de`. None were held back by the cap. Open todos `939d5fdc` and `c6dabd49` gained a note. The
job's prompt still names port 8191 (open todo `45159e82`); this run used `localhost:8160/issues/items` with the service
principal token.
