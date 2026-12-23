# Agent Team Tools — Requirements Brief

## Goal
Let an agent run its own team from start to finish with the tools Cajex gives it. It can see which agent programs and
models are available and how much allowance is left, choose who does the work, see what each teammate is doing, learn
when a teammate has gone quiet, hand the work to someone else, and then review, merge and clean up. The Developer can
ask for "the best quality for the least spend" and the agent has the facts it needs to decide.

## Current State
**Foundation exists** — An agent can already start teammates (naming a program and a model), list them, exchange
messages and report results. It is also already allowed to stop its own teammates, type to them, review, merge and
remove their worktrees, and close its own Boards, but only by typing Cajex commands, not through its agent tools.

The gap:
- An agent cannot find out which programs are installed, which models they offer or how much allowance is left.
- Every model choice is refused until the Developer has allowed models one by one.
- An agent cannot see a teammate's task, last report or recent output in one place.
- Nobody is told when a teammate stops making progress.

## Changes to Earlier Behavior
| Earlier feature | Previously | Now | Why |
|---|---|---|---|
| 2026-12-11-multi-agent-program | A model may be chosen only when the Developer allowed it; by default none may | Any model may be chosen; the Developer may still limit a program to a list | The agent should judge which model fits; Cajex does not curate models |
| 2026-12-09-review-page | A Viewed Mark does not say who set it | A Viewed Mark says whether the Developer or which agent set it | The Developer must not mistake an agent's mark for their own |
| 2026-12-09-agent-authorization | An agent may type to itself and to the agents below it | An agent may type only to the agents below it | Typing to itself serves no purpose |
| 2026-12-09-orchestrator-mcp | Nobody is told when an agent goes quiet | The agent that started it is told | Stuck work can be handed over |

## Requirements
- An agent's **team** is every agent it started, directly or through others. "Its own team" below has this meaning.
- An agent can see every supported program: whether it is installed, the models it reports, its permission levels, the
  defaults, and its remaining allowance with the time it resets.
- Cajex passes on what each program reports. It keeps no list of models of its own, does not recommend a model and does
  not judge whether a model name is right. A program that cannot list its models is shown as such.
- Allowance that cannot be learned is shown as unknown. A figure that is not current says how old it is.
- The Developer may limit a program to a list of models. Without a limit, any model may be named.
- Work may still be given to a program whose allowance is used up; the answer carries a reminder.
- An agent can look at any agent of the same Project and see its task, state, last report and how long it has been
  quiet. Recent output is shown only for itself and its own team.
- An agent is **quiet** when what its screen shows does not change. A running timer or progress animation counts as
  activity. A blinking cursor, or the same content drawn again, does not.
- When an agent that has not reported its result stays quiet for 2 minutes, or ends, the agent that started it is told
  once, with the recent output. Cajex does not say why; the agent that is told decides what to do. The Developer can
  change the time or turn the notice off.
- An agent can stop a teammate alone, or together with everyone below it.
- An agent can type to its own team.
- An agent can review the changes in its team's worktrees, file by file, mark files viewed, merge the work and remove
  the worktree. Unsaved work is thrown away only when that is asked for explicitly.
- An agent can list the Project's Boards and close a Board that holds only itself and its own team.
- Actions reserved for the Developer are not offered to agents.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

Cast: **Lead** started **Coder**, and Coder started **Tester**. **Other** works in the same Project but is not on
Lead's team. "Unsaved work" means changes not yet committed to the worktree's branch.

### Rule: an agent can see programs, models and allowance
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Antigravity has 22% of its weekly allowance left | Lead looks at the programs | Sees its models, 22% left and when it resets |
| 2 (happy) | Claude Code's allowance was last learned 40 minutes ago | Lead looks at the programs | Sees the figure, marked as 40 minutes old |
| 3 (boundary) | Claude Code's allowance was never learned | Lead looks at the programs | Its allowance is shown as unknown; everything else about it is shown |
| 4 (exception) | Codex is not installed | Lead looks at the programs | Codex is shown as not installed |
| 5 (exception) | Junie's models cannot be learned this time | Lead looks at the programs | Junie shows that this failed and why; the other programs are shown as usual |

### Rule: the agent chooses the model; only the Developer can limit it
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 6 (happy) | No limit set; Claude Code cannot list its models | Lead starts a Claude Code agent on Sonnet | It starts on Sonnet, as named |
| 7 (boundary) | The Developer limits Claude Code to Opus | Lead starts a Claude Code agent on Sonnet | Refused, naming the models that may be chosen |
| 8 (exception) | No limit set; the named model is not among those the program reports | Lead starts an agent on it | It starts, with a reminder that the program did not report that model |
| 9 (exception) | No limit set; the program's models cannot be learned this time | Lead starts an agent and names a model | It starts on the model as named |
| 10 (exception) | The program's known allowance is 0% | Lead starts an agent on it | It starts, with a reminder and the time the allowance resets |
| 45 (exception) | The model name is misspelled and the program cannot work | The agent ends or goes quiet | Lead is told as in the quiet rule, with the recent output |

### Rule: an agent can see how another agent is doing
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 11 (happy) | Coder is running | Lead looks at Coder | Sees its task, state, last report, how long it has been quiet and its last 100 lines of output |
| 12 (boundary) | Other is running | Lead looks at Other | Sees its task, state, last report and how long it has been quiet, but not its output |
| 13 (exception) | Coder has ended and its output is no longer kept | Lead looks at Coder | Sees the rest; the output is shown as no longer kept |
| 14 (exception) | The agent belongs to another Project | Lead looks at it | Told that no such agent exists |

### Rule: the agent that started a quiet agent is told
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 15 (happy) | Coder has not reported | Coder has been quiet for 2 minutes | Lead is told, with Coder's recent output and no stated cause |
| 16 (boundary) | Coder has not reported | Coder has been quiet for 1 minute 59 seconds | Lead is not told |
| 17 (boundary) | Lead was already told | Coder stays quiet | Lead is not told again; if Coder resumes and later goes quiet again, Lead is told again |
| 18 (happy) | Coder has not reported | Coder ends by itself | Lead is told at once |
| 19 (exception) | Coder has reported, was stopped on purpose, is frozen by the Developer, or is still waiting to start | Time passes | Lead is not told |
| 20 (happy) | Coder is quiet because its allowance ran out; its worktree holds unsaved work | Lead stops Coder and starts a new agent in the same worktree | The new agent takes over and the unsaved work is still there |

### Rule: an agent can stop its own team
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 21 (happy) | Nobody below Coder is running | Lead stops Coder | Coder stops |
| 22 (boundary) | Tester is running | Lead stops Coder | Only Coder stops; the answer names Tester as still running |
| 23 (boundary) | Tester is running | Lead stops Coder and everyone below it | Both stop |
| 24 (exception) | Coder has already ended | Lead stops Coder | Nothing changes, and it is not an error |
| 25 (exception) | — | Lead stops Other | Refused |

### Rule: an agent can type to its own team
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 26 (happy) | Coder is idle or waiting for a permission answer | Lead types to Coder | Coder receives the text |
| 27 (exception) | — | Lead types to itself or to Other | Refused |
| 28 (exception) | Coder has ended, is waiting to start or is frozen | Lead types to Coder | Refused, saying why |

### Rule: an agent can review, merge and remove its team's worktrees
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 29 (happy) | Coder changed 3 files | Lead reviews the worktree | Sees the lines added and removed in each of the 3 files, and can read each file's changes |
| 30 (boundary) | A changed file is very large | Lead reads its changes | Told that it is large; it is shown only when asked for explicitly |
| 31 (happy) | The work is committed and does not conflict | Lead merges it into the main line | The main line gains one change |
| 32 (exception) | The work conflicts with the main line | Lead merges it | Nothing changes; the conflicting files are named |
| 33 (exception) | The worktree holds unsaved work | Lead merges it | Refused |
| 34 (happy) | No unsaved work, and nobody works there | Lead removes the worktree | It is removed |
| 35 (boundary) | 2 files hold unsaved work, and nobody works there | Lead removes the worktree | Refused, naming the 2 files; it is removed only when Lead explicitly accepts losing them |
| 36 (exception) | Coder is still working there | Lead removes the worktree, accepting the loss | Refused, naming Coder |
| 37 (exception) | The worktree belongs to Other | Lead reviews, merges or removes it | Refused |

### Rule: a Viewed Mark says who set it
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 43 (happy) | Lead marked file A as viewed | The Developer opens the review page | File A is shown as viewed by Lead |
| 44 (boundary) | Lead marked file A, and then its content changed | The Developer opens the review page | File A is no longer marked |

### Rule: an agent can see Boards and close its own
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 38 (happy) | The Project has 2 open Boards | Lead lists the Boards | Sees both |
| 39 (happy) | The Board holds only Lead's team | Lead closes it | It closes and every agent on it stops |
| 40 (boundary) | Lead is on the Board too | Lead closes it | Lead receives the answer first and is stopped last |
| 41 (exception) | Other is on the Board, or the Board has never had an agent | Lead closes it | Refused |

### Rule: actions reserved for the Developer are not offered
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 42 (exception) | — | Lead looks for a tool to freeze or resume a Project, start or stop Cajex, add or remove a Project, pair a device, or clear a message-rate warning | There is none |

## Out of Scope
- Freezing and resuming, starting and stopping Cajex, adding and removing Projects, pairing devices, clearing
  message-rate warnings.
- Choosing how hard a model thinks when starting an agent.
- Recommending a model, or a built-in preference for value for money; the Developer says what they prefer.
- Deciding why an agent is stuck, or replacing it automatically.
- Waking an idle agent to read a notice; it sees the notice when it next starts working.
- The mobile app.

## Open Decisions
Items the PRD author should resolve:
- Does each of the five programs really show an unchanging screen when it is idle or waiting? This must be tried for
  each one.
- Can the remaining allowance be learned for Junie, OpenCode and Codex? Where it cannot, it is shown as unknown.
- How can Claude Code's allowance be learned without disturbing the Developer's own Claude Code setup?
- How fresh must models and allowance be?
- Should the Developer be told when an agent they started themselves goes quiet?
- Who is shown when both the Developer and an agent marked the same file?

## Context / Background
- The Developer asked for everything an agent is allowed to do to be available through its agent tools, delivered in
  one feature.
- The Developer often asks an agent for the best quality at the lowest spend and expects the agent to judge which
  program and model achieve that.
- The Developer rejected a built-in list of popular models: it would go out of date, and choosing is the agent's job.
- The Developer rejected a fixed list of reasons for being stuck: it could never be complete. Cajex notices the silence;
  the agent judges the cause.
- What the programs on the Developer's machine offered on 2026-12-23:
  - Antigravity lists its models and its remaining allowance.
  - Junie lists its models; no way to learn its allowance was seen.
  - OpenCode lists its models and past spending; no remaining allowance was seen.
  - Claude Code offered no list of models. Its remaining allowance is documented as available only from a session that
    is already running.
  - Codex is not installed there. Its documentation describes a way to list models; its allowance was not confirmed.
- Known limit: a program that hangs while its animation keeps moving is not noticed as quiet.
- The optional sizing step was skipped. By the project's own rules this is a full-process feature.
