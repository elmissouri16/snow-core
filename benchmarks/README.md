# Snow vs Codex agent benchmarks

`../scripts/agent_bench.py` runs the same task prompts against Snow and Codex
in isolated workspace copies. It records:

- success/failure from both the agent exit code and the task verifier;
- wall-clock time;
- user/system CPU time and maximum resident memory when `/usr/bin/time` is available;
- token/cache usage parsed from Snow/Codex JSONL events;
- stdout/stderr logs for failed runs (and all logs when `--keep-workspaces` is used).

## Run

Use a model available to both clients and authenticate both clients first:

```sh
python3 scripts/agent_bench.py \
  --tasks benchmarks/tasks.example.json \
  --model gpt-5.4-mini \
  --provider chatgpt \
  --repetitions 3 \
  --results benchmarks/results.json \
  --keep-workspaces
```

Preview commands without running agents:

```sh
python3 scripts/agent_bench.py \
  --tasks benchmarks/tasks.example.json \
  --model gpt-5.4-mini \
  --dry-run
```

The example suite covers exact file creation, nested directories, JSON and
CSV/JSONL serialization, repository inspection, Python implementations and
unit tests, shell scripting, and standalone Go programs. The runner randomizes
agent/task order with
`--seed` to reduce warm-cache and time-of-day bias. Keep task prompts identical
and make verifiers deterministic. For coding tasks, use an isolated fixture or
copied repository and verify with a specific test command. `--sandbox
workspace-write` is used for Codex and Snow runs with `--permission allow`, so
only run trusted task files in disposable workspaces.

The runner defaults to the common capability profile
`read,write,edit,bash,grep,glob`. Snow enforces this profile with its `--tools`
allowlist; Codex has no equivalent per-tool CLI allowlist, so the runner uses
its workspace-write sandbox, ignores user config/rules, and gives both agents
the same no-network/no-delegation policy. This equalizes capabilities and
optional extensions, but does not make the underlying tool implementations
identical.

Results are JSON for later analysis. Compare `summary[].success_rate` first,
then p50/p95 wall time, CPU/RSS, and token totals. Do not compare one-off runs;
use multiple repetitions and report the model/provider/version, capability
profile, and seed.

## Compare a Snow setting

`--snow-variant NAME=CONFIG` runs Snow against itself, once per config file.
`finish-check/` measures the `finish_check` setting with eight small changes
whose hidden tests the agent never sees:

```sh
python3 scripts/agent_bench.py \
  --tasks benchmarks/finish-check/tasks.json \
  --repo benchmarks/finish-check/workspace \
  --snow-variant off=benchmarks/finish-check/off.json \
  --snow-variant on=benchmarks/finish-check/on.json \
  --provider opencode-go --model deepseek-v4.1-flash --repetitions 3 --jobs 4 \
  --results build/evidence/finish-check.json
```

`--jobs` runs several at once; timings are then not comparable. In the December
2026 runs with `deepseek-v4.1-flash`, the model always ran a command after its
last edit, so the check never triggered and showed no benefit. It stays off by
default.

`reference/` holds solutions that pass every hidden test; overlay it on a copy of
`workspace/` to check the tests themselves.

## Codebase lookups

`codebase-lookup/` has six investigations and two multi-file edits on Snow's own
source at commit `4e0a909`. Expected answers were computed from the syntax tree.
Export the workspace first:

```sh
work="$(mktemp -d)"
git archive 4e0a909 go.mod go.sum cmd internal pkg | tar -x -C "$work"
python3 scripts/agent_bench.py --tasks benchmarks/codebase-lookup/tasks.json --repo "$work" \
  --snow-variant NAME=CONFIG --provider opencode-go --model deepseek-v4.1-flash \
  --repetitions 3 --jobs 3 --results build/evidence/codebase-lookup.json
```

Agents run with your permissions and can leave their workspace. The runner gives
each workspace its own Git root and refuses `--workspaces` inside a repository,
but that is not containment.

### Code mode, December 2026: not adopted

A `run_script` tool let the model call `read`, `grep` and `glob` from JavaScript
and see only the printed result. With `deepseek-v4.1-flash`, 24 runs per setting:

| Setting | Passed | Tokens per run | Cost per run | Seconds per run |
|---|---|---|---|---|
| Normal | 23/24 | 80,721 | $0.0033 | 38.0 |
| Scripts beside direct tools | 21/24 | 89,092 | $0.0039 | 39.0 |
| Scripts only for lookups | 23/24 | 88,174 | $0.0039 | 46.2 |

The target was 15% fewer tokens than normal. Bash can already search and filter
in one call. A setup with many MCP tools was not tested.

## Shell sandbox, December 2026

The finish-check and codebase-lookup tasks, once each in `ask` mode with
`deepseek-v4.1-flash`. A driver approved requests, choosing **Allow this scope**
whenever it was offered, and refused requests to leave the sandbox.

| Setting | Passed | Approvals asked | For shell commands | Asked to leave the sandbox |
|---|---|---|---|---|
| Sandbox off | 16/16 | 121 | 103 | not applicable |
| Sandbox on | 15/16 | 17 | 0 | 0 |

The target was half the approvals with no fewer passes. Approvals fell 86%. The
passes missed by one: `versions` returned a wrong answer with the sandbox on. It
also failed in earlier runs without a sandbox, so one run each cannot show
whether the sandbox mattered. These tasks need no packages or network, so they
say nothing about how often real work asks to leave.
