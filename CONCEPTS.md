# Concepts

Shared domain vocabulary for this project — entities, named processes, and status concepts with project-specific meaning. Seeded with core domain vocabulary, then accretes as ce-compound and ce-compound-refresh process learnings; direct edits are fine. Glossary only, not a spec or catch-all.

## The reported range

### Range

The commits between the range start and the current checkout — the unit of work that one set of release notes describes. The range start is the ref the user names, else `git.last_ref`, else the newest release tag `HEAD` contains. Everything reported is derived from the range: nothing outside it appears, and a commit inside it leaves the notes in only two cases: it is a **filtered-out commit**, or a routing rule says `skip` and it has no **gate failure**.

### Filtered-out commit

A commit in the **range** that changes no file in the folders given with `--workdir`. The notes only count it, in the **run record**. It can still be the **shipped evidence** of a selected commit. Not to be confused with a **skipped commit**, which a routing rule drops and the output keeps.

### Release list

The tickets the user declares this release is meant to contain, selected by the Jira query `jira.filter.jql`. When no query is set, every ticket the range references is kept.

The release list is a claim about intent; the range is evidence about fact. The summary sections exist to show where the two disagree, which is why an issue can appear in more than one of them rather than being reconciled away.

### Missing tickets

Tickets on the release list that no commit in the range (with `--workdir`: no selected commit) carries — expected to ship, but nothing in the range delivers them. They stay in the notes like any other ticket, with no commits and `missing_in_range: true`.

### Outside release

A commit carrying a ticket that is not on the release list — delivered, but not expected. Its tickets stay in the notes with `match_filter: false`, and a `ticket_filter_match: false` routing rule routes the commit like any other rule. The counterpart of Missing tickets; v1 called it Extra.

### Gather and render

The two halves of a run. Gather reads git (and Jira, when enabled), routes the commits and builds the notes model; render turns that model into text with a template. `--format=json` stops after gather and writes the model; `shipnotes render` does only the second half, on a saved JSON document. Render computes nothing: every value in the output was gathered.

### Ticket field

A Jira field the config names in `jira.fields`, under an alias a template reads as `ticket.fields.<alias>`. shipnotes copies its value onto every ticket as one readable string and gives it no meaning: the Jira "Flagged" flag, for example, is `"Impediment"` when set and `""` when not, and what a flagged ticket means for a release is the team's call. A field that cannot be loaded is `""`, with a warning.

## Classification

### Group

A named section of the notes. The config's `groups` list fixes their order; a commit can join several groups and is shown under each. A commit that joins none is shown under Ungrouped, so nothing is silently hidden.

### Routing rule

One ordered rule in `routing`: conditions on a commit that must all hold, and actions to apply when they do — add the commit to a group, `tag` it with a label shown beside it, `fail` the release gate for it, `skip` it, or `break` so later rules do not run. Routing rules replaced v1's fixed gates, and the commit parsers of early v2.

### Rule id

The key a **routing rule** goes by in the output: its optional `name` when set, otherwise its place in the list, `routing[<0-based index>]` — the same path config problems print. A named rule keeps its id when rules are inserted above it; an unnamed one does not.

### Routing step

What one matching **routing rule** did to one commit: its **rule id**, the groups it newly added (none when an earlier rule already added them), and whether its `break` or `skip` stopped evaluation. A commit's steps, in rule order, are its `routed_by`; a commit no rule matched has none.

### Skipped commit

A commit a routing rule's `skip` dropped from the notes, unless a `fail` action gave it a **gate failure** first: that commit stays in the notes. A skipped commit is not hidden: the output keeps it apart from the kept commits, with its raw text, its **routing steps** and its **shipped evidence**, but in no group and with no tickets.

### Condition

One test a routing rule applies to a commit: on the commit itself (`subject`, `body`, `already_shipped`) or on its tickets (`ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name`, `ticket_filter_match`). A ticket condition holds when any of the commit's tickets matches. Conditions combine with `and`, `or` and `not`; there are no negated `*_not` keys. Each condition is one `Definition` in `internal/domain/routing/conditions` and one entry in its registry. Not to be confused with `jira.filter`, the JQL query that names the release's tickets.

### Preprocessor

A named step that rewrites each commit's text after routing and before the output is built: `github_markdown_links` and `jira_markdown_links` turn references into Markdown links. Routing always sees the original text.

### Gate (v1)

In v1, a fixed rule that moved commits or issues out of the release summary into a section of their own — exclusion, then reverts, then already-shipped. Each became a routing rule the config controls: exclusion is a `skip`, reverts a `/^revert/i` rule, already-shipped an `already_shipped` condition. The principle carries over: work is relocated into a section that says why, rather than hidden.

### Gate failure

One reason the release gate failed: a routing rule's `fail` action matched a commit, or a **fail check** found something. The run still writes the notes, prints each gate failure, and exits with code `2`; the JSON output lists them under `gate_failures`, each naming the commit or the missing ticket. A commit with a gate failure stays in the notes even when a later `skip` matches it, so the commit that blocks the release is never hidden.

### Fail check

One run-wide release gate check listed under `fail_on`: `missing_tickets` (a ticket the Jira filter returned that no commit in the range, or with `--workdir` no selected commit, carries) or `ungrouped` (a commit no routing rule put in a group). Each finding is a **gate failure**. Not to be confused with a **validation gate**, which checks the config.

### Validation gate

One of the three passes that check the config: the main file alone, then main + local file, then with every env and flag override. Each problem names its gate, key and source, so the user knows which layer to fix.

### Already shipped

A commit that re-lands a change which has already gone out. It is a per-commit flag, derived from the commit's **shipped evidence**, that the `already_shipped` condition reads; what the notes do with it is up to the config.

A change can have gone out in two shapes. It was cherry-picked away to a release branch and shipped from there, leaving the record on the copy rather than on the commit in the range; or it was applied to the release branch directly and the development branch merged in afterwards, putting both copies of one change inside a single range under different hashes. In the second shape every copy counts as already shipped — flagging one side alone would leave that change reading as new work.

### Shipped evidence

One reason a commit counts as **already shipped**: the method git showed it by — a trailer on the **shipped ref** naming the commit, a `cherry-pick -x` trailer linking it to another commit in the range, or another commit in the range with the identical patch — plus the other commit and where it sits (kept, skipped, filtered out, or on the shipped ref). A commit with no evidence is not already shipped; the flag and its evidence cannot disagree.

### Shipped ref

The branch or tag holding work that has already been released, named by the user or inferred from the repository's default branch.

It says *where* to look for evidence of an earlier release, never *what* counts as shipped — git's own records answer that. Detection fails open: a ref that does not resolve, cannot be read, or holds no evidence produces no findings rather than an error. A wrong ref and no ref therefore yield identical findings, which is why the ref that was resolved, and where it came from, is reported at the start of every run and recorded in the **run record**.

### Run record

How one run chose its inputs, written into the output: the range start (the ref, its commit, and whether it came from the argument, `git.last_ref` or the newest release tag), the range end (`HEAD`), the **shipped ref** and its source (the config, the default branch, or none), the remote, the Jira filter query, and the `--workdir` folders with the number of commits in the range, filtered out and selected. It lets a reader tell a range that held nothing from a run pointed at the wrong place.

## Flagged ambiguities

- "Release branch" is used loosely in conversation for both the branch a release is cut *from* and the Shipped ref scanned for already-released work. These are frequently different branches; prefer Shipped ref when the scanned branch is meant.
- "Gate" names two different things. In the v1 sense, a gate relocates commits or issues into a section of their own; in v2 that is a routing rule's job. The config validation passes are also called gates. Say "validation gate" for the second meaning.
- "Template" names two different things: a ready config that `shipnotes init` writes, and the text that sets the layout of the Markdown output. Say "config template" for the first and "Markdown template" for the second.
