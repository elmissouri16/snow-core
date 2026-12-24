# Long-task benchmark

Two tasks long enough to force compaction, for comparing Snow builds. It calls a
real provider through OpenCode Go and costs money, so it is run by hand.

| Task | What it does | Passes when |
|---|---|---|
| `bughunt` | Snow's own source with six planted bugs, fixed over five turns in one session, reported by symptom only | all six hidden tests pass, each fix is logged in `FIXES.md`, and the first fix is recalled without reading the log |
| `fleet` | One turn: 14 files with one defect each, checked through a background server | all 14 pass the server, each change is commented, `legacy.py` is untouched, and the server was started once |

A local proxy reports a small context window (32,000 tokens for `bughunt`,
40,000 for `fleet`), rejects requests that clearly exceed it, and totals the
provider's token usage.

```sh
go build -o /tmp/snow-new ./cmd/snow
python3 -B benchmarks/long-task/run.py \
  --snow old=/path/to/old/snow --snow new=/tmp/snow-new --reps 3
```

`--window N` replaces both windows. Each result also has the largest request
(`peak`), the cost of compaction summaries (`summary_*`), and an estimate of tool
output already returned before a compaction (`reread_tokens`).

Results go to `build/evidence/long-task.jsonl`, one line per run; `--work` keeps
the workspaces and event logs. It needs Go, Python 3.9 or later, `git`, `tar`,
and a logged-in `~/.snow/auth.json`.

Agents run with your permissions and can leave their workspace. The planted bugs
apply to the commit named in `bugs.py`; the runner exports that commit, so later
changes to the repository do not affect the task.
