# Changelog

Notable user-visible changes to Snow are recorded here. Alpha release notes may
also include the generated GitHub comparison for the tagged commit.

## [Unreleased]

## [0.1.0-alpha.13] - 2026-12-25

This alpha is about finishing long tasks. Compaction, output limits, dropped
connections and provider errors end far fewer turns early, more of each request
is served from the provider's prompt cache, and the terminal is easier to read.

It remains an alpha: APIs, configuration, and stored formats may still change.

### Before upgrading

- Subagents no longer receive the parent conversation unless `fork_turns` asks
  for it. Set it if your SDK, RPC or plugin code relied on the old behavior.
- `tool_history_budget_percent` now defaults to `50` instead of `20`. A config
  file that already sets it keeps its value.

### Added

- A line starting with `!` runs a shell command yourself and shares its output
  with the agent.
- You can save an exact command, or `write` and `edit`, for a project so it
  stops asking, or deny a call and tell the agent what to do instead.
- `grep` can return context lines around matches or only the matching file paths.
  It now prints each path once above its matches, and a long `glob` listing is
  grouped by directory. Plugins still receive `path:line: text`.

### Changed

- The session list for `snow resume` appears sooner in a project with many
  sessions: Snow saves what it read and reopens only sessions that changed.
- Automatic compaction during a task asks for its summary as a continuation of
  the conversation, so the provider's prompt cache covers most of that request.
- A long `bash` or `process_logs` result kept as an artifact shows mostly its end,
  where errors and summaries are.
- Skill descriptions are shortened in the skill list, and skill names are listed
  in one tool schema instead of three.
- Print and JSON modes no longer offer `ask_user`, which nothing could answer.
- The terminal approval card shows the change a `write` or `edit` would make,
  and a shell command in full instead of one cut-off line.
- The built-in system prompt now gives working guidance, and requests tell the
  model its working directory, operating system, date, Git branch, and name.
- The terminal subagent inspector stops the selected child with `x` and shows
  tokens and estimated cost per child and in total.
- Older tool results are no longer shortened in later requests, which kept
  breaking the provider's prompt cache. Only compaction replaces them.
- The terminal transcript is easier to scan. Blocks are separated by a blank
  line and indented, your messages have an accent bar on a quieter background,
  and each tool call is one row with only its status mark colored. `read`,
  `grep`, and `glob` show a count instead of their output.
- Themes have a `code` color for inline code and code blocks, which were drawn
  in the warning color.
- MCP servers connect in parallel, so startup waits for the slowest one instead
  of all of them in turn.

### Fixed

- Resuming a session keeps the provider's prompt cache: loaded tools, shortened
  results and the environment facts are now stored with the session.
- A compacted session knows its context size again after a resume.
- Compaction no longer reports that nothing can be compacted when a large
  earlier turn can be cut, which could block a goal.
- Compaction checkpoints no longer list successful file reads as failures.
- Compaction no longer frees almost nothing and runs again at once when most of
  the context is in a recent turn.
- A model that runs tools and then returns nothing is now asked once to finish
  instead of ending the task there.
- A used-up usage limit now fails at once and shows the provider's message, with
  the reset time, instead of retrying for minutes.
- A request the provider rejects as too large no longer ends the turn when there
  is nothing older to compact. Large recent tool results are shortened and it is
  sent again.
- A task on a model whose provider reports no context window is now compacted
  automatically, assuming a 128,000-token window.
- An unfinished plan and running background processes are recorded in the
  compaction checkpoint, so a long task does not lose track of them.
- A second compaction no longer brings back an older summary and drop the
  messages after it, including your latest request.
- After compaction the agent no longer believes you asked it to stop, which made
  it report earlier work and skip your latest request.
- Snow starts when a saved provider, model, reasoning effort, or subagent
  selection no longer works. It uses another one for that run and says so.
  Choices made with flags or SDK options are still rejected.
- A long task can be compacted after earlier turns, instead of failing with
  `prompt is too long`. Your messages survive compaction word for word, the
  summary is asked for explicitly, a cut-off summary is retried, and overflow can
  be recovered more than once in a turn.
- `glob` and `grep` understand `{a,b}` patterns, search nested `build`, `dist`,
  `vendor`, and `coverage` directories, and print paths that `read` accepts.
- OpenCode Go connection failures, server errors inside a stream, and more
  context-overflow wordings are recognized and retried or recovered. Tool calls
  finished with `stop` now run.
- Resuming a session no longer rewrites `<`, `>`, and `&` in earlier tool calls.
- The tools that read spilled tool results are always available.
- Tools loaded on demand stay loaded for the session, so a new message no longer
  reshuffles the tool list and loses the prompt cache.
- `CLAUDE.md` is read where there is no `AGENTS.md`, and instruction files in
  subdirectories apply once Snow works there.
- A model without vision gets a note instead of a tool's image, rather than every
  later request failing. Chat Completions receives tool images, and a large MCP
  image no longer removes the text after it.
- An MCP call with no response after ten minutes returns an error.
- A large write cut off by the output limit is told to split the work and gets
  more attempts, a reply with only reasoning is asked again, and answers cut off
  by provider resources or content filters are no longer treated as complete.
- Cache writes reported by OpenAI are counted, and `openai-compatible` requests
  to `api.openai.com` send a prompt cache key.
- A turn no longer ends after two refused shell commands. The refusal names what
  could not be checked and suggests another approach, and the model gets more
  attempts.
- A subagent result cut at the size limit says it was cut.
- In the TUI, subagents that finish after the main turn ended start a turn that
  uses their results.
- `read` numbers its lines and returns a long file in pages, instead of the model
  seeing only the start and end.
- `edit` accepts differences in trailing whitespace and line endings, and shows
  the closest lines when it finds no match.
- DeepSeek models on OpenAI-compatible Chat Completions, including OpenCode Go,
  receive their earlier reasoning back, as DeepSeek asks. They take fewer
  requests to finish a task, and the context display counts the reasoning.
- A connection that drops during an answer is retried instead of ending the turn
  with `SSE line exceeds limit or is unreadable`. This affected OpenCode Go,
  OpenCode Zen, and OpenAI-compatible providers, and sometimes ChatGPT.
- A failed or interrupted subagent no longer returns the parent's answer, or its
  own answer to an earlier task, as its result. Failed tasks are labeled.
- `spawn_agent` shows the model each configured role with its description, and
  accepts the `xhigh`, `max`, and `ultra` reasoning efforts.
- A shell command that times out or is cancelled returns what it had printed,
  and capped output keeps its end as well as its start.
- A response cut off by the model's output limit is continued, up to three times,
  instead of ending the turn as if finished.
- The model reads new tool results up to the inline limit (16 KiB by default).
  Results over 8 KiB were cut to about 5 KiB before it saw them.

### Known limitations

- Alpha binaries are not code-signed or notarized.
- Loading a tool for the first time, editing the root `AGENTS.md` and compaction
  each still cost a prompt cache miss.

## [0.1.0-alpha.12] - 2026-12-20

This alpha fixes OpenCode Go's model list and makes Snow quicker to start,
resume, and wait for long commands. If you use OpenCode Go, upgrade: earlier
versions can no longer read its current list, so new models are missing and a
new installation cannot turn on thinking.

There is nothing to do before upgrading. It remains an alpha: APIs,
configuration, and stored formats may still change.

### Added

- The `/resume` and `/sessions` panel shows when each conversation was last
  active, such as `6h ago`, and the exact date and time of the selected one.

### Changed

- The first `/resume` or `/sessions` in a project opens about 6 times faster. In
  a project with 115 saved conversations it went from 3.0 to 0.46 seconds.
- Resuming a long conversation is faster, and turns in it no longer recount the
  whole history. The first time each older conversation is opened, Snow adds two
  small indexes to it, so that one opening is no faster than before.
- Snow starts faster. Loading the program itself takes about 35 instead of 57
  milliseconds, and with ChatGPT or OpenCode Go it no longer waits for the
  provider's model list when it saved one in the last 7 days: it starts with
  that list and updates it in the background. Snow still waits when the saved
  list does not contain your selected model and thinking level.
- Snow waits for results instead of guessing how long they take.
  `process_logs` can wait up to 10 minutes for a command to finish or for a
  chosen text to appear, and the model is told to use that instead of `sleep`.
  Waiting for all subagents lasts at least 2 minutes unless they finish sooner.
  Sending a message ends either wait at once, so Snow reads it right away.

### Fixed

- OpenCode Go's current model list loads again, with each model's thinking
  levels. A change in its format made Snow keep an old or built-in list.

## [0.1.0-alpha.11] - 2026-12-19

This alpha makes Snow feel faster and runs it in more places. Answers are
formatted while they stream, file search and file changes take a fraction of
the time, and long conversations reopen two to three times faster. `snow acp`
runs Snow inside code editors, `/rewind` undoes Snow's file changes, and macOS
gets an optional sandbox for shell commands.

Before upgrading:

- Named ChatGPT accounts are gone. If you used one, run `snow login chatgpt`.
- Source builds need Go 1.27.5. The published binaries do not need Go.
- `webfetch` no longer imitates Chrome, so some sites may refuse it.

This release also stops encoded control characters in a model's answer from
reaching the terminal. It remains an alpha: APIs, configuration, and stored
formats may still change.

### Added

- `snow acp` runs Snow inside code editors that support the Agent Client
  Protocol, such as Zed and JetBrains IDEs. The editor shows live replies,
  thinking, tool activity, diffs, the to-do list, approvals, question forms, and
  subagents. Snow can use the editor's unsaved text, file saving, terminal, and
  MCP servers. Saved conversations can be reopened, copied, renamed, and
  deleted. See [Code editors](docs/editors.md).
- MCP servers that offer only the older SSE transport work with
  `"transport": "sse"`.
- Optional `sandbox` setting for macOS. Shell commands can then write only to
  the project and temporary folders, cannot read known credentials, and have no
  internet access, so `ask` mode runs them without a prompt. A command that
  needs more must give a reason and be approved, in `allow` mode too. No virtual
  machine is involved. Off by default.
- `/rewind` undoes file changes made by Snow's `write` and `edit` tools since a
  chosen turn, with a preview first. Files changed by anything else are kept,
  and a rewind can be undone. RPC clients get `file_rewind_list`,
  `file_rewind_preview`, and `file_rewind_commit`. Originals are stored
  privately under `SNOW_HOME/file-history` until the session is deleted.
- Optional `finish_check` setting. When a turn would end with file changes that
  no successful command followed, Snow asks the model once to check its work
  against the request. Off by default.
- A manager-wide projects folder. Adding a workspace by name alone creates
  that folder under it (default `~/snow-projects`, changeable under Settings →
  Workspaces), the host-folder browser opens there, and the create/clone
  operations propose it as the parent. Absolute paths keep meaning an existing
  folder you chose.
- Sign in to providers from the Web Manager. An activated conversation's
  **Accounts & sign-in…** panel (also `/login`, `/logout`, and the **Sign in…**
  button on a login-required error) lists provider credential status, runs
  ChatGPT device-code sign-in from any paired device, offers browser OAuth and
  API-key entry on the local URL only, polls until the provider confirms, and
  signs out. Sign-in runs inside the project's worker; tokens stay on the host.
- Press Enter to send from the Web composer on keyboard devices, matching the
  TUI; Shift+Enter inserts a newline and Ctrl/⌘+Enter still sends everywhere.
- Web composer commands `/mcp` (MCP server status dialog), `/help` (the command
  palette), `/skills` (the `$` skill picker), `/fork` (the Versions dialog),
  `/agent` (a read-only live subagent inspector that refreshes while children
  run), and `/init` (the worker-composed AGENTS.md initialization turn through
  the ordinary prompt and permission path). `/plugins` and `/debug` explain the
  managed worker policy instead of being absent.

- Enable configured MCP servers and bounded model-directed subagents in
  explicitly activated Web Manager conversations. MCP and shell-capable child
  operations use the existing session permission broker and browser approval
  cards; plugins and browser-side MCP/subagent configuration remain disabled.
  Existing remembered Web workspace trust is revoked once so the expanded
  OS-privileged activation disclosure must be reviewed explicitly.

### Fixed

- Encoded control characters in a model's answer no longer reach the terminal,
  where they could act as terminal commands. Upgrading is recommended.
- The terminal no longer drops HTML-like text such as `<Header />` from finished
  answers, and formats answers whose only Markdown is bold text, a numbered
  list, or a compact table.
- Starting several Snow processes in one project at the same moment no longer
  fails now and then with `database is locked`.
- Snow now stops a turn that keeps repeating earlier tool calls with the same
  results, after reminding the model twice. Alternating calls, and re-reading
  files that compaction just dropped, could previously run without limit
  (BUG-275). Send a message to continue a stopped turn.
- Source builds work again on machines without a warm module cache: Snow no
  longer depends on the deleted `github.com/enetx` modules.
- Response preferences (thinking level, Plan-mode thinking, reasoning summary,
  text verbosity) are now saved with the conversation and restored when it is
  reopened, so the Web composer's **Thinking** choice no longer resets after
  the worker or manager restarts. An explicit flag such as `--thinking` still
  wins for its run. Sessions migrate to schema version 13.
- Lazily loaded Web pages (Activity, Organize workspaces) no longer report
  themselves ready while only their loading placeholder is on screen; the
  readiness marker now commits together with the page content.
- A sent Web message now shows its text attachments right away, as
  collapsible files under the typed text. The live transcript projected only
  the typed text, so files attached alongside it did not appear until the
  conversation was reopened; the live and saved projections now agree, and
  image attachments show only their thumbnails, never an "Attachment: …
  [Image]" label.
- Streamed answers no longer end up with duplicated fragments. The fade-in on
  newly streamed text split React-owned text nodes, which could duplicate
  phrases when a paragraph re-rendered mid-stream; the block that grew is now
  animated without touching its nodes.
- Changing the thinking level (or any other request that settles within a
  glance) no longer flickers the Web composer: the busy status line waits
  250 ms before expanding the footer, and controls that are disabled only
  momentarily never dim.
- The Web composer's `$`, `/`, and `@` suggestion popup can be scrolled with the
  mouse wheel or touch again; it no longer snaps back to the selected row on
  every scroll, and hovering a row moves the selection without moving the list
  (BUG-272).
- Admit cross-site top-level navigations to the Web Manager (a typed URL,
  bookmark, or link from another site) instead of answering "Cross-site
  request rejected"; cross-site fetches, embeds, and forms stay rejected.
- A runtime that started on the placeholder model `default` because no catalog
  was reachable now resolves the configured model after a sign-in instead of
  rejecting every prompt until a manual `/model` selection.
- Restore each Web Manager conversation's selected provider/model after an
  explicit reopen or manager restart without changing operator host defaults.

### Removed

- Named ChatGPT accounts. `/account`, `--account`, `--account-fallback`,
  `snow accounts`, `snow auth use`, the `chatgpt_accounts` configuration block,
  and `chatgpt/account/NAME` credentials are gone; Snow keeps one ChatGPT
  account per host. A previously saved named credential is ignored: run
  `snow login chatgpt` (or sign in from the Web Manager) to use that account.

### Changed

- Answers, thinking, and plans in the terminal are formatted while they stream
  instead of showing Markdown syntax until they finish. Half-typed emphasis,
  code, links, and tables are tidied as they arrive, and the Web Manager does
  the same for the answer being written. One unfinished list, table, or code
  block larger than 16 KB stays plain until it ends.
- Headings in the terminal use color, bold, and underline instead of `#` marks,
  and line breaks inside a paragraph are kept.
- File search, file changes, and reopening long conversations are faster. In
  local measurements on an Apple M3 Pro, `glob` is about 6 times faster, `grep`
  3 to 7 times, `write` and `edit` 7 to 8 times, and reopening conversations
  with more than 5,000 messages 2 to 3 times. Search results are unchanged,
  except that `glob` now also lists files Snow has no permission to read.
- On macOS, `write` and `edit` use a write barrier instead of waiting for the
  drive to empty its own cache. A crash or sudden power loss still leaves either
  the whole old file or the whole new one, but power loss can undo the newest
  changes. See
  [file protection](docs/security.md#protect-files-and-processes).
- Settings in the Web Manager is shorter and plainer. Model defaults are one
  control per setting (pick a value or leave it on Inherit) instead of an
  operation picker per row; provider status is a single check; each workspace
  row carries its own Skills toggle, Forget trust and remove actions; the
  Projects folder field has a Browse button that opens the host folder picker;
  and the explanatory paragraphs, CLI instructions and access-boundary notes
  are gone. The folder picker is now part of the shell, so it works from
  Settings on any page.
- Removing a workspace from the Web Manager is one dialog: **Remove
  workspace…** in the workspace menu (and × beside each workspace under
  Settings → Workspaces) confirms in place, closes a live session when you
  tick the box, keeps files and saved sessions on disk, and reports errors
  inline instead of a bare error page. Adding one now focuses the folder field
  as soon as the form appears.
- The Web composer toolbar is tidier: the **+** menu now holds "Attach images
  or files" alongside project files and installed skills, so the separate
  paperclip is gone; Goal uses a target glyph; and Compact context moved next
  to the context-usage ring with a clearer compress glyph.
- The Web composer's permission shield now shows the session policy in the
  icon itself (a green check for Allow, a red cross for Deny, an amber mark
  for Ask), so the state stays visible at widths where its label collapses.
- Clicks in the Web Manager answer instantly: every button and list row has a
  pressed state, a clicked sidebar session is highlighted with a spinner until
  its conversation is open, a slim progress bar appears for any navigation
  that takes longer than a glance, and a live control that is waiting on the
  worker (close, permission decisions, edits) shows progress in place instead
  of going dead.
- Web Manager streaming is smoother and far cheaper for long conversations:
  snapshot frames now arrive every 40 ms instead of 75 ms, and each frame
  abbreviates messages and tool activities the connection already delivered,
  so an answer streamed into an 82-message conversation moves about 44 KB on
  the wire instead of 631 KB while transcript rows that did not change skip
  re-rendering. The server-side Markdown cache now holds a whole bounded
  conversation instead of 64 entries.
- The composer toolbar stays on one row in a desktop window beside the
  sidebar: at medium widths the mode, permission, and thinking chips collapse
  to icons or short forms and the model name is ellipsized, as in ChatGPT.
- Message actions (edit & resend, use as new prompt, regenerate, copy) are
  icon buttons with tooltips and screen-reader labels, revealed on hover like
  the ChatGPT and Claude action rows, instead of text buttons.
- Canvas: when the agent writes or edits a file, a pane opens beside the chat
  on that file, keeps it current while the turn runs, and tabs the files
  touched this session; `/canvas` and the conversation menu open it, and
  "Open on edits" can turn the automatic behavior off. It is read-only and
  reuses the inspector's bounded file reads; touched files come only from the
  public result text of the write and edit tools.
- A "files changed" card under each turn's tool rows (after the DeepSeek
  Harness deliverables card) lists the files that turn wrote or edited and
  opens them in the canvas.
- Find in conversation: a search bar over the transcript (menu, `/find`, or
  ⌘/Ctrl+F in the chat) with highlighted matches, a match counter, and
  next/previous navigation.
- Streamed answer text fades in batch by batch instead of popping.
- The Web conversation shows what the model is doing while a turn runs:
  "Thinking…" with animated dots and elapsed seconds while the model reasons,
  "Reading a file…", "Running a command…" and similar labels during tool calls,
  "Writing…" while the answer streams, and a "Thought for 12s" note once
  reasoning ends. Reasoning text and tool arguments stay on the host, as
  before; only the state is projected.
- Provider error banners show the provider's human-readable message instead of
  a raw JSON body, and an invalid API key offers the Sign in… button.
- The row of panel launcher buttons above the transcript is hidden when the
  conversation menu already lists those panels; inline goal, compaction, and
  steering status still appears there.
- A trusted workspace's start panel folds its privilege disclosure under
  "What starting does", keeping the phone layout compact; an untrusted
  workspace still shows it in full next to the trust checkbox.
- `webfetch` uses Go's standard HTTP client instead of the Surf browser-
  impersonation library, whose upstream modules were deleted. Address, redirect,
  TLS, time, and size protections are unchanged, but requests no longer look like
  Chrome, so sites that admit only real browsers may refuse them.
- Update `golang.org/x/net` to v0.65.0 for the HTML parsing advisories
  GO-2026-6860 and GO-2026-6866, and `github.com/klauspost/compress` to v1.20.2
  for GO-2026-6865.
- Require Go 1.27.5, which carries the fixes for
  the standard-library `net/http`, `html/template`, `crypto/tls`, `crypto/x509`,
  `mime/multipart`, and `os` advisories that `govulncheck` reported against the
  1.27rc3 toolchain. Source builds now need the patched toolchain.
- Compress the Web Manager live event stream per frame when the browser
  accepts gzip. Each frame is a full public snapshot, so a 300-token answer
  drops from about 1.1 MB of frames to about 26 KB at the same 75 ms cadence,
  which keeps streaming responsive for phones on the LAN. The documented
  responsiveness targets and measurements are in `docs/performance.md`.
- Serve Web Manager scripts and stylesheets gzip-compressed with content-hash
  ETags and `Cache-Control: no-cache`, so repeat page loads revalidate with
  304 responses instead of re-downloading about a megabyte of assets. Pages
  themselves remain `no-store`. The React bundle is now built as a fully
  minified application bundle (about 630 KB, 185 KB gzip) instead of an
  unminified 860 KB library-mode output, and the Activity and Organization
  pages load on demand as separate hashed chunks served from the embedded
  generated tree.
- Activation adopts the text still in the start-session field even if an
  input event was missed, so a draft is never dropped on **Start session**.
- Disable the OpenCode Zen provider because its models are restricted to
  OpenCode clients. Fresh configurations now default to authenticated OpenCode
  Go; existing Zen selections fail explicitly instead of silently rerouting.

## [0.1.0-alpha.10] - 2026-09-17

This is Snow's largest alpha update since the initial launch. It adds an
opt-in, authenticated local Web Manager preview, expands the additive RPC v1
control surface for managed clients, and hardens append-only session continuity,
public history, goals, compaction, and skill-scoped execution. The terminal
interface remains available, and the public installer and three-member archive
shape are unchanged from alpha.9.

### Added

- Add `snow --mode web`, an authenticated local browser manager for registering
  host projects, passively browsing bounded saved-session history, and explicitly
  starting RPC-backed conversations. Merely starting or browsing the manager
  does not initialize an agent, provider, project configuration, plugin, MCP
  server, or session runtime.
- Add a responsive conversation workspace with sanitized Markdown and plan
  rendering, public tool activity, models and session-local reasoning, Default
  and Plan controls, usage/context indicators, questions and approvals, Stop,
  bounded attachments, `@` project-file references, and `$` installed-skill
  suggestions. Browsing or selecting a suggestion sends nothing and activates
  no skill; selection only inserts the reference into the draft.
- Add serial **Queue next**, native steering, **Edit & resend**, **Regenerate**,
  and owned manual compaction. Unsent queued work survives cancellation or
  failure for explicit review and is never replayed automatically.
- Add manager views for files and Git changes, Activity, workspace and
  conversation labels/pins/archive, branch versions, public-history preview,
  branch rename/fork, detached conversations, and two-minute single-use Restore.
  These history operations preserve exact append-only records and do not undo
  working-tree or command side effects.
- Add explicit browser Thread Goal runs with optional token budgets, exact
  session/branch/tip admission, whole-run Stop, and durable deferred state.
  Also add bounded managed-process list/log/Stop controls using opaque handles
  instead of exposing operating-system process IDs.
- Add reviewed host project creation and anonymous HTTPS clone operations.
  Destinations must be new, registration is a separate step, and neither
  operation automatically activates an agent runtime.
- Add durable, origin-scoped browser pairing, inventory and targeted revocation;
  remembered activation consent for an exact registered workspace; host provider
  status and future-worker defaults; and bounded manager organization controls.
- Add `--rpc-startup catalog` for runtime-free saved-session, public-history,
  public-tool-result, and user-image reads, plus `--rpc-startup control` for
  bounded host defaults, provider status, API-key mutation, inactive-session
  deletion, and project creation/clone without constructing an agent runtime.
- Expand capability-gated RPC v1 controls for model discovery and selection,
  session reasoning, Queue next, owned goals and compaction, managed steering,
  process management, message edit/regenerate, branch versions and restore,
  history controls, durable images, and explicit public-history projections.
- Add dependency-light `pkg/agentclient/rpc` and `pkg/agentclient/process`
  packages for bounded JSONL RPC over an owned connection and supervised Snow
  subprocesses without invoking a shell.

### Changed

- Persist provider-only goal, mode, plugin, and steering context beside its
  owning assistant response. Retry, resume, forks, hydration, cached prefixes,
  and compaction now retain exact provider continuity while normal history,
  RPC, SDK, TUI, catalog, Web Manager, logs, and summaries continue to omit it.
- Make public tool-result provenance explicit. Browser and other security-
  sensitive consumers can use bounded `tool_result`, `public_tool_result`, or
  `messages_page` data marked public at execution time instead of treating
  legacy `tool_output`, raw tool messages, arguments, images, thinking, provider
  continuity, or plugin metadata as a safe projection.
- Strengthen managed goal admission and ownership. A managed prompt cannot
  invoke goal tools unless an exact goal run was explicitly accepted; that run
  can inspect or update only its owning goal and cannot start in Plan Mode or
  consume pending/recovered queue work.
- Report mixed usage currencies as `cost_currency_conflict:true` without an
  invalid combined monetary value. Token and request totals remain available.
- Migrate the manager interface to a checked-in React 19.3, TypeScript 7, and
  Vite 8 bundle. Production remains a single Go binary with embedded assets and
  has no Node server, CDN, Next.js, or runtime npm dependency.
- Add Node 24 frontend CI, type checks, native Chromium fixtures, reproducible
  generated-asset checks, and frontend/harness third-party notices in release
  archives while preserving the archive's `snow`, `README.md`, and `LICENSE`
  member contract.

### Security and networking

- Web mode is a preview for a single user on a trusted private network. It
  automatically serves `127.0.0.1:7331` and, when available, the first private
  IPv4 address or IPv6 ULA. Localhost and LAN use independent exact Host/Origin,
  CSRF, cookie, pairing, throttling, expiry, and revocation boundaries.
- **Private-LAN traffic is unencrypted HTTP.** Pairing authenticates a browser
  but does not encrypt the pairing code, cookies, prompts, responses, tool
  output, or attachments. Never use Web mode on public Wi-Fi, forward its port,
  or expose it to the public Internet. There is no supported TLS, certificate,
  DNS-origin, trusted-proxy, custom-listener, or public-Internet deployment mode.
- Web browsing, project creation/clone, workers, tools, and subprocesses use the
  Snow host user's operating-system authority. Snow remains unsandboxed; Stop
  cannot reverse file writes, commands, network effects, or detached descendants.
- New Web Manager workers start in `ask`. Plugins, MCP servers, subagents, and
  debug capture are disabled in the fixed managed profile. Installed skills are
  disabled unless startup skill access is explicitly enabled; that saved project
  preference is preselected on later starts and exposes the normal skill catalog,
  so the model may activate any applicable enabled skill. Process and goal tools
  remain subject to their additional admission and permission checks.
- The browser never accepts provider credentials or performs OAuth. Runtime-free
  API-key control is only for trusted same-user local stdio/RPC clients and is
  not exposed through the HTTP manager.

### Compatibility and migration

- Alpha.9 had no Web Manager flags, so this release removes no alpha.9 Web CLI
  contract. Users of intermediate source previews that had `--web-listen`,
  `--web-tls-cert`, `--web-tls-key`, saved network profiles, or `snow web`
  subcommands must switch to root-command `snow --mode web` and the automatic
  localhost/private-LAN HTTP service on port 7331.
- Stop and restart the foreground manager after installing a new binary, then
  explicitly start fresh workers. Reloading a browser cannot replace a running
  manager or worker executable.
- The first upgrade from an older Web Manager preview revokes legacy unscoped
  browser sessions because they cannot prove a localhost or LAN origin. The
  pairing code remains available, but each origin must pair independently.
  Existing project registrations also require one explicit remembered-activation
  confirmation; removal, archive, restore, or identity replacement clears it.
- SQLite remains at schema version 12 and exact history remains append-only.
  Sessions can now include private `internal_context`, explicit public tool
  results, and unknown-tool-outcome metadata that alpha.9 does not interpret
  with the new semantics. Back up session databases with Snow stopped before
  upgrading; rollback should restore that backup to avoid losing provider
  continuity or the new public-history presentation.
- RPC remains schema version 1, eager startup remains the default, and wire
  changes are additive and capability-gated. Integrations must tolerate unknown
  capabilities, commands, event types, and optional fields; strict decoders
  that reject unknown members need updating. A prompt admission response is not
  terminal—`prompt_completed` remains authoritative.
- Web, catalog, and control startup profiles reject unrelated runtime flags.
  Web provider/model choices come from host defaults or explicit activation,
  not runtime flags passed to `snow --mode web`.
- Source builds continue to require Go 1.27rc3. Frontend development requires
  Node 22.12 or newer and npm; CI pins Node 24.16.0. Binary users and ordinary
  Go source builds use checked-in embedded assets and do not require Node.

### Fixed

- Keep localhost directly usable alongside private-LAN Web mode instead of
  redirecting the printed local URL to the LAN origin, and isolate LAN HTTP
  cookies from retired secure-cookie names.
- Generate browser request identifiers without relying on
  `crypto.randomUUID()`, which is unavailable on insecure private-IP origins;
  the fallback uses `crypto.getRandomValues()`.
- Correct release browser fixtures that mistook read-only Shell inventory GETs
  for mutations, stabilize worker-loss cleanup verification by retaining the
  fictional Git PID/PGID with a minimal terminal workload, order the plugin
  reload fixture after its own asynchronous notification, make the oversized Git
  patch fixture deterministic across Git versions, expire host-clone timeout
  coverage only after descendant admission, and serialize race-instrumented
  packages so hosted-runner contention cannot consume production catalog
  deadlines. Security boundaries and active-delivery admission remain unchanged.
- Fix compact mobile conversation-header geometry and short-height composer
  focus scrolling so header actions remain reachable.
- Require an advanced revision and exact native receipt before treating a
  browser goal as admitted; uncertain failures remain fenced and are not replayed.
- Preserve transcript/composer geometry when direct compaction is a no-op.
- Compact automatic goals correctly when a trusted mailbox update begins the
  next cycle, without weakening ordinary user/mailbox compaction boundaries.
- Preserve the enclosing request after a skill contributes its scoped output.
  Skill methods and stopping rules constrain only that contribution and do not
  authorize unrequested side effects or bypass permissions.
- Classify provider-confirmed RPC aborts as canceled, retain unknown-outcome
  provenance for interrupted tools, and report field-level permission-effect
  truncation instead of presenting incomplete review data as complete.

### Known alpha limitations

- Web Manager remains a bounded preview, not a remote deployment surface. At
  most two projects can be live; restart begins with no workers; reconnects
  perform fresh reads but never replay mutations or automatically resume work.
- Clone supports anonymous HTTPS only: no SSH, credentials, local/file clones,
  authenticated profiles, or disk/transfer quota. General Git writes, worktree
  forks, a browser file editor, PTY, browser OAuth, plugin/MCP/subagent controls,
  and automatic worker recovery remain out of scope.
- Browser acceptance uses local fake providers, Chrome/Chromium, mocked public
  DTOs where documented, and simulated viewports. It is not physical-device,
  public-network, detached-side-effect, or live-provider compatibility evidence.
- Open Web Manager fixture/presentation defects remain tracked: an Activity
  privacy fixture can intermittently match a numeric sentinel (BUG-218),
  reader-anchor assertions regress under intermediate React layouts (BUG-196),
  settings/layout coverage has a stale transport path (BUG-176), and redundant
  React telemetry reconciliation remains regressed (BUG-175).
- Compact terminal session/branch panels can hide management-action hints even
  though the keyboard actions still work (BUG-086).
- Binaries are not code-signed or notarized. Checksums prove integrity against
  the published GitHub release, not an independent signature.

### Validation

- The isolated release worktree passes repository-wide Go formatting, all Go
  tests, vet, 70 support-script tests, the benchmark regression guard, the
  full internal/SDK race suite,
  standalone SDK execution, an exact-version production build, and a
  credential-free fake-provider lifecycle smoke.
- Node 24.16 frontend installation, typechecking, all 127 package tests,
  reproducible generated assets/notices, and 202 native React-page assertions
  pass. Real-manager access, runtime, host, workflow, execution, streaming, and
  permission-execution suites pass. Production browser queue, history,
  edit/regenerate, composer, tool, and responsive suites also pass; two stale
  Shell-inventory fixture boundaries found during release verification were
  corrected and rerun successfully. The corrected real-worker cancellation
  fixture also passes 50 normal and 10 race-enabled consecutive repetitions.
- The complete mocked layout matrix remains red at 170 of 2,058 reports because
  of the already-disclosed BUG-176 transport drift and BUG-196 reader anchors.
  The supplemental permission-policy matrix retains 14 BUG-175 reconciliation
  failures. These fixture/presentation limitations do not replace the passing
  real HTTP/RPC/worker suites and remain listed above as known alpha issues.
- Secret-free live inference passes for OpenCode Go API-key authentication,
  ChatGPT/Codex OAuth, and the configured authenticated OpenAI-compatible
  endpoint. The two non-thinking models required an explicit `--thinking off`
  override instead of the saved `high` default. The optional `llm-studio`
  profile had no resolvable credential and was not counted as a live pass.
- The local environment did not provide `govulncheck`; the pinned reachable-code
  scan remains part of the required CI gate. Publication still requires
  successful CI and Documentation push workflows for the exact release commit
  before the immutable tag is created.

## [0.1.0-alpha.9] - 2026-09-11

This alpha refreshes the terminal interface, adds branch-local plugin workflows
and safe plugin reload, and makes plugin authoring references available without
a bundled skill. It also improves live model discovery and input reliability.

### Added

- Branch-local plugin workflow state, intersected tool restrictions, pure
  session/compaction gates, and session-change events shared by TUI, RPC, and
  SDK consumers. Agent Profiles and Workflow Guard demonstrate these APIs.
- Explicit reload of an already-loaded, enabled JavaScript plugin through
  `/plugins reload <id>`, the plugin inspector, RPC, or the Go SDK. Reload
  preserves persisted state and refuses busy sessions rather than cancelling work.
- Deferred, read-only `snow_plugin_docs` with embedded API declarations,
  fixtures, examples, and safe registered/loaded plugin inventory. References
  work outside a source checkout and do not authorize plugin execution.
- Persistent plugin and skill enablement controls, a searchable plugin
  inspector, TypeScript authoring scaffolds and fixtures, and a cat-pet example.
- Enhanced terminal keys, OSC 52 clipboard paste, automatic terminal-appearance
  updates, and terminal activity/progress indicators and attention alerts.
  Title/progress indicators default to enabled and notifications to `unfocused`;
  use `/settings` or `tui.terminal_title`, `tui.terminal_progress`, and
  `tui.notifications: "off"` to opt out (see [Configuration](docs/configuration.md)).

### Changed

- Migrate the terminal UI to Charm v2. Native selection, permission, process,
  and subagent panels use centered, bounded cards with resize-aware selection
  and drafts; composer completions remain attached to the input.
- Refresh stale model catalogs in the picker. OpenCode Zen discovers new free
  models using live catalog/pricing metadata; ChatGPT uses an updated Codex
  compatibility version and exposes GPT-6 Astra when available to the account.
- Reduce transcript/composer wrapping and layout work. Branch panels build the
  parent index once per card rather than once per row.

### Compatibility and migration

- The built-in `snow-js-plugin` skill is removed in favor of `snow_plugin_docs`.
  Old `skills.overrides.snow-js-plugin` policy has no effect unless a same-named
  filesystem skill is installed. Explicit tool allowlists must include
  `snow_plugin_docs` to use the new reference tool; `--no-skills` and
  `--no-plugins` do not disable its read-only references.
- Plugin and skill registration/enablement changes apply after restart. Plugin
  reload only replaces an already-loaded, enabled JavaScript package and does
  not install dependencies or build TypeScript. Existing API 1 plugins remain
  supported; custom session stores need the optional workflow interface for
  workflow operations, and custom registries need atomic replacement support
  for reload.
- The SQLite schema remains at version 12 and exact history stays append-only,
  but older binaries do not enforce the new workflow tool restrictions when
  resuming sessions. Back up session databases with Snow stopped before
  upgrading. To roll back, restore that pre-upgrade backup and compatible plugin
  packages; sharing a schema version does not make workflow policy backward
  compatible. See [Plugin workflows](docs/plugin-workflows.md).
- Source builds still require Go 1.27rc3; binary users do not need Go installed.

### Fixed

- Preserve modified Enter, selection, multiline history drafts, large paste,
  and clipboard request ownership; copying no longer quits or aborts Snow.
- Settle manual compaction accurately, ignore errors from completed turns,
  alert on failed automatic goal compaction, and avoid signal-shutdown deadlocks.
- Keep modal input from navigating the background transcript, and disable
  permission approval when required review context cannot fit in the card.
- Avoid plugin session-gate lock reentry, reject stale inactive-branch workflow
  writes, and enforce aggregate workflow snapshot budgets.
- Admit read-only plugin references in Plan Mode child roles without granting
  additional execution or mutation authority.

### Known alpha limitations

- Compact session/branch panels can hide rename, delete, and fork key hints;
  the shortcuts still work. Enlarge the terminal to see management hints.
- Plugins remain trusted local code running with the user's OS privileges,
  not a sandbox. Node/browser APIs and runtime npm loading are unavailable.
- Binaries are not code-signed or notarized. Checksums verify asset integrity
  against the published bundle, not an independent signature.

### Validation

- Local full Go tests, vet, support-script tests, benchmark regression guard,
  standalone SDK tests/execution, and embedded-reference synchronization pass
  in an isolated release worktree. Internal/SDK race checks and focused TUI
  race tests also passed during pre-release feature verification.
- Manual live inference passed for anonymous OpenCode Zen, OpenCode Go API-key
  authentication, ChatGPT/Codex OAuth, and an authenticated OpenAI-compatible
  endpoint. An additional local compatible profile could not complete model
  discovery; it is not counted as a successful live check. No credentials or
  provider-private response data are included in release evidence.
- Publication requires successful CI and Documentation push runs for the exact
  release commit, followed by the immutable-tag archive/checksum workflow.

## [0.1.0-alpha.8] - 2026-09-09

This alpha adds local JavaScript extensions across the terminal, CLI, RPC, and
Go SDK, with native plugin panels and workflow commands. It also includes the
goal, file-edit, and subagent lifecycle fixes made since alpha.7.

### Added

- Trusted local Goja packages with `snow-plugin.json`, permissioned tools,
  asynchronous workflow commands, lifecycle hooks, scoped SQLite state, typed
  settings, selected child tools, tool-result cards, and declarative UI themes.
- `snow plugin` registration, inspection, validation, execution, and JavaScript
  or TypeScript scaffolding. Explicit `--js-plugin` loading remains available.
- Workspace Notes, UI Studio, Prompt Recipes, Session Pilot, dashboard,
  project-context, TODO search, Git review, and review-team examples, with
  offline CLI/SDK/RPC smoke coverage and editor typings.

### Changed

- Plugin screens and input dialogs use centered native cards with visible
  focus, bounded scrolling, compact controls, and drafts preserved on resize.
- Closed plugin selections omit Other; confirmations default to No. Optional
  `choices_only` metadata lets RPC/SDK clients represent these constraints.
- README and GitHub Pages navigation now lead with installation and task guides,
  while implementation and maintainer references remain in the repository.

### Compatibility and migration

- External executable plugins, their JSON-RPC host, the `--plugin` flag, and
  public `PluginSpec` / `ExternalToolDefinition` APIs have been removed. Legacy
  `plugins` configuration stays inert. Migrate local scripts to JavaScript
  packages and `js_plugins`, or use MCP for external tool servers. Statically
  supplied Go plugins remain supported.
- Session databases upgrade automatically to schema 12 to store selected child
  plugin tools. Exact history remains append-only. Back up session databases
  with Snow stopped before upgrading if rollback is needed: older binaries
  reject upgraded databases, so rollback requires restoring the backup.
- Source builds still require Go 1.27rc3. Binary installations do not require Go.

### Fixed

- Enforce exhausted goal budgets before substantive tool work, count usage for
  goals created during a prompt, and stop repeated blocked-goal continuations.
- Revalidate file edits before replacement to detect concurrent saves. Keep
  accepted child follow-ups pending through execution or cancellation, and
  settle interrupted child state consistently across waits and shutdown.
- Keep plugin request context compatible with provider adapters, validate
  typed form values, preserve runtime cancellation ownership, and enforce
  explicit child tool selection without widening role permissions.
- Tie plugin dialogs to their own request lifetime; unrelated root events no
  longer dismiss them and cancellation no longer leaves a stale dialog.
- Discard failed plugin branch transitions, close command-owned children on
  failure, and suppress late command output from a previous branch.
- Prefer an exactly typed plugin alias over longer prefixes, keep selected
  panel actions visible, and remove duplicate or generic dialog feedback.

### Known alpha limitations

- JavaScript packages are trusted local code, not a security sandbox. Runtime
  time, call-stack, host-call, and output limits do not provide heap or OS
  isolation. Node APIs and npm module loading are unavailable at runtime;
  bundle supported JavaScript before loading it and restart Snow after edits.
- Headless dialogs require an explicit trusted input broker. Plugin commands
  and child workflows use ordinary provider credentials, permissions, and usage.
- Binaries are not yet code-signed or notarized. Release checksums establish
  asset integrity against the published bundle, not an independent signature.

### Validation

- Local full Go tests, internal/SDK race checks, vet, standalone SDK execution,
  all 56 support-script tests, benchmark guards, both plugin smoke packs, and
  formatting checks passed. The pinned vulnerability scan found no reachable
  vulnerabilities; four advisories in required modules were not identified as
  called by Snow.
- Live plugin request-hook prompts passed with OpenCode Go, OpenCode Zen,
  ChatGPT/Codex OAuth, and the configured OpenAI-compatible endpoint. The
  optional local `llm-studio` profile was not authenticated and was not counted
  as a passing provider smoke. No credentials are included in release evidence.

## [0.1.0-alpha.7] - 2026-09-05

This alpha improves cancellation and goal accounting, prevents admission
deadlocks, hardens Bash permission analysis, and reduces context, search,
terminal-preview, and process-capture overhead.

### Added

- Added Bash effect preflight that checks planned reads, writes, and execution
  against path policy before running supported commands, with protected-resource
  identity checks and explicit handling of ambiguous shell effects.
- Added highlighted file mentions and visible composer-only Ctrl+A selection.

### Compatibility

- Bash preflight hard denials also apply in `allow` mode, and prior remembered
  shell approvals are invalidated by the new analysis scope. Static analysis
  does not provide process containment.
- Core and SDK prompt methods now return caller cancellation/deadline errors;
  canceled active goals pause instead of silently continuing. Hosts should
  handle `context.Canceled` and `context.DeadlineExceeded`.
- Compaction usage uses existing append-only metadata without a schema migration.
  Previously unrecorded summary usage cannot be recovered, and older binaries
  omit the new summary metadata from totals.

### Fixed

- Prevent intermittent macOS failures when separate Snow processes create the
  shared keybindings update lock at the same time.
- Return caller cancellation and deadline errors from core and SDK prompts,
  pause the admitted active goal, and prevent automatic work from restarting
  after the caller cancels.
- Make prompt and subagent-manager admission waits cancelable, so Plan mode,
  compaction, branch/fork controls, and replacement prompts can stop automatic
  work without deadlocking on its manager tools.
- Include provider-reported compaction usage in session totals and automatic
  goal budgets, including failed summary attempts, without inflating
  conversational context usage.

- Make RPC event-delivery loss fail visibly and classify timed-out subagents
  as interrupted rather than successful.

### Performance

- Reduce repeated allocations in context pruning and checkpoint lookup, and
  reuse bounded per-search ignore rules while avoiding redundant grep copies.

- Build checkpoint section bodies incrementally, avoid copying safe terminal
  text, and decode only the prefix needed by truncated display labels.
- Reduce copying during bounded subprocess log capture using reusable buffer
  storage. A full default buffer reserves an additional 256 KiB; retained log
  content remains capped at 1 MiB. See the
  [measured results](docs/runtime-fixes-performance.md).

### Manual provider validation

- OpenCode Go, anonymous OpenCode Zen, and ChatGPT/Codex OAuth completed live
  response checks on 2026-09-05.
- The configured OpenAI-compatible endpoint returned HTTP 503 for both models
  it advertised, so a successful live compatible-provider response could not
  be verified. Local mocked compatibility tests passed; this service-side
  availability limitation remains recorded rather than counted as a pass.

## [0.1.0-alpha.6] - 2026-09-04

This alpha prevents silent headless-output truncation and hardens concurrent
configuration updates, OAuth shutdown, prior-session search caching, and
physical session-fork cleanup without changing public interfaces or persisted
formats.

### Fixed

- Made print and JSON modes return an explicit error if slow output causes their
  monitored event subscription to be evicted, instead of silently returning an
  incomplete response.
- Serialized typed and raw-section configuration mutations under one
  cross-process update lock, preventing concurrent plugin, MCP, Agent Skill,
  and ordinary settings writes from overwriting each other while preserving
  unknown JSON fields.
- Gave ChatGPT OAuth workers TUI-lifetime cancellation and ownership so shutdown
  cancels and joins them without breaking in-session cancellation completion.
- Excluded the active session database and its SQLite sidecars from the
  prior-session FTS corpus and cache identity, avoiding unnecessary index
  rebuilds after active-session writes while retaining historical invalidation.
- Removed temporary staging lock files after physical session forks while
  preserving the published destination session's live lease.

## [0.1.0-alpha.5] - 2026-09-04

This alpha shortens release publication while preserving exact-commit CI,
documentation, platform, archive, checksum, and smoke-test gates.

### Changed

- Replaced the duplicate post-tag CI suite with fail-closed provenance checks
  for the exact successful `main` CI and Documentation runs.
- Focused native macOS CI on cross-platform Go, SDK, and installer coverage
  while keeping platform-neutral checks on Linux.
- Made the Documentation workflow the canonical rendered-site validator for
  pull requests and `main` deployments, without granting pull requests deploy
  access.
- Simplified release monitoring to bounded exact-commit status queries and
  concise evidence reports.

### Fixed

- Stabilized the updater installation success-path test under host load by
  using the production-equivalent binary version-check timeout.

## [0.1.0-alpha.4] - 2026-09-04

This alpha fixes native installation of published release archives, removes
background archive downloads and automatic installation, and keeps every
approved download visible through completion.

### Added

- Added a foreground installation card with live archive byte counts,
  percentage, progress bar, checksum/archive verification status, and final
  installation status.

### Changed

- Removed automatic update installation. Opt-in startup checks now fetch only
  release metadata and require an explicit **Install update** or **Skip for
  now** decision before any archive download or executable modification;
  legacy `auto_update` configuration is ignored.

### Fixed

- Fixed native self-update rejecting valid large release archives because the
  gzip checksum trailer had not been consumed when strict trailing-data
  validation ran.

## [0.1.0-alpha.3] - 2026-09-03

This alpha adds opt-in release checks and native self-updates to the interactive
TUI while keeping every headless and SDK startup path free of implicit update
traffic or executable mutation.

### Added

- Added `/settings` controls for startup checks, automatic installation, manual
  checks, and explicit updates, with both persisted preferences disabled by
  default and dependency-safe settings/RPC updates.
- Added prerelease-aware GitHub release discovery, strict version and archive
  validation, bounded downloads, checksum verification, staged binary checks,
  pinned executable identity checks, and atomic replacement for supported
  macOS/Linux amd64 and arm64 release builds.
- Added a post-install **Restart now** or **Later** prompt that shuts down
  gracefully and preserves the active durable session across re-execution.

### Changed

- Update status now shows the current and latest versions explicitly and labels
  the installed version as latest when no newer release is available.

## [0.1.0-alpha.2] - 2026-09-03

This alpha adds verified release installation and a curated documentation
site, removes the unsupported language-specific SDK surface, and fixes
OpenCode request affinity.

### Added

- Added a checksum-verifying one-line curl installer for the latest macOS/Linux
  amd64 or arm64 GitHub release, with version pinning, a configurable install
  directory, and idempotent shell PATH setup.
- Added a responsive GitHub Pages documentation site generated from concise,
  task-oriented guides, with balanced provider setup, pinned deployment
  actions, and link/staging validation.

### Removed

- Removed the checked-in Python and JavaScript RPC client SDKs and their
  SDK-backed examples, tests, package metadata, and documentation. The
  language-neutral JSONL RPC protocol remains supported.
- Removed the Python and JavaScript plugin-authoring SDKs, embedded SDK
  snapshots, offline vendoring command, and bundled plugin-builder skill. Raw,
  dependency-free JavaScript and Python external protocol-v2 examples remain
  supported.
- Removed language-specific raw-plugin runtime tests and the remaining Python,
  JavaScript, Node.js, and package-ecosystem references from Go source and test
  files.

### Changed

- Simplified the public installer invocation to the conventional
  `curl -fsSL … | sh` form while retaining release checksum, archive, and
  binary-version verification inside the installer.
- Refocused the GitHub Pages site on external users with an ordered first-run
  guide, equal setup paths for every provider, task-based navigation, concise
  capability guides, and an explicit public-document allowlist. Exhaustive SDK,
  protocol, maintainer, audit, research, release-process, and implementation
  references remain available in the repository.
- Generalized fixture commands, generated-directory classification, provider
  JSON formatting, application-level textual response detection, and the macOS
  clipboard implementation so Go runtime paths remain language-neutral.

### Fixed

- Fixed low-contrast headings, links, quotes, tables, and code in printed or
  PDF versions of the public documentation.
- Added OpenCode's required stable `X-Opencode-Session` conversation-affinity
  header to OpenCode Go and OpenCode Zen inference requests without forwarding
  it to model catalogs or unrelated compatible endpoints.

## [0.1.0-alpha.1] - 2026-09-02

The first public alpha establishes the current streaming agent loop, TUI,
print/JSON/RPC surfaces, Go SDK, providers, permissioned coding tools, SQLite
sessions, compaction, goals, Plan Mode, MCP, plugins, Agent Skills, optional
subagents, and managed development processes as the initial evaluation baseline.

### Added

- Added a Linux CI performance-regression guard with reviewed `B/op` and
  `allocs/op` ceilings plus broad `ns/op` catastrophe limits for long-session
  hydration, context projection, event
  delivery, provider request construction, and SSE ingestion.
- Added Codex-style `close_agent` and `resume_agent` lifecycle controls across
  model tools, RPC, and SDKs. Closing a terminal child releases the open-agent
  slot while preserving its stable path, transcript, result, and usage;
  follow-up automatically resumes a closed identity when capacity permits.
- Added a model-callable `deactivate_skill` tool that removes one named active
  skill, or all active skills on an explicit `*` request, before the next model
  continuation and durably preserves that lifecycle transition across resume.
- Added first-class `process_start`, `process_status`, `process_logs`,
  `process_stop`, and `process_list` tools for session-scoped development
  servers. Starts/stops use `exec` permission; inspection uses `read` permission;
  global count/record/output limits default to 4/32/1 MiB; optional loopback
  TCP/HTTP and log readiness is bounded; session switching and normal Snow
  shutdown stop and reap managed process groups without persisting or
  reattaching PIDs. Session switches also clear the old runtime inventory
  instead of requiring users to stop each process manually. The TUI now
  exposes `/processes [id|name]`, an auto-refreshing fleet-style inspector with
  a selectable process list and escaped, scrollable combined stdout/stderr.
  `Alt+P` opens the process fleet and `Alt+A` opens the subagent fleet, including
  during active turns; both bindings are configurable.
- Added automatic Linux and macOS CI, race detection, cross-build checks,
  private SDK conformance checks, and reachable-code vulnerability scanning.
- Added tag-gated alpha release archives for Linux and macOS on amd64 and arm64,
  with SHA-256 checksums and a credential-free binary smoke test.
- Added a repository security reporting policy and an alpha release policy.

### Changed

- Reworked TUI model selection into a centered, searchable card. `Alt+M` now
  opens it directly, and with app mouse mode enabled the accented
  `provider/model ▾` header control does the same. Typing filters immediately,
  catalog refreshes preserve the active query and selection, and model-specific
  thinking effort stays in the same modal flow. Standalone `/thinking` and the
  adjacent thinking header control now open a centered fixed-frame effort card;
  the mode control toggles Default/Plan in app mouse mode. `/model` and Settings
  remain available in native mouse mode.
- Moved `/settings` into the shared centered, frame-preserving card treatment.
  Its complete option list stays keyboard-navigable through a selection-following
  window on short terminals, status and save errors remain inside the fixed card,
  nested model selection returns to Settings, and blocking host requests still
  take visual and input precedence.
- Moved `/help` from transcript output into a centered, fixed-frame card. The
  complete command registry, composer directives, active keybindings, and mouse
  guidance remain scrollable on short terminals without moving the transcript.
- Moved the complete TUI `/login` flow into the same centered-card treatment:
  provider selection, OpenAI-compatible profile and endpoint fields, masked API
  key capture, ChatGPT account/method selection and OAuth progress, and model
  discovery after compatible-provider setup. `/logout` uses matching provider
  and progress cards, serializes credential deletion against new auth actions,
  and field validation remains visible in-place. Esc now moves back one login
  step, preserving non-secret field values and returning child cards to their
  previous selection list; Esc only cancels at the root provider/direct-login
  step, while discarded masked keys are never restored. Short cards retain
  required device codes/errors, and compatible endpoint paths are not echoed
  into the post-submit progress card or completion transcript. Single-line auth
  fields strip terminal/layout controls, and delayed clipboard results are
  scoped to the field generation that requested them. Slash-command and login
  transitions invalidate pending composer text or image paste results before
  reusing the editor.
- Changed interactive permission policy so every fresh session starts in
  `ask`, unless `--permission` explicitly overrides that launch. TUI
  `/permissions` and Settings changes now persist only with the active session
  for resume and no longer write a global default inherited by new projects.
  The removed `permission_mode` field is ignored for upgrade compatibility and
  cannot alter that baseline; use the launch flag or active-session controls
  instead.
- Removed unreachable private helpers and the unused container-registry
  dependency tree, and corrected the Python plugin module's exported names.
- Reduced CPU and transient memory for long-session reopen, compacted in-memory
  context assembly, TUI hydration, OpenAI-compatible request/SSE handling,
  event delivery, artifact pruning, and subagent forks without changing
  provider wire payloads, session history, event order, or transcript limits.
  Schema-v11 sessions now maintain a rebuildable hydration projection so the
  TUI fetches old message blobs only for its bounded visible suffix and focused
  tool-call lookbehind.
- Changed managed-process startup guidance to treat a stable log marker as
  sufficient readiness evidence. Snow now prefers log readiness and does not
  add an HTTP or TCP probe merely to reconfirm a process that announced it is
  ready; network probes remain available when network health is explicitly
  required or no reliable log marker exists.
- Changed the `Ctrl+T` thinking shortcut to cycle directly through the active
  model's supported efforts instead of opening a picker or adding transcript
  entries. The header/footer briefly highlights each change, while `/thinking`
  still supports explicit selection.
- Canonicalized the Go module and SDK import path as
  `github.com/elmissouri16/snow-core`.
- Unified CLI, RPC, external-plugin, MCP, and Go SDK build-version metadata.
- Promoted the core runtime, Go SDK, and RPC protocol from pre-alpha to alpha;
  Python and JavaScript package publication remains deferred.

### Removed

- Removed the optional smolvm Bash sandbox end to end: runtime routing, CLI/TUI
  controls, configuration, SDK/RPC contracts, language-client methods, schemas,
  implementation packages, and current documentation. Bash now always executes
  on the host under the existing permission and timeout controls; old
  `sandboxes.json` state is left untouched but is no longer read.

### Fixed

- Made the TUI slash-command palette retain the complete command registry so
  Up/Down navigation scrolls beyond the first visible page instead of wrapping
  after `/login`.
- Restored Left/Right value changes in Settings, blocked transcript paging behind
  thinking cards, and returned model-catalog failures to the Settings card
  instead of leaving the nested flow without a visible modal.
- Prevented restored subagent status snapshots from appearing as fresh
  lifecycle rows at the end of resumed TUI and print-mode transcripts. Snapshot
  events still initialize the fleet inspector and remain observable to SDK,
  JSON, RPC, and plugin consumers with `snapshot: true`.
- Corrected model-specific thinking discovery across providers. ChatGPT efforts
  now come from authenticated backend records (or the same-account cache),
  intersected with valid Responses inference efforts; Codex's catalog-only
  `ultra` host preset is no longer sent as `reasoning.effort`. OpenCode Go no
  longer invents `low`/`medium`/`high` from a generic reasoning flag or
  parameter. Without explicit per-model effort values, providers expose only
  Snow's local `off`; stale remembered selections reset to `off`.
- Made every Plan-to-Default transition durably clear active planning/audit
  skills—including Shift+Tab, `/default`, implementation handoffs, and SDK/RPC
  mode changes—while retaining `/skills clear` as optional recovery, and made
  Default mode explicit in provider context so stale transcript text cannot be
  mistaken for an active Plan-mode constraint.
- Removed blocking interactive-input tools from automatic Goal turns and added
  an execution-time gate so undeclared `ask_user` or `request_user_input` calls
  cannot suspend autonomous work.
- Kept RPC stdin/stdout bounded and interruptible when inherited macOS pipe
  handles expose deadline methods but reject deadline operations.
- Upgraded the source Go profile to 1.27rc3, including the standard library
  security fixes required for a clean reachable-code scan.

[Unreleased]: https://github.com/elmissouri16/snow-core/compare/v0.1.0-alpha.2...HEAD
[0.1.0-alpha.2]: https://github.com/elmissouri16/snow-core/compare/v0.1.0-alpha.1...v0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/elmissouri16/snow-core/releases/tag/v0.1.0-alpha.1
