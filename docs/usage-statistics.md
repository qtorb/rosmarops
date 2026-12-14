# Usage statistics

RosmarOps sends a short summary of each check to app.rosmarops.com, so we
can see which systems, agents and findings matter most. It is on unless you
turn it off, and nothing is sent before RosmarOps has shown you a notice about
it once. You can turn it off at any time.

## What is sent

After each check, while usage statistics are on, one summary in the format
`usage.v1`:

- `schema`: always `usage.v1`;
- `install_id`: a random id made when the notice is shown or you turn the
  statistics on. It is not
  derived from your computer, and turning them off and on again makes a new
  one;
- `day`: the date of the check (UTC), never the time;
- `version`: the RosmarOps version;
- `os` and `arch`: `windows`, `darwin` or `linux`, and `amd64` or `arm64`;
- `channel`: how you installed it: `store` (Microsoft Store), `homebrew`, or
  `other`; or `internal` on an installation the RosmarOps team marked as its
  own, so its checks are counted apart from people's;
- `agents`: the AI agents found, evaluated or only detected, as product ids
  from a fixed list (for example `claude-code`, `cursor`, `claude-desktop`);
- `score` and `class`: the computer's score (0-100) and class (A-D), or
  nothing when there is none;
- `status`: `green`, `yellow` or `red`;
- `findings`: how many findings of each kind, by code (for example
  `cred_readable: 2`);
- `space_connected`: whether this computer is connected to your space;
- `plugin_installed`: whether the RosmarOps plugin is turned on in Claude
  Code.

## What is never sent

Paths, file, project or computer names, user names, keys, the content of your
settings, the report, or anything you typed. Every field is a fixed value, a
number or an id from a fixed list: there is no free text. If a value does not
fit its list, nothing is sent.

## The notice

Since 0.24 ([ADR 0067](decisions/0067-usage-statistics-on-after-a-notice.md)),
if you never answered, usage statistics are on, but nothing is sent until
RosmarOps has shown you a notice once. It comes after the report of a check
you run yourself: a double click, the Microsoft Store icon, or
`rosmarops run` from a terminal.

- In the first check on a computer, it is the only window, after the problem
  list if something failed. The offer to connect your space and the «No me
  afecta» window start from the next check
  ([ADR 0034](decisions/0034-one-question-after-the-first-review.md)).
- In the following checks, while it has not been shown, it comes first after
  the report.

The notice says what is sent, what never is, and how to turn it off. On
Windows it is a window with two buttons:

- **OK** closes it. Usage statistics stay on, and this check's summary is sent.
- **Turn off** turns them off. Nothing is sent, and you are not asked again.

Closing the window with the X or Esc counts as having seen it: they stay on.
A window nobody touches for ten minutes is closed and not counted: nothing is
recorded or sent, and it comes back at the next check. Enter does nothing: the
window has no default button.

On macOS and Linux, or if the window cannot be shown, the notice is printed in
the terminal, ending with the command that turns them off. There is no
question: this check's summary is then sent.

When the notice comes at the end of a check, that check's report has no usage
statistics line. A scheduled weekly check, the Claude Code plugin and any run
without a terminal never show the notice and, until it has been shown, never
send.

If you answered the question of earlier versions, your answer stands: a «no»
stays off and is not asked again, and a «yes» keeps sending.

Only a published version of RosmarOps (a version that is exactly three
numbers, such as `0.19.0`) shows the notice or sends. A copy built from the
source code without a version, which says `0.1.0-dev`, and the test builds
never show it and never send, even if usage statistics are on: test runs are never counted as
someone's checks ([ADR 0032](decisions/0032-only-published-versions-send-usage.md)).

## How to turn it off or on

```
rosmarops usage off
rosmarops usage on
rosmarops usage
```

The last one prints whether usage statistics are on. The report also says it,
in one line at the end. `rosmarops usage on` shows the notice first.

## Where to see what was sent

The last summary sent (or tried) is kept as it was sent in
`rosmarops-usage-last.json`, in the data subfolder of your reports folder (on
Windows, `%USERPROFILE%\.rosmarops\reports\data\rosmarops-usage-last.json`).
Every send is listed in `rosmarops-sends.log`, next to it, as
`rosmarops-usage.v1`. A send that fails is not retried; the report and the
check are the same with or without it.

## What the server keeps

The summaries are kept for 400 days and are not linked to any account or
space.

## Where the code is

- `internal/usage`: `Build`, the only function that decides what is sent, and
  its check against the `usage.v1` schema (`schemas/usage.v1.schema.json`, the
  same file as the server's);
- `internal/spacenet`, `SendUsage`: the one send, to app.rosmarops.com, only
  when the state records usage statistics on and the notice shown
  (`notice_shown_at`, or a «yes» to the earlier question);
- `cmd/rosmarops/cmd_usage.go`: the notice, the `rosmarops usage` command
  and the files above.
