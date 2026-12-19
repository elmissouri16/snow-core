# Maintaining Snow

Start with the [agent working guide](../AGENTS.md) before changing code.
This index collects architecture, release procedures, and design history;
[the documentation index](README.md) covers using and integrating Snow.

## Maintainer guides

- [Repository layout](repository-layout.md) — researched Go layout decisions,
  source ownership, stable import paths, and maintenance commands.
- [Design plans](design/README.md) — indexed UI handoffs and design history.
- [Architecture and roadmap](architecture.md) — package boundaries,
  interfaces, decisions, phased roadmap, verification, and open risks.
- [Agent working guide](../AGENTS.md) — repository-specific coding rules,
  security constraints, and verification commands.
- [Node SDK](node-sdk.md) — JS/TS subprocess integration, local package build,
  generated protocol declarations, and Node verification.
- [Web frontend development](web-frontend.md) — pinned React/Vite tooling,
  embedded assets, standalone workbench, verification, and migration boundaries.
- [Release policy](releases.md) — alpha versioning, CI gates, artifacts,
  checksums, and rollback.
- [Security reporting](../SECURITY.md) — private vulnerability disclosure and
  supported-release policy.
- [Documentation style guide](style-guide.md) — writing and formatting
  conventions for documentation contributors.
- [Documentation site](pages.md) — GitHub Pages enablement, staging, deployment,
  validation, and troubleshooting.

## Internals and design history

- [Web manager implementation plan](web-manager-implementation-plan.md) —
  single-host manager over decoupled Snow RPC workers, DeepSeek Harness research,
  remote-access security, UX specifications, and phased implementation gates.
  Local management and explicit runtime execution are implemented; private remote
  deployment remains planned. Start with the [commit checkpoint and remaining
  work](web-manager-implementation-plan.md#commit-checkpoint-and-remaining-work)
  rather than treating historical phase descriptions as current availability.
- [Lazy MCP connection plan](lazy-mcp-implementation-plan.md): connection lifecycle
  and catalog design. Current setup is documented in [MCP](mcp.md).
- [Retired plugin language research](https://github.com/elmissouri16/snow-core/blob/8839ea0/docs/plugin-js-python-research.md):
  historical record for removed authoring SDKs and examples.
- [Session storage internals](session-storage-internals.md) — SQLite driver,
  schema, migrations, append-only branches, projections, and durable child data.
- [ChatGPT authentication research](chatgpt-auth-research.md) — repository-only
  provider provenance and compatibility comparisons.
- [TUI responsiveness](tui-performance.md) — Bubble Tea rendering and
  performance implementation guidance.
- [Performance regression guard](performance.md) — deterministic allocation
  ceilings, local commands, CI policy, and benchmark review procedure.
- [Runtime performance measurements](runtime-fixes-performance.md) — checkpoint,
  terminal preview, and process capture before/after results and RAM tradeoffs.
- [Code audit and remediation record](code-audit.md) — repository-wide 2026 bug,
  security, lifecycle, and maintainability findings with closure evidence.
- [Codex Plan Mode and Goals research](codex-plan-mode-and-goals.md) — source
  research and design comparison; users should start with [Plan Mode](plan-mode.md)
  and [Goals](goals.md).
- [Subagent implementation plan](subagents-implementation-plan.md) — historical
  research and phased implementation record; current behavior is documented in
  [Subagents](subagents.md).

## Canonical ownership

To reduce drift, use these documents as the primary references:

| Subject | Canonical document |
|---|---|
| Installation and first run | [`getting-started.md`](getting-started.md) |
| Project overview and contributor entry point | [`README.md`](../README.md) |
| TUI/CLI operation | [`using-snow.md`](using-snow.md) |
| Provider setup | [`providers.md`](providers.md) |
| Runtime configuration | [`configuration.md`](configuration.md) |
| Go embedding quickstart | [`sdk.md`](sdk.md) |
| Complete Go SDK behavior | [`sdk-reference.md`](sdk-reference.md) |
| Node JS/TS SDK usage and development | [`node-sdk.md`](node-sdk.md) and `sdk/node` |
| Foreign-process control | [`rpc.md`](rpc.md) |
| Code editors over ACP | [`editors.md`](editors.md) and `internal/acp` |
| JavaScript extension API | [`plugin-extensions.md`](plugin-extensions.md) and `pkg/plugin` |
| Branch-aware JS workflows, restrictions, lifecycle, and reload | [`plugin-workflows.md`](plugin-workflows.md) |
| JS fixture format and generated test guide | [`scaffold/fixtures.md`](../internal/plugin/javascript/scaffold/fixtures.md) |
| Go plugin contract | [`plugins.md`](plugins.md) and `pkg/plugin` |
| ChatGPT/Codex authentication | [`chatgpt-auth.md`](chatgpt-auth.md) |
| ChatGPT adapter provenance | [`chatgpt-auth-research.md`](chatgpt-auth-research.md) |
| Lazy MCP implementation | [Connection plan](lazy-mcp-implementation-plan.md) |
| Safety model and privilege boundaries | [`security.md`](security.md) |
| Vulnerability disclosure | [`SECURITY.md`](../SECURITY.md) |
| Alpha versioning and distribution | [`releases.md`](releases.md) |
| User session workflows | [`sessions.md`](sessions.md) |
| SQLite session implementation | [`session-storage-internals.md`](session-storage-internals.md) |
| GitHub Pages publication | [`pages.md`](pages.md) |
| Performance allocation gates | [`performance.md`](performance.md) |
| Feature-specific behavior | The matching guide in this directory |
| Contributor workflow and must-load repository rules | [`AGENTS.md`](../AGENTS.md) |
| Web frontend tooling, generated assets, and rendering ownership | [`web-frontend.md`](web-frontend.md) |
| Repository layout and source placement conventions | [`repository-layout.md`](repository-layout.md) |
| Package architecture, dependency direction, and roadmap | [`docs/architecture.md`](architecture.md) |
| Current implementation details | Source code and tests |

## Plugin documentation snapshot

`internal/plugindocs/resources/` embeds canonical plugin guides, declarations,
and examples for the deferred read-only `snow_plugin_docs` tool. Canonical
sources remain authoritative; do not edit generated copies under
`resources/docs`, `resources/api`, or `resources/examples`.

After changing a bundled source, run:

```sh
python3 internal/plugindocs/scripts/sync_resources.py
python3 internal/plugindocs/scripts/sync_resources.py --check
python3 -m unittest scripts.tests.test_plugin_docs -v
```

The source/hash manifest and normal Python tests detect drift across all 66
synchronized files. Review handwritten `resources/GUIDE.md`, the capability
matrix, and the example selector when supported behavior changes. The guide
includes both creation and conservative existing-package update workflows.
The sync script is maintainer-only tooling, not a runtime resource; it never
executes examples or enables plugins. Stale generated files require explicit
review/removal. See `internal/plugindocs/README.md` for bundle maintenance.

The old built-in plugin-builder skill is removed without an alias or skill-policy
migration. References are controlled by the tool allowlist, not `--no-skills`
or `--no-plugins`. Keep runtime registration metadata, loaded inventory, and
offline examples distinct in docs and tests. Canonical user behavior is in
[Plugin authoring references](plugins.md#plugin-authoring-references).

## Related documents

- [Documentation index](README.md)
- [Documentation style guide](style-guide.md)
