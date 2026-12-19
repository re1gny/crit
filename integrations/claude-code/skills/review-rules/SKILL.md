---
name: review-rules
description: Use when a crit finish prompt asks for this skill after Approve, or when the user wants to turn crit review comments into project rules.
---

# Rules from crit reviews

Turn the user's review remarks into rules so they never have to repeat them. Until the user answers the list in step 4, do not change any rules or delete the review.

## 1. Collect

`crit resume --list --json` lists the reviews of every project, newest first. Take the review the finish prompt names. If a command fails or that review is not listed, say so and stop.

If the user asked for this themselves, take the reviews they name, or else every approved review of this project with a `cleanup_cmd`, or else its latest approved one with `comment_ids` or `summaries`. This project's reviews are those whose `cwd` is in this repository or in one of its worktrees (`git worktree list`); skip those you cannot place and mention them. If there is none to take, say there is nothing to process, mention the project's reviews that are not `approved`, and stop.

Read the comments of each review taken with `crit comments --json --all <review_path>`; if the output is cut, read the rest from `<review_path>/review.json`. Process the comments in `comment_ids` and the `summaries`. An earlier approval covered the other comments: go over them only if the user asks.

Crit keeps a review with a `cleanup_cmd` only until this skill deletes it; a review without one stays. Use the command from the list: the one in the finish prompt is out of date once you reply to a comment.

## 2. Read the rules

The project's review rules are in REVIEW.md at the root of the main working copy, the first entry of `git worktree list`; outside git, in the project's root folder. It may not exist yet. If the first entry is a bare repository or a submodule's git directory, there is no place for the file: put new rules in the project's AGENTS.md or CLAUDE.md instead.

Read it, `~/.claude/CLAUDE.md`, and the project rules related to the remarks: AGENTS.md, CLAUDE.md (nested ones too), `.claude/rules`, the project's memory, skills, and files they link to.

## 3. Derive the edits

A remark is a comment or a `summaries` text after which the agent changed something or still has to, or a rule stated outright ("always do this"). Read each thread to the end: a question after which nothing changed is not a remark. Check what changed in the files on the review's `branch`, which may not be checked out, not only in the agent's replies; `anchor` is the text the comment was on.

Remarks with the same cause make one edit. For each cause, look for an existing rule by meaning and take the first row that fits:

| What you find | What to propose |
|---|---|
| A rule contradicts the remark: what the user rejected follows it | Change the rule, or add an exception if it still holds elsewhere; delete it only if the user revoked it |
| A rule covers it, but not precisely | Refine it: replace words rather than append |
| Following a rule as written would have prevented the remark | No edit: name the rule below the list |
| Several rules that cover it repeat each other | Merge them |
| No rule, and the remark could come up again | A new rule that conflicts with no other; one remark is enough |
| The remark cannot apply anywhere else | No edit: quote it below the list |

Edit a rule where it is written, in the working copy you are in. A new rule goes to REVIEW.md, grouped by topic, or to `~/.claude/CLAUDE.md` if it holds for any project. Change a rule in `~/.claude/CLAUDE.md` only if the change holds for any project too; write an exception or a detail of this project into the project's rules.

A rule is one or two lines: what to do and when; for a ban, also what to do instead. Write it in the language of the file, or of the project's other rules if the file is new. No dates, task numbers or links to the review. Do not go beyond the remark: what the user discussed and kept is not banned.

## 4. Agree

Show at most five edits, the most useful first, and say how many are left:

```
1. <file, section>: "<before>" → "<after>", or new: "<text>", or delete: "<text>"
   Remarks: "<quote>", "<quote>"
```

Below the list, briefly: rules that were broken but are already precise; as quotes, remarks that cannot apply anywhere else and comments where the user disagreed or the agent left the choice to them but nothing changed; the other comments as a count; how many other reviews of the project have a `cleanup_cmd`, if any.

Ask what to accept: everything, nothing, numbers, or their own wording. If a processed review has a `cleanup_cmd`, warn that once no edits are left to show it is deleted, even if the edits are rejected; if there are no edits, ask only about the deletion. If there are no edits and nothing to delete, say so and stop.

Only a reply to the list is an answer. After a question, another request, or a wish that you reword, redo or postpone any of it, write and delete nothing, and after redoing show the whole list again. If edits are left after the answer, write the accepted ones and show the rest as a new list, or, if nothing was accepted, ask whether to show the rest or reject it too. If none are left, go to step 5, even if every edit was rejected.

## 5. Write and delete

Apply what was accepted; do not commit. Check in the files that every accepted edit is there. When no edits are left to show, run the `cleanup_cmd` of each processed review that has one.

If the command refuses, give the reason and do not delete the folder by hand. If the review has changed, collect again. If it is no longer approved, say that it stays until the next approval and stop; otherwise process the new remarks, or, if there are none, delete with the new `cleanup_cmd`.
