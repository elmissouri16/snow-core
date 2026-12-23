# Using Snow

This guide covers Snow's terminal surfaces, essential TUI controls, and common
commands. Start with [Getting started](getting-started.md) if Snow is not yet
installed or connected to a provider.

> **Note:** Snow is alpha software. Run `snow --help` for the command reference
> that matches your installed version.

## On this page

- [Navigate the TUI](#navigate-the-tui)
- [When Snow stops a repeating turn](#when-snow-stops-a-repeating-turn)
- [Steer active work](#steer-active-work)
- [Use slash commands](#use-slash-commands)
- [Use composer completions](#use-composer-completions)
- [Choose Plan Mode or a Thread Goal](#choose-plan-mode-or-a-thread-goal)
- [Manage sessions](#manage-sessions)
- [Rewind file changes](#rewind-file-changes)
- [Answer model questions](#answer-model-questions)
- [Choose a runtime mode](#choose-a-runtime-mode)
- [Use common flags](#use-common-flags)
- [Use print and JSON output](#use-print-and-json-output)
- [Manage capabilities](#manage-capabilities)
- [Related documents](#related-documents)

## Navigate the TUI

The default TUI has:

- a header with provider, model, collaboration mode, and activity state;
- a scrollable conversation transcript;
- a composer for prompts, slash commands, and completions; and
- a footer with context, usage, key hints, and pending work.

Selection dialogs open in centered panels: models, settings, login, MCP/skills
inspection, sessions, branches, fork destinations, permission mode, and plan/goal
confirmations. The process (`/processes`) and subagent (`/agent`) inspectors also
use centered panels, capped at 120 columns by 28 rows. They retain side-by-side
lists and details on wide terminals, stack them on narrower ones, and keep
refresh/close controls inside the panel. Tool approvals use the same centered
placement with a dedicated safety-review layout. Panels adapt to the terminal, keep the selected item in
view, and use compact controls on small windows; large windows retain bounded
card widths instead of stretching the list across the screen. Resizing preserves
the selection and draft. Short windows may temporarily cover the composer/footer;
closing the panel restores them. Background scrolling and clicks are blocked
while a modal owns input.

Tool approval is disabled if the card cannot show the required review context
and safety warnings. Enlarge the window to review, or press Escape to deny.
Slash-command, `$skill`, and `@file` completions remain attached to the composer
so you can keep typing to filter them. In `/skills`, Enter or Space toggles the
selected skill's saved enablement without closing the panel. Changes apply after
restart; the card distinguishes saved policy from the running catalog. See
[skill enable/disable controls](skills.md#enable-or-disable-skills).

Most keys can be changed in `keybindings.yaml` or `/keybindings`.

| Key | Action |
|---|---|
| `Enter` | Submit a prompt or accept the active picker item |
| `Shift+Enter`, `Alt+Enter`, or `Ctrl+J` | Insert a newline (Shift+Enter needs enhanced terminal keys) |
| `Up` / `Down` | Browse prompt history or picker items |
| `Shift+Up` / `Shift+Down` | Extend editor selection without recalling prompt history |
| `Shift+Tab` | Toggle Default and Plan modes |
| `Ctrl+T` | Cycle supported reasoning efforts |
| `Alt+M` | Open the model picker |
| `Alt+A` | Open the subagent inspector |
| `Alt+P` | Open the managed-process inspector |
| `PageUp` / `PageDown` | Scroll the transcript or active detail view |
| `Home` / `End` | Jump to the beginning or end |
| `Ctrl+A` | Select only the current composer draft; typing, pasting, or deleting replaces it |
| `Ctrl+C` | Copy a Ctrl+A-selected draft; otherwise quit while idle or abort active work |
| `Ctrl+Shift+C` | Copy selected editor text when the terminal forwards the shortcut |
| `Esc` | Close a modal or abort active work |
| `Ctrl+D` | Quit when the composer is empty |
| `F6` | Toggle Snow-managed and terminal-native mouse behavior |

With `tui.mouse: true`, the wheel scrolls Snow's transcript. Primary-button
drag selects transcript text, and right-click opens a copy menu. Hold Fn while
dragging in Apple Terminal for terminal-native selection.

Use `Ctrl+A` for composer-only Select All on Linux and macOS. Snow clears any
app-owned transcript selection before highlighting the draft. A
terminal emulator can reserve `Command+A`/`Super+A` and select its entire screen
before Snow receives a key event; a terminal application cannot portably
override that global shortcut. To use `Command+A`, configure the terminal's
Snow profile to send the `Ctrl+A` control character instead. This mapping is
terminal-specific; Snow then handles it exactly like physical `Ctrl+A`.

Ghostty supports Shift+Enter through its enhanced keyboard protocol. Theme
colors follow the terminal background on focus and supported appearance changes. Ctrl+J
and Alt+Enter remain available in terminals that cannot distinguish Shift+Enter;
saved newline bindings keep their configured keys. Ghostty normally lets you
hold Shift while dragging for terminal-native selection. F6 also switches modes.

Snow also updates the tab/window title with the project and running/waiting
status. Snow does not display Ghostty's animated progress bar above the split.
When you are in another tab/window, completion and requests
for attention send a generic desktop notification and terminal bell. Manual
compaction also reports completion or failure after final cleanup; cancellation
reports Stopped without a completion alert. If automatic compaction fails and
blocks a goal, Snow sends one generic failure alert.
Change
**Terminal tab title** or **Terminal alerts** in
`/settings`; alerts can be `off`, `unfocused` (default), or `always`.
See [terminal integration settings](configuration.md#tui) for Ghostty controls
and notification permissions.

Ctrl+V first checks the local clipboard for an image in the composer, then reads
text. Over SSH, it requests text from the terminal using OSC 52. A failed local
text read uses the same fallback. Terminal permission/settings can prevent the
reply; Snow times out after three seconds and terminal-native paste remains
available. A late reply is discarded after changing editors or timing out.
Because OSC 52 has no request IDs, another terminal query waits until that late
reply is drained. Repeating Ctrl+V while a query is pending keeps the original
reply valid and preserves the selected text and attachments. Text clipboard reads
are limited to 1 MiB. Terminal-native paste also works in session rename and
branch rename/fork name fields.

Large composer pastes collapse into inline attachments while preserving their exact
text. Like a small paste, a large paste replaces the current selection. Up/Down
history navigation works through collapsed entries, and Down past the newest entry
restores the saved draft. Recalled multiline or wrapped prompts keep the insertion
point visible.

Copy uses a host clipboard utility locally and OSC 52 over SSH or as a fallback,
with tmux/screen passthrough. A “sent” status means the command was written; the
terminal does not acknowledge that it changed the clipboard.

## When Snow stops a repeating turn

If several steps in a row only repeat earlier tool calls and get the same
results, Snow reminds the model and then stops the turn with a "no progress"
message. Nothing is lost: send a message, ideally with a hint, to continue.
Waiting on processes or slow commands does not count as repeating.

## Steer active work

Submit text with Enter during an active turn to queue steering at the next safe
assistant/tool boundary. Use Alt+Enter to queue a follow-up that runs after
steering and ordinary work settle.

Snow shows queued input in the composer/footer. Ctrl+C or Esc aborts active
work, restores unsent text, clears queued input, and defers automatic goal
continuation.

Use steering for corrections that should affect the current task. Use a
follow-up for work that can wait until the current response completes.

## Run your own commands

Start a line with `!` to run it as a shell command, for example `!git status`.
The output appears in the transcript and the agent sees it with your next
message. It runs immediately in the working directory with your own privileges:
no approval or sandbox applies, because you typed it. It stops after ten minutes
or when you press Esc, cannot be interactive, and only runs while the agent is
idle. The agent receives at most 16 KiB, mostly from the end.

## Approve tool calls

In `ask` mode the approval card shows what a `write` or `edit` would change;
PageUp and PageDown scroll it. Besides **Allow once**, **Deny**, and **Allow
this scope** where it applies, the card offers:

- **Always allow this command here**: the exact `bash` command is saved for this
  project and stops asking in later sessions.
- **Always allow edit here** or **write**: every later call of that tool is
  allowed in this project.
- **Deny and say what to do**: your instruction reaches the agent with the
  denial, and it carries on.

A saved command is matched as exact text, but what it runs can change. `go test`
or a script executes whatever is in the project at that moment, including code
the agent wrote, so save only commands you would let it run unattended.

Saved approvals are in `~/.snow/permissions.json`; delete an entry to revoke it.
Only the terminal UI uses them. Print, RPC, ACP, SDK, and web sessions do not.
Deny mode, a session denial, protected paths, and requests to leave the sandbox
are never overridden. Small terminals show only the basic choices.

## Use slash commands

Type `/` to open command completion. The essential commands are:

In `/model`, type to search and press **Ctrl+R** to refresh provider catalogs.
Opening the picker also refreshes expired Zen catalogs automatically. Cached
models remain visible while discovery runs.

| Command | Purpose |
|---|---|
| `/help` | Open commands and active keybindings |
| `/init` | Create missing `AGENTS.md` and `.snow/config.json` files |
| `/model [id]` | Open the model picker or select a model |
| `/thinking [level]` | Open or set supported reasoning effort |
| `/settings` | Open common model, UI, permission, capability, and update settings |
| `/keybindings` | Inspect or edit global/project shortcuts |
| `/permissions [mode]` | Inspect or set `ask`, `allow`, or `deny` |
| `/login`, `/logout` | Manage provider credentials |
| `/default`, `/plan [prompt]` | Select collaboration mode |
| `/goal [--budget N] [objective]` | Inspect or create a Thread Goal |
| `/compact`, `/context` | Compact or inspect model context |
| `/sessions`, `/resume`, `/new` | Manage saved conversations |
| `/fork`, `/tree` | Fork or navigate conversation branches |
| `/rewind` | Undo file changes Snow made since a turn |
| `/agent [path]` | Inspect subagents |
| `/processes [id or name]` | Inspect managed processes |
| `/mcp`, `/skills [clear]` | Inspect configured capabilities |
| `/trust [allow or deny]` | Inspect or update project trust |
| `/debug [status or action]` | Inspect or control diagnostic capture |
| `/quit` | Exit Snow |

Use `/allow`, `/allow always`, or `/deny` only for the permission request that
is currently visible. The shell permission picker names these choices **Allow once**,
**Allow this scope**, and **Deny** when static effects are rememberable. Its
prompt shows inferred operations and paths and warns that approved shell commands run as
an unrestricted host process. With the
[macOS sandbox](configuration.md#sandbox-shell-commands-on-macos) on, only
commands that ask to leave it are shown. Both `bash` and `process_start` use this preflight.
Dynamic or unknown requests cannot be remembered for a session, though an exact
command can be saved for the project (see above); reusable scopes include the
exact command, working directory, environment digest, and current policy. Review the command and requested effects before approving them;
static analysis cannot see operations hidden inside an external executable.

The settings card includes opt-in GitHub update controls. **Check for updates
now** performs a fresh explicit check, while **Update now** checks again before
installing. Startup checking is disabled by default and applies only to
interactive TUI launches. Startup checks fetch release metadata only. When one
finds a newer eligible release, Snow asks you to choose **Install update** or
**Skip for now** and does not download the archive automatically. An approved
install opens a foreground card with byte counts, percentage, a progress bar,
verification, and installation phases. Successful installation offers
**Restart now** after clean shutdown or **Later** to keep using the current old
in-memory process. Development builds can check but never replace themselves.

## Use composer completions

Type `@` to browse project files and folders. A bare `@` shows direct children;
selecting a folder keeps the picker open at that path, while Enter or Tab on a
file inserts the selected reference without submitting the prompt. Completion
follows the caret, so an earlier reference can be edited without losing later
prose. Paths containing whitespace are inserted as quoted `@"path name"`
references. Submitted regular text-file references are resolved through a
pinned, confined project root rather than trusting the bounded suggestion cache;
symlinks, path replacement races, nonregular files, invalid UTF-8, and NUL
content fail closed. Snow attaches at most eight distinct files and 1 MiB of
file text per prompt, with a 256 KiB per-file limit and an explicit truncation
or omission marker. Empty text files remain valid attachments. `@path` tokens
use the active theme's accent color while you type.

Type `$` after whitespace to find enabled Agent Skills. Enter or Tab inserts
the selected `$skill-name`. An exact whitespace-delimited skill token in a
submitted prompt activates that skill. Pasted text can activate a matching
skill as well, so wrap literal examples in backticks.

Project `AGENTS.md` files load nearest-first as bounded, untrusted instructions.
They are separate from project-extension trust.

## Choose Plan Mode or a Thread Goal

Use Plan Mode when you want investigation and a decision-complete plan without
project mutation:

```text
/plan design the change
/default
```

Snow blocks mutating tools in Plan Mode even if the permission mode would
otherwise allow them. See [Plan Mode](plan-mode.md).

Use a Thread Goal when one branch should continue toward a bounded objective:

```text
/goal --budget 20000 ship and verify the parser
/goal pause
/goal resume
/goal clear
```

See [Persistent Thread Goals](goals.md) for statuses, budgets, and stopping.

## Manage sessions

Snow saves sessions by default. Use:

```sh
snow resume
snow resume /absolute/path/to/session.db
snow --no-session -p "review this directory"
```

Inside the TUI, `/sessions` switches conversations, `/tree` manages branches,
`/compact` checkpoints older context, and `/fork` creates a branch, independent
session, or Git worktree fork. See [Sessions and branches](sessions.md).

## Rewind file changes

`/rewind` lists the turns in which Snow's `write` and `edit` tools changed
files, including edits made by subagents. Choose a turn to see what would
happen to each file, then confirm to put the files back to how they were before
that turn.

- A file that you, a command, or another program changed after Snow did is kept
  and listed, never overwritten. This includes files that a formatter rewrote.
- Files Snow created are deleted, and folders it created stay.
- A rewind appears in the list too, so you can undo it the same way.
- The chat is unchanged. Snow tells the model which files were rewound.

Rewind does not cover changes made by Bash, plugins, or MCP servers, files
over 4 MiB, or sessions started with `--no-session`. It is a convenience, not a
replacement for version control.

## Answer model questions

The model can request structured input when it needs a decision. In the TUI,
Snow opens a centered question card, matching the model and settings panels.
Select an answer or type in its bordered input field. Enter accepts, Escape
declines, and Tab/Shift+Tab moves between questions while preserving drafts.
Use Ctrl+V to paste and Shift+Enter or Ctrl+J for a new line. Answers are submitted separately
from tool permission approval.

Print and JSON modes have no interactive question broker and fail closed. SDK
and RPC hosts must explicitly install or enable a trusted input broker.

The complete cross-surface contract is in the repository's
[model-requested input
reference](https://github.com/elmissouri16/snow-core/blob/main/docs/user-input.md).

## Choose a runtime mode

| Mode | Invocation | Use it for |
|---|---|---|
| TUI | `snow` | Interactive coding, approvals, sessions, and settings |
| Resume | `snow resume [path]` | Continue a saved conversation |
| Print | `snow -p "prompt"` | Human-readable one-shot output |
| JSON | `snow --mode json -p "prompt"` | One normalized event per JSONL line |
| RPC | `snow --mode rpc` | Long-lived control from another process |
| Code editor | `snow acp` | Agent inside an ACP editor; see [Code editors](editors.md) |
| Web manager | `snow --mode web` | Authenticated manager shell; startup itself runs no agent |

Supplying `-p` selects print behavior unless `--mode json` or `--mode rpc` is
set. Print and JSON modes require a nonblank prompt. RPC keeps standard input
open for commands and ignores `-p`.

The complete RPC contract remains available in the repository's
[JSONL RPC reference](https://github.com/elmissouri16/snow-core/blob/main/docs/rpc.md).

### Try the local web manager shell

```sh
snow --mode web
```

No networking setup or extra flag is required. If Snow finds an active private
IPv4 address, it binds that address and `127.0.0.1` on port 7331; otherwise it
uses an IPv6 ULA plus IPv4 localhost, and with no private address it serves
localhost directly. Startup groups access, pairing, and security details instead
of printing one long diagnostic paragraph. It prints both usable URLs, for example:

```text
Access
  LAN URL:   http://192.168.1.50:7331
  Local URL: http://127.0.0.1:7331
```

When startup is attached to a terminal that is wide enough, it also prints a
compact QR code for the LAN URL. Scan it from another device on the same
network, then enter the separately printed pairing code in the browser. The pairing credential is never embedded in
the URL or QR code. Shell-redirected or file-captured output remains plain text
and omits the QR code.

Both listeners serve the same manager directly while enforcing their own exact
Host/Origin boundary. Local browsing remains on `127.0.0.1`; LAN devices use the
private-address URL. Cookies are host-only and use separate local/LAN names, so a
browser that switches between the two origins must pair each origin separately
with the printed code. There are no certificates, CA installation, DNS, or
proxy steps in the normal workflow. Pairing authenticates the browser, but HTTP does **not**
encrypt the pairing code, session cookie, prompts, responses, or tool output.
Use this only on a trusted home/work LAN; do not use it on public Wi-Fi or expose
port 7331 through a router. Snow does not modify firewall or router settings.
Guest-Wi-Fi client isolation, VLANs, or a host firewall may still block access.

The Web Manager has no HTTPS, certificate, saved-profile, DNS-origin, or
trusted-proxy mode. Browsers that force HTTPS must allow this explicit `http://`
private-IP URL; accepting HTTPS without a certificate is not possible.

Open the printed URL and enter the pairing code from the terminal. The code is
reusable for up to **30 days**, survives manager restarts, and expires at the time
printed on startup. Browser access can rotate it immediately without signing out
existing browsers. Paired browsers also survive restarts, with 30-day absolute
and idle limits and at most eight browsers. The first upgrade to direct localhost
service revokes older unscoped browser sessions once because their stored tokens
cannot prove whether they belonged to the local or LAN origin; the persisted
pairing code remains valid for re-pairing. Sign out revokes the current browser;
**Revoke all browsers** revokes every browser and rotates the code. Restart to
print that replacement code. Credentials are stored privately under
`$SNOW_HOME/manager/access.json`; keep this file and terminal captures private.
Pairing attempts are capped globally at 20 per minute and at ten per admitted
network source, with bounded in-memory source tracking. The persisted global cap
survives restarts; client addresses do not.

After installing an updated Snow build, stop and restart the foreground manager
and activate fresh workers. A browser reload or reconnect does not replace an
already-running manager/worker executable; use documentation matching that build.

#### Activity and workspace organization

**Activity** is a read-only overview of at most **100 registered projects**. It
shows host-running work, permissions/questions needing attention, failures,
recovery hints and queued/review counts. Counts can overlap; a host-running badge
is not evidence that a browser is connected. Cards are navigation links, not
permission, Stop or execution authority. Activity reads registry metadata and
in-memory public state, never activates a worker or scans saved conversations.
A saved-session link that no longer matches the live session is rejected rather
than silently controlling another conversation.

**Organize workspaces** changes manager metadata only. Rename a workspace label,
pin/unpin it, or explicitly archive/restore its registration. Neither archive nor
**Remove workspace** deletes project files or saved sessions. Close a live
workspace before archiving it; removing one offers to close its live session
for you. Restore retains the original registration ID and
requires the same canonical folder path and device/inode identity, no active
alias/duplicate, and room within the **100-active-project** limit. It does not
activate work or recreate a missing directory.

Saved conversations support manager-only pin/archive/restore flags, not a
session-file rewrite. **Archive conversation** acts on one click; **Restore
conversation** reverses it. Unlike workspace archive or permanent deletion, this
reversible metadata change has no extra confirmation step.
Close the project's worker first: each action rechecks the
exact session's membership on a fresh read-only catalog page. Flags are bounded to
**1,000 sessions per project / 10,000 total**. Catalog and archived-registration
pages contain at most **25 entries**, with navigation bounded at offset 10,000.
Title search and archived filtering apply to the **loaded page only**, not every
session or transcript; they do not change catalog pagination. A pin is metadata,
not a guarantee that every pinned conversation has been loaded.

#### Browser inventory

**Browser access** lists paired browsers using independent public IDs, coarse
browser labels, creation/last-seen/expiry times and a current-browser marker.
Last seen is approximate after restart. Revoke a selected browser, including
this one, without revoking the others; IDs are targets, not credentials. An open
SSE stream rechecks authority approximately every five seconds, not immediately.
Revoking access does **not** stop agent work. Use the worker's explicit Stop/Close
controls separately when that is your intent.

#### Model defaults and provider status

**Settings → General** holds the appearance choice, **Model defaults** and
**Providers**. Opening Settings reads nothing from the host. **Load** fetches the
saved defaults for the chosen scope (everywhere, or one workspace) through a
short-lived control worker: no agent, provider connection or tool runs. Each
default is one control: pick a value, or leave it on **Inherit** to use the
effective default shown beside it. Clearing a value removes the explicit
setting. **Save** writes only what changed, against the loaded revision; a
conflict asks you to load again.

Global defaults cover provider/model, thinking, reasoning summary and text
verbosity. Workspace defaults cover provider/model and thinking and are stored
in the operator's `project_selections`, not in the project. They apply to
**workers started later**, never to the open conversation, which keeps its own
settings.

**Check sign-in status** reads saved credentials locally and reports signed in,
expired or not signed in per provider; it is not a network test. Settings
never signs in: use **Accounts & sign-in…** from an open conversation (see
[Accounts and sign-in](#accounts-and-sign-in)) or `snow login` on the host. See
[configuration scopes](configuration.md#local-web-manager-settings-scopes).

#### Canvas: files the agent is editing

When the agent writes or edits a file, a **Canvas** pane opens beside the
chat on that file and keeps it current while the turn runs, with a tab for
each file touched in this session (most recent first) and a **Live** marker
during the turn. Each turn that wrote files also gets a **files changed** card under its tool
rows; clicking a file opens it in the canvas. Open the canvas any time with
**Canvas · edited files** in the conversation menu or `/canvas`; **Open on edits** controls whether it opens
by itself. The pane is read-only and uses the same bounded, pinned-root file
reads as the Files inspector. Which files changed comes only from the public
result text of the write and edit tools ("Wrote … to path"), never from tool
arguments. On a phone the canvas covers the chat; close it to return.

#### Find in conversation

**Find in conversation** in the conversation menu, the `/find` command, or
⌘/Ctrl+F while the chat has focus opens a search bar above the transcript.
Matches in the loaded messages are highlighted, the bar shows "3 of 12",
Enter and Shift+Enter step through them, and Escape closes it. It searches
what is on screen, not the whole saved session.

#### Live turn indicator

While a turn runs, the line above the composer says what the worker is doing:
**Thinking…** with elapsed seconds while the model reasons, **Reading a
file…**, **Running a command…** or a similar label for the current tool call,
and **Writing…** while the answer streams; a **Thought for 12s** note appears
once reasoning ends. These labels come from public state only. Reasoning text
and tool arguments are never sent to the browser; the terminal TUI remains the
place to read them.

#### Subagents and project initialization

**Subagents…** in the conversation menu (or `/agent`) lists the child agents
the worker has spawned with their path, role, model, status, duration and
result or error, refreshing every few seconds while any are running. It is
read-only; **Stop** on the main turn cancels the whole run. `/init` runs the
same AGENTS.md and project-configuration initialization turn as the TUI: the
worker composes the prompt and its file writes go through the normal
permission cards.

#### MCP server status

**MCP servers…** in the conversation menu (or `/mcp`) lists the MCP servers
the activated worker negotiated, with transport, connection state, protocol
version, tool count and the worker's last message, as the TUI's `/mcp` does.
It is read-only: servers are configured on the host and are never started,
reconnected or edited from the browser.

#### Accounts and sign-in

An activated conversation can sign in to providers the same way the TUI's
`/login` does. Open **Accounts & sign-in…** from the conversation's `⋯` menu,
the control row above the transcript, the `/login` or `/logout` composer
command, or the **Sign in…** button that appears on a "login required" error.
The panel lists every provider the worker knows with its local credential state
(signed in, expired, invalid, not signed in) and the worker's own account ID.

Sign-in runs inside that project's worker on the Snow host, so the resulting
tokens are stored on the host for every Snow surface and are never shown in
the browser. The available methods depend on the browser's origin:

| Method | Local URL (`127.0.0.1`) | LAN URL |
|---|---|---|
| ChatGPT device code | Yes | Yes |
| ChatGPT browser OAuth | Yes | No (its callback port is on the host) |
| API key | Yes | No (the key would travel over unencrypted HTTP) |

A device-code sign-in shows the code and the provider URL to open on any
device; the panel polls the worker until the provider confirms, fails, or you
press **Cancel sign-in**. Only one sign-in runs at a time, and the composer and
other session controls stay reserved while it runs. Once sign-in completes the
panel refreshes provider status and model discovery; a conversation that
started on the placeholder model `default` because no catalog was reachable
picks up the configured model automatically. **Sign out** removes the stored
credential for that provider on the host after an inline confirmation.

#### Workspace layout

The web UI opens on a dark, conversation-first landing page, closely matching
DeepSeek Harness's workspace layout while retaining Snow's identity and controls.
A full-height **Workspaces** sidebar contains registered folders, saved sessions,
project-name search, and **New session**. **Settings** at the bottom opens a
sectioned dialog: **General** for Light/Dark appearance, **Workspaces** for real
workspace navigation and management, and **Browser access** for pairing,
revocation, and sign-out. A saved light preference is honored; otherwise the
default is dark.

You can write a message on the home screen before starting anything. Choose a
workspace from the centered picker, then **Continue** to its Start/Resume page.
Continue without a selection opens the picker. Selecting a workspace on home
keeps your draft in place; sidebar links still browse projects directly. The
picker's **Add workspace** path also keeps the draft through folder registration.

Drafts stay in this tab's memory, never in URLs or browser storage; a full reload
or closing the tab clears them. Your draft remains visible during activation
and moves into the conversation composer afterward, ready for review and an
explicit **Send**. It is never auto-sent or used to replace an existing draft.
If the conversation already has a draft or a message edit in progress, the
startup draft stays in a separate notice with Edit/Discard controls; finish the
edit and clear the conversation draft before choosing **Use draft**.

Each workspace has an independent disclosure arrow and an indented session list.
Several workspaces can remain expanded while you read or switch sessions; the
sidebar does not become a separate catalog page. Lists load lazily in 25-entry
pages with explicit **Load more** and retry/unavailable states. Live inventories
are limited to 100 sessions. Expanding a workspace performs a session-only read:
it never activates an agent, discovers models, or contacts a model provider.
Expansion and bounded metadata are remembered in this tab, not durable settings.

Registering a workspace opens an empty **New session** draft without creating a
session or starting a runtime. Opening a cold workspace normally restores the
last session you viewed in this tab if it is still available, otherwise its most
recent saved session. That project-level navigation and direct URL/reload remain
passive: saved messages appear in the central conversation surface with **Resume
session** in the composer seat. Deliberately selecting a saved conversation in
the same tab resumes it directly when workspace trust is already remembered;
the row selection is the activation action. Untrusted workspaces stop at the
trust confirmation instead. A workspace with no sessions shows **Start session**
or **Trust & start**. The cold textarea remains editable before manual
Start/Resume, but starting does not send its text. A draft owned
by another cold session stays retained instead of being overwritten. Automatic
transfer requires the exact acknowledged workspace, session and runtime instance.
Existing session cleanup still applies: switching away from an unused, unnamed
empty session can remove it. Name it or send a message if you want it retained in
saved history; a tab-only draft is not a saved message.

The workspace/session sidebar keeps its open search, filter and scroll position
when you browse. On desktop, a focused list row keeps focus after navigation
instead of jumping into the conversation; moving focus elsewhere while a read
is pending does not pull it back. Rapid sidebar selections supersede older
pending reads. Closing the current conversation's sidebar Rename dialog returns
focus to its row. Expanding lists, project-level navigation, direct URLs, reloads
and modified link clicks remain read-only. An ordinary same-tab saved-conversation
row selection is deliberately different: with remembered workspace trust, that
click resumes the exact selected session once and enters its live conversation.

Starting a worker always requires an explicit action. On first activation,
confirm **I trust this workspace. Remember my choice…**. That choice survives
manager restarts for this exact registered folder and applies to this manager’s
paired browsers. Later project/deep-link visits show compact **Start session** or
**Resume session** controls instead of repeating the trust checkbox and warning;
a deliberate sidebar saved-conversation selection serves as Resume. Passive
page loading starts nothing, and trust does not grant tools Allow permissions.
New sessions still start in Ask; resumed sessions restore their saved policy. The
saved-policy reminder remains available under **Startup settings** without
occupying the default Resume form.

Use **Forget trust** beside the workspace under **Settings → Workspaces** to require
confirmation again. This affects future starts, not already-running workers.
Removing or archiving a registration clears remembered trust; restoring or
re-registering requires fresh consent. Missing or replaced folders cannot use
remembered consent. Existing registrations are not automatically trusted by an
update: confirm once after installing this feature. This is separate from CLI
`/trust`, which governs project extensions.
Each workspace row also has a chat-plus **New session** action and an actions
ellipsis. In a cold workspace, New opens the empty draft without starting a
worker. In a live workspace it uses the existing guarded session-switch workflow.
For another live workspace, the explicit click mounts and verifies that owner
before requesting New or the selected session—once, never through a mutation on
GET. Disconnection, a replacement owner or superseding navigation cancels the
pending intent rather than retrying it. Active turns still require **Stop &
switch** confirmation; queued work and unknown outcomes keep their existing
blocks. A direct mismatched saved-session URL never switches a live owner.
While a cross-workspace selection is being checked, the conversation area shows
**Opening selected conversation…** rather than flashing the previous session's
history or draft. A verified idle switch keeps its composer layout stable while
connecting the replacement subscription; real errors and Stop confirmations
remain visible.

Each supported session row has one **⋯** actions menu. Choose **Delete session**
from that menu, review the session name and permanent-deletion warning, then check
the confirmation before deleting. The current session's menu also offers Rename;
delete icons are not displayed directly beside session names. This removes that conversation and its managed
private session data, not workspace files; there is no undo. The currently active
session cannot be deleted: switch to another session or explicitly close the
workspace first. Running work, retained queue/goal guards, ownership changes, and
another process holding the database can reject deletion. Cold deletion uses a
runtime-free control worker and does not activate an agent, read provider
configuration, discover models, or create a replacement saved session.

After deleting the saved session you are viewing, Snow opens the empty **New
session** view without starting or sending anything. A matching startup draft is
retained in the tab and retargeted to that new draft; other session drafts stay
separate. An unsuccessful or interrupted request is never automatically retried;
if deletion cannot be confirmed, refresh the list and review the actual state
before taking further action. Removal may already have happened even when a
cleanup or connection error is reported.

**Workspace settings…** opens the Project inspector tab, while
**Remove workspace…** opens a confirmation dialog in place (also available as
the × beside each workspace under Settings → Workspaces). Tick the box and
confirm: the manager entry goes away, files and saved sessions stay on disk,
and a live session is closed first because the confirmation says so. Errors
show inside the dialog. The inspector's own removal form behaves the same way
and never leaves the page on an error.
Text inputs, search fields, textareas and selects use a thin blue focus edge
inside the field boundary, without a detached halo or a size change. Compound
fields such as the composer and free-text answers highlight their outer field
once, rather than outlining the inner textarea too. Buttons, links, checkboxes
and radio controls retain their separate keyboard-focus treatment.

After activation, the compact composer stays in a non-scrolling seat below an
adaptively sized transcript with 16px vertical insets. Multiline drafts grow from
the normal 36px editor floor to a viewport-aware cap of at most 336px, then scroll
inside the editor; clearing or restoring a draft recalculates its height. Pending questions or approvals replace the normal
composer in that same seat; the prompt draft remains mounted and is restored
when attention clears. Its toolbar contains a separate Default/Plan control, a
model-only picker, a context/usage indicator, and Send (replaced by Stop during active work).
Supported **Goal**, **Thinking: current level**, and **Compact context** controls
are directly in the composer toolbar. Goal toggles local composition intent:
type the objective in the existing editor and submit **Start goal run** to start
work. Toggling alone does nothing to an existing goal or run. Thinking opens a
compact model-capability-driven level dropdown; selecting a different level
applies it immediately to this session, without an Apply step. Compact starts
compaction immediately. Send, pending admission and the square Stop icon share
a fixed footprint; accessible names and tooltips identify their exact action.
Conversation actions live in the header ellipsis; the current sidebar session
also offers Rename. In an activated conversation, that menu also opens supported
**Conversation versions**, **Thread goal**, **Managed processes**, **Thinking &
response**, **Compact context**, and **Steer current run…** controls. Availability
comes from each existing runtime controller; opening the menu does not inspect,
start, restore, compact, or steer anything. Runtime Close and Files/Changes stay
separate header controls. These are Snow capabilities presented through
Harness-inspired menus, not claims that Harness provides the same features.

Runtime panels use bounded dialogs with a persistent title/Close row and a
separately scrolling body. Refresh and Stop keep normal text-button sizing;
Versions becomes one column on narrow screens. Closing returns focus to the
visible opener. Thinking uses a native anchored popover instead of a modal;
Escape and successful selection return to its composer trigger. Its secondary
**Response settings…** action opens the summary/verbosity dialog. Managed process
inventory polling runs only while its dialog is open and visible; closing it
does not stop processes. Goal status and Details sit above the composer;
compaction and steering status remain in a bounded conversation region.

Assistant and public-plan messages render sanitized Markdown,
with message/code copy controls; user input remains literal text. Public tool
activity uses compact disclosures at its chronological position in the live
transcript: calls stay before the following answer and do not collect below later
requests. Live tool-step markers are explicit runtime event positions, not claims
of persisted message identity. Legacy or bounded-out activity without a retained
marker stays in a separately labeled unassociated fallback rather than being
assigned to the latest answer.
Files/Changes remains closed until explicitly opened. Desktop navigation can
collapse to an icon rail; below 768px it becomes a keyboard-accessible drawer.
Menus are viewport-clamped with independently scrolling choices and a fixed
action footer. Files/Changes uses a side pane above 1100px, stacked panes at
768–1100px, and a full-height sheet below 768px. Files and Changes expose bounded
read-only host views, not an editor. The Project tab shows host/project metadata
and the explicit metadata-only registration-removal form; it is not a runtime
settings editor.

On wide conversation columns, drag either margin beside the transcript to
resize the centered chat and composer together. The width is a browser-local
appearance preference, not a project setting or runtime command. Shrinking the
window or opening the inspector clamps the displayed width without overwriting
a wider saved preference; narrow columns hide the handles. Keyboard users can
Tab to a width handle, use Left/Right to move that edge (Shift uses larger steps),
and press Home to restore automatic width. Escape cancels a drag without saving.
If browser storage is unavailable, resizing still works in the mounted conversation.

The transcript is its own scroll area. Scrolling upward releases automatic
following; updates preserve an identified visible message/activity anchor instead
of pulling you back to the bottom. **Jump to latest**, an accepted send, or
deliberately scrolling down into the tail resumes following. The jump control
uses the measured composer/attention seat, including viewport changes, rather
than a fixed guessed composer height. Drafts and scroll positions are tab-memory
conveniences, not durable recovery.

#### Stop a turn or edit an earlier message

During active work, **Stop** replaces Send. When a prompt is still being sent,
a current running snapshot must first confirm which turn is active. The real
manager then accepts a turn-bound cancellation request even while RPC admission
is pending. **Stopping…** means cancellation was requested, not that the agent
has already stopped: the composer becomes ready only after authoritative turn
completion and the cancellation control has finished. Pending questions and approvals offer **Stop turn** in the same
composer seat. Duplicate clicks do not dispatch repeated cancellation, and an
old cancellation cannot target a later prompt. Disconnected or uncertain browser
state does not authorize a new cancellation or silently retry it.

Stopping does **not** roll back file writes, commands, network requests or other
side effects already performed. Partial saved history remains. Review an unknown
outcome before continuing; never resend a mutating request merely to refresh the
screen.

In an idle, connected live conversation, choose **Edit & resend** on an eligible
user message. Snow loads its complete saved text into the composer. Edit it—or
leave it unchanged to regenerate—and explicitly choose Send. The selected message
is **replaced on the active conversation path**, its following replies and tool
rows disappear from that path, and Snow generates a new continuation from there.
It does not append an edited copy beneath the old replies or create another chat.
The conversation identity and title stay the same.

Opening the editor only prepares the edit: it does not change history or start a
provider. Cancel restores the earlier draft and selection. Previous drafts and
text typed during pending requests are preserved in bounded tab memory, not
durable storage. If an edit expires, the conversation changes, or the result is
uncertain, Snow does not silently fall back to a normal prompt or retry the edit.

The original history remains append-only internally, on an inactive branch; it
is not erased from storage. Editing does **not** undo earlier file changes,
commands, or other tool effects. The initial edit operation supports complete
plain-text user input up to 64 KiB, without attachments or plugin transformations;
active goals, subagents and recovered queued input must be settled first.
Truncated or unsupported sources are not executable replacements. Inactive saved
history does not automatically start a worker or send a prompt. Older hosts
without historical editing may offer the separate **Use as new prompt** action,
which explicitly copies text for a new message instead of editing history.

#### Versions: review and restore conversation history

In an already activated conversation, **Versions** lists bounded saved branches
(up to 100 per page) and previews their public history (up to 64 messages per
page). Opening or paging a preview neither changes the active branch nor invokes
a provider. It is a conversation-history view, not a Git/worktree version browser.

Choose **Restore** and explicitly confirm the reviewed target. Preparation binds
the exact worker/session, current source branch/tip and target branch/tip to a
**single-use token valid for two minutes**. Commit rechecks those identities;
stale or uncertain outcomes are not retried. Restore requires an idle worker
with no pending attention, active/nonterminal goal conflict or retained queue.
It selects the saved conversation path while preserving append-only history,
current model and permission authority, and applying the target branch's
**authoritative saved Default/Plan mode**. It stays idle: no provider replay,
queued work, filesystem undo or command rollback occurs. Restore does not restore
old permissions or resurrect another session's control handles.

#### Fork/rename history and compact context

**Versions** additionally offers **Fork branch here**, **Create detached
conversation**, and **Rename selected branch**. Enter a name and click Rename or
Create once; these actions do not need another confirmation or checkbox.
Forking **and activating** a branch still asks you to confirm the active-history
change. These controls require an inspected idle worker with exact session,
source/target branch tips, names and revision. The
store rechecks the transaction's authority before writing. Forking an ordinary
branch activates that new conversation branch; a detached conversation fork
creates saved history but does **not** open it. Branch rename changes metadata
only. No operation replays tools/prompts, rolls back project files, creates a
Git worktree, or resumes a saved goal. Passive Versions/history reads do none of
these mutations; stale/unknown results require review rather than retry.

Click **Compact context** using the icon in the live composer's action row
(or the same action in the conversation menu) to start compaction immediately.
There is no popup, review step or consent checkbox: the explicit click authorizes
one request. The tooltip notes that this uses provider tokens. Progress, results
and errors appear in a bounded notification above the composer, without resizing
the chat or changing its scroll position. When nothing needs compacting, it reports
**No compaction was needed** without showing the ordinary chat Working indicator.
Terminal feedback can be dismissed; dismissal never sends a request or changes
runtime state. Your unsent draft stays intact. **Queue next** is not offered for
compaction. The composer's **Stop** still cancels the whole compaction run.

The click captures the current session, branch, tip and revision, which the
existing admission layer and server recheck before starting work. This is real
provider work, not a read-only counter refresh. Pending attention, retained queue
work, nonterminal goal conflicts and uncertain outcomes block admission; repeated
clicks during admission or execution do not start another run. Nothing is retried
automatically. The run keeps ownership until terminal completion: progress saying
a summary is done is not proof the run has completed. Manual compaction is
available in Plan Mode and preserves that mode, append-only exact history and
safe tool pairing while reducing provider-facing context. Ordinary prompt
completion refreshes the authoritative branch tip before advertising idle
readiness, so subsequent compaction captures the newly completed history without
an extra user inspection or retry.

#### Current-session reasoning and recorded cost

Open **Thinking: current level** in the composer (also available as **Thinking &
response** in the conversation menu). Opening performs a read-only inspection
of the current model's local capabilities; it does not discover models or contact
a provider. Select an advertised level to apply it directly and close the picker.
Choosing the already-current level only closes it; Escape or outside click also
dismisses it without a write. There is no universal hardcoded level list or
separate Apply workflow. Busy controls retain the last reported level without
reflowing the composer; their disabled/busy state and tooltip indicate availability.
An unverified update shows **Unverified**, retains the recovery fence and never
replays automatically.

Changes require idle, exact session/branch/tip/model/mode/permission/revision
authority and update **only the current runtime**. They do not write config or
session history. The chosen preferences are saved with the conversation and
come back when the session is reopened, including after the worker or manager
restarts. Default and Plan retain independent thinking settings. Changing thinking does not switch
collaboration mode, grant tool permissions or start work.

Reasoning summary and text verbosity are separate from thinking levels. The
secondary **Response settings…** option opens their capability-derived controls;
choose a preference/value there and click **Apply session-only update** once.
There is no additional review or consent checkbox.

The composer's **Context & usage** popup shows compact context, token-usage and
cost rows. **Details** opens the accounting and approximation explanations;
Back or Escape returns to the summary. Unchanged metrics stay in place during
live updates, and unavailable values remain explicitly **Unknown**.

Usage may show a **recorded cost estimate** with its currency. Unknown cost is
not zero; invalid or mixed currencies stay unknown instead of being summed.
Known amounts can cover only priced usage while other requests are unpriced.
This is neither a complete bill nor a spending/billing cap.

#### Steer current run versus Queue next

**Steer current run** sends native steering to the exact admitted ordinary run;
it is not a queued follow-up or an immediate promise to interrupt a tool. The
receipt means **accepted**, not delivered. The status can later become delivered,
discarded or uncertain. A delayed/failed POST may already have delivered input;
review its outcome rather than submitting the same steering again. A receipt
arriving after run completion still belongs to that original run, not a newer
conversation or draft. Goal runs and manual compaction do not accept this control.

If the steering response is lost, **Stop** remains available only for the exact
captured run; it cannot cancel a replacement run. Once that run is idle, choose
**Keep draft and dismiss** to retain the steering text and uncertainty while
releasing the panel. Then review the shared uncertainty notice and choose
**Reviewed** separately to release Send and Close. Neither action proves delivery
or retries steering; a later submission is a new explicit request.

Steering and Queue next share the bounds of **eight pending/review inputs**,
**64 KiB per input**, and **256 KiB total**. They use the existing serial agent
loop, not a browser scheduler. Neither reconnect nor Stop automatically replays
uncertain/discarded steering. Queue next remains the distinct natural-follow-up
workflow described below.

#### Start or resume a Thread Goal

In a connected, idle conversation, inspect **Thread Goal** and explicitly choose
**Start goal** with an objective and optional positive token budget, or **Resume
goal** for the reviewed eligible saved goal. Saved goals remain deferred on
activation, switching, restore and reconnect; reading them never starts work.
The controls bind the exact worker, session, branch, tip and existing goal, plus
the reviewed public-state revision. If these change, refresh and review again;
Snow does not silently replace an unfinished goal. Plan Mode rejects Start/Resume.

One correlated goal-run handle owns many serial native turns, including retries
and compaction. **Stop ends the whole run**, including gaps between turns; one
turn's completion does not release that ownership. A run ending does not mean the
objective is complete: inspect its separate semantic goal status (`paused`,
`blocked`, `usage_limited`, `budget_limited`, `complete`, or deferred `active`).
The optional budget stops further substantive work, not in-flight usage or all
billing; see [Thread Goals](goals.md#use-goals-in-the-local-web-manager).

Ordinary prompts cannot create or update goals through model tool calls: this
worker's goal tools are neither exposed nor dispatched for ordinary turns.
Explicit goal runs use only their owning goal; there is no browser goal-replacement
or autonomous goal-creation workflow. Resolve retained queue/review work first.

#### Managed processes

The fixed worker profile enables `process_start`, `process_status`, `process_logs`,
`process_stop` and `process_list` alongside the ordinary builtins. Agent process
launches still pass normal hard-policy and permission gates and run with host OS
privileges. **Processes** itself is an inspector, not an arbitrary command form:
it lists at most 128 managed records and reads at most **32 KiB of logs per page**,
with cursors and omitted-byte indicators. Logs are untrusted plain text, not HTML.

Every list/log/Stop request names the exact live session; logs and Stop additionally
name an opaque managed-process handle, never an OS PID. **Stop process** requires
Default mode, the agent's actual hard invocation policy, and an Allow decision
from the current noninteractive permission state. Ask without an applicable
remembered allow fails closed: this control opens no second approval broker and
cannot override Deny or Plan. The inspector is not a remembered-grant editor.
Switching sessions and manager shutdown stop managed processes; arbitrary detached
descendants and effects already performed are not contained or rolled back.

#### Queue next while Snow works

During an ordinary admitted prompt run, **Queue next** explicitly submits a follow-up for after
the current reply naturally finishes. It does not interrupt the reply or bypass
its tools, approvals or questions. The pending-work panel is separate from your
unsent composer draft. A queued input enters chat history only when the worker
actually delivers it—not when you add it to the panel.

You can edit or remove an item before delivery starts. Updates are checked
against its exact identity and queue revision; if delivery wins the race, the
edit is rejected rather than applied to another request. The queue accepts up to
**eight pending/review inputs combined**, each at most **64 KiB**, with
**256 KiB** of text in total. Enqueueing clears only the draft that was actually submitted;
concurrent typing is kept.

**Stop ends the admitted run and its queued continuations.** Unsent accepted
items are retained for review rather than automatically executed after a cancel,
failure or limit. An uncertain item is labeled as possibly delivered, not as a
safe retry. Copying review text to the draft never sends it; any new submission
requires an explicit action. A turn ending before enqueue admission does not
silently convert Queue next into Send.

This queue belongs to the **live worker**, not a durable scheduler. Reconnecting
to that worker reads its current state without replay. Closing/restarting a
worker or the manager does not resume pending work; copy text you need before
closing. Items never migrate to another chat or project. Delivered queued inputs
have durable input boundaries so eligible messages still support historical
editing and regeneration after reopening.

Retained queue/review items must be resolved before Start goal or Resume goal.
**Queue next is disabled during a goal run**; it cannot splice another objective
into the goal's serial turns.

#### Regenerate a reply

Choose **Regenerate** under an eligible completed assistant reply, then confirm.
Snow restarts that reply's entire turn from its **original prompt**, including
any tool work, and replaces the following conversation. The active chat contains
one copy of the original user prompt—not an additional prompt appended at the
bottom. The chat identity and title stay the same, and **Stop** remains available
while the replacement runs.

Opening or canceling the confirmation does not change history. Your composer
draft stays untouched; regeneration never copies the old prompt into it. Tool
prefaces, plans, truncated or incomplete replies, and inactive saved views do not
silently become regeneration targets. The original prompt must meet the same
plain-text and safe-history requirements as editing.

**Tools may run again.** Earlier file changes and commands are not undone; the
current permission policy still applies. The original conversation remains
internally preserved, but is no longer the active path. Unknown outcomes are
never automatically retried. Settle active work before regenerating and review
any uncertain outcome explicitly.

#### Choose a folder on the Snow host

The quickest add is a name: type `my-project` and the manager creates
`<projects folder>/my-project` and registers it. The projects folder defaults to
`~/snow-projects` and can be changed under **Settings → Workspaces → Projects
folder**; the folder browser and the create/clone operations start there too.
An absolute path always means an existing folder of your choosing and is never
created for you.

Choose **Add workspace** beside Workspaces, or under **Settings → Workspaces**,
then the host-folder browser. It lists directories **on the
machine running Snow**, inside the manager UI—not directories on the accessing
device, a browser upload API, or a desktop dialog on the server. Navigate Home,
Up, and directory entries, then **Select this folder**. You can also enter an
absolute host path manually. Only directory names are listed; file contents are
not uploaded or read by the picker. Listings scan at most 256 entries per page
and 4,096 per directory; use a direct path if the listing is limited. Host OS
permissions apply, and inaccessible folders cannot be browsed.

Register the existing directory with an optional name, then select a project
and saved conversation. Registration alone never activates a runtime. Removing
a registration requires confirmation and retains all project files and session
databases; close a live session first. Up to 100 projects persist in
`$SNOW_HOME/manager/manager.db` (default `~/.snow/manager/manager.db`), owned by one
foreground manager at a time. Missing/replaced roots stay visible but cannot be
activated; remove and register a changed root again deliberately.

#### Create or clone a host project

**Create / clone projects & operations** selects a parent directory on the Snow
host and creates one new child folder, either empty or from an **anonymous HTTPS**
Git repository. This uses the host user's filesystem authority, **not** a
startup-root allowlist or filesystem sandbox. The browser cannot supply an
arbitrary command. The selected canonical parent and its directory identity are
bound to this browser/manager by a five-minute grant; existing destinations are
never adopted or overwritten. SSH, credential-bearing URLs, local/file clones
and authenticated clone profiles are not supported.

Admission is durable before execution, with one active operation, no job queue,
at most 128 retained records and 32 records per page. The worker first creates
and pins the child, then waits for the manager to durably acknowledge that exact
identity before clone network work can start. Repeated admission for the same
operation and payload returns the recorded operation rather than rerunning it.

Successful create/clone completion stops at **awaiting registration**. Review the
recorded destination and explicitly choose **Register**; that separate action
checks the operation revision and directory identity before adding the project.
Success, Get/List, reconciliation and manager restart never register it
automatically. Registration never activates a runtime or opens a conversation.
If registration fails or its outcome is uncertain, inspect and review again
rather than automatically retrying. **Cancel** requests worker cleanup; it is not proof cleanup
has finished. **Reconcile** observes recorded/current identity only, without
restarting execution or registering. Interrupted or uncertain outcomes remain
for explicit review. **Dismiss** removes settled operation metadata only, never
the folder or a partial clone. There is no automatic recovery retry or deletion.

Creating an empty directory does not require Git. Clone admission validates the
fixed absolute Git executable before allocating a clone handle; an unavailable
selection fails without searching PATH or falling back to another executable.
Clones use that executable and a trusted descriptor-based helper, a separate
process group and worker-liveness pipe. The operation timeout is ten minutes;
Git output is budgeted at 64 KiB and is not exposed as a terminal/log stream.
Cancellation gives the group two seconds after TERM before forced termination.
These are time/output limits, **not** disk-size or network-transfer quotas and
not a process/network sandbox. Browser disconnection leaves admitted operations
running; manager shutdown cancels and joins its operation workers. Review failed
or partial destinations on the host; Snow does not clean them up by deleting them.

#### Saved history and live conversations

The catalog shows **inactive supported SQLite sessions only**. Live/locked,
unleased, WAL/recovery-dependent, invalid, child, empty nondurable, or larger
than 64 MiB databases are omitted; an empty list does not prove no saved sessions
exist. Close an active terminal session and refresh. Text history follows the
saved current branch, including pre-compaction history, but excludes thinking,
tool calls/results, images and provider-private state. Pages contain up to 25
entries with explicit truncation notices. Session storage still comes from
`SNOW_SESSIONS_DIR` or `~/.snow/sessions`, independently of `SNOW_HOME`; relative
overrides resolve at manager startup, before workers change directories. Runtime,
catalog, CONTROL and project-operation workers all capture the same absolute
operator `SNOW_HOME` and independently resolved session root before changing CWD.
Manager storage is absolute too; host-control and project-operation backends use
the registry’s canonical directory. A storage-root resolution failure disables
worker startup rather than inheriting ambiguous relative paths.

Each catalog read uses a short-lived `snow --mode rpc --rpc-startup catalog`
worker with fixed arguments and the selected project CWD. At most two reads run
concurrently without a queue or idle pool. Catalog startup bypasses app,
configuration, credentials, instructions, extension and provider initialization.

To work, explicitly activate a new session or a saved session. A deliberate
same-tab saved-conversation selection is the activation action when workspace
trust is remembered; project navigation, direct URLs, reloads and modified clicks
remain passive. Activation uses the host's configured provider/model; if those
defaults cannot start, configure them on the host first. After activation, use the discovered
provider-grouped model picker rather than typing identities. Activation starts a separate
Snow RPC worker, loads host configuration and applicable trusted project
instructions, may discover provider models, and **defers any saved goal**. It
does not send a prompt. New sessions start with permission mode `ask`; explicitly
resuming a saved session can restore its saved policy. The live profile disables plugins and debug capture, while enabling configured
MCP servers and bounded subagents. Global MCP declarations load normally;
project MCP declarations still require the same separate CLI extension trust as
the TUI. MCP tools and shell-capable child agents use the saved session
permission policy, including browser approval cards in `ask`. The first start
after upgrading to this expanded worker profile revokes older remembered
workspace trust and requires reviewing the new activation disclosure. Installed skills
follow the workspace's saved next-start policy and are enabled by default for
newly registered projects.
Disable or re-enable them with the **Skills** toggle under **Settings → Workspaces**;
Start and Resume repeat no checkbox. Enabling adds only the three skill lifecycle
tools and retains separate CLI extension trust. Its fixed
`managed-explicit-goals` profile enables read/glob/grep/write/edit/bash/ask_user
and the managed-process bundle. Goal tools are available only within an explicitly
admitted native goal run, not ordinary prompts. This is still **OS-privileged agent
execution, not a sandbox**.

Send a text prompt, watch text update, use Stop, and answer permission/question
cards. The attention card pages through up to 16 questions, retaining selections
and custom/free-text answers while moving back/forward or collapsing the card.
It submits the complete validated batch with exact option labels and question
identities; a recommendation is not an automatic selection. **Stop turn** cancels
the whole turn without submitting answers, not just the visible question.
Permission choices are **Allow once** or **Reject** (deny), never remembered
grants; truncated summaries cannot be allowed. The host-authority warning remains
visible outside the scrollable summary.

The composer's shield control selects the current session's **Ask / Deny /
Allow** permission policy while connected and idle. This is separate from both
Default/Plan collaboration mode and the per-request approval card. Ask requests
approval when required (existing session decisions still apply); Deny rejects
non-read-risk operations without prompting; Allow skips permission prompts.
Read-risk operations remain allowed in Ask/Deny. **None of these policies is a
sandbox.** Allow requires an explicit, unchecked risk acknowledgment before the
change is sent. Changes persist in this session, not in host configuration or
new-session defaults. Missing/unverified policy is shown as unknown, not assumed
to be Ask. Opening or dismissing the menu sends no policy change, and a failed or
uncertain change is never automatically replayed. The normal composer yields to
pending approval/question cards; policy switching is not a way to approve an
already-pending tool request. The menu keeps one short boundary note; **Details**
opens the complete policy explanation, with Back/Escape returning to the choices.

Default/Plan, permission-policy, model-selection and conversation-name changes
use bounded same-origin native JSON requests without swapping the conversation or
composer. A verified idle change retains the healthy live subscription, draft,
selection and scroll position; known labels remain stable while controls are
briefly locked. Explicit model discovery uses the same native transport and keeps
cached choices, search focus and list scroll while refreshing. Menus update existing rows instead of rebuilding their
contents; the model popup keeps a stable size through loading and retry.

Process inventory refreshes retain unchanged rows and controls. Versions refresh
keeps the previous read-only preview visible but immediately revokes its selection
and restore authority; explicitly select a version to verify it again. Actual
identity changes still clear retired data, and Files/Changes inspection retains
its stricter stale-preview clearing. Real disconnection or an uncertain response
still requires reconciliation/review—no optimistic setting changes or automatic
application-level retries.

Tool calls use compact single-line disclosures with tool-kind icons and action
titles. Completed status stays accessible without a prominent success badge;
failures, running calls and unknown outcomes remain visible. Duplicate tool-name
summaries are omitted. Expansion shows only bounded, literal public output—not
private arguments or invented result cards. Saved calls retain their associated
message; runtime-only activity is not falsely assigned to a saved message.

Live updates use one read-only SSE connection to the existing RPC event
projection, sending coalesced full public snapshots about every 75 ms when
changed. This is native browser `fetch` streaming.
The stream is bound to the activation/session instance and does not start work.
Legacy backends without subscription support retain two-second snapshot polling
(the SSE endpoint returns 501); other stream failures never trigger polling
fallback. Updates do not rebuild the composer or clear a draft. An
activation-specific identity binds actions to the selected worker. At most two projects can be live, with one worker
per project. Busy ordinary prompts are rejected; only explicit **Queue next**
uses the worker's follow-up queue, with no automatic retries. Close the worker before
removing a live project; conversation switching now uses that same worker.

### Attach files and mention context in the web composer

Choose **Attach images or files** from the **Add context (+)** menu, drop files
onto the composer, or paste an image. Supported attachments are UTF-8 text/source files and PNG, JPEG, GIF
or WebP images. Images require a vision-capable model. PDFs and other binary
formats are not supported. Each attachment appears as a compact removable chip;
images include a small local thumbnail, and long filenames are abbreviated with
the full name available on hover. The short disclosure below the chips reminds
you that Send forwards contents to the provider and saves them with the chat;
its hover text retains the full explanation. Failed or interrupted reads remain
visible and must be removed rather than silently omitted from Send.

The bottom action row keeps **Add context (+)** beside the Goal, permission and
mode controls; **Compact context** sits next to the context-usage ring on the
right. Opening **Add context** does not read files or discover skills; choose a
menu item to begin. Suggestions align with the composer width;
file rows are compact, and skill summaries stay on one line (hover for the full
description). Idle keyboard guidance remains available to assistive technology;
connection, request-outcome, and in-progress notices remain visible.

- **`/` Web commands:** start an otherwise empty draft with `/` to search the
  browser-native command palette. It exposes only capabilities with an existing
  typed Web owner—context/compaction, Default or Plan mode, goals, help,
  sign-in (`/login`, `/logout`), MCP server status (`/mcp`), model,
  permissions, processes, conversations, settings, thinking, and versions. A
  selected command invokes that owner and is never sent as a provider prompt;
  `/help` leaves a bare `/` so the whole palette is listed. TUI-only commands
  such as `/plugins`, `/agent`, `/fork`, and `/init` are not advertised. A draft that starts with `/` remains command-only: sending an
  incomplete, unsupported, or argument-bearing Web command asks you to choose
  instead of forwarding slash text to the provider, including after Send moves
  focus away from the composer.
- **`@` project files:** type `@` or choose **Add context → Project files**, filter the current folder and
  select a directory to browse deeper. Selecting a file reads and attaches its
  complete bounded text, and inserts a quoted project-relative reference.
  Simply typing a path does not read it. The existing Files inspector's
  protected-path, symlink and identity checks apply; truncated previews cannot
  be attached. Listings scan 256 entries per page with a 4,096-entry cap. A
  nonempty filter automatically consumes additional bounded pages until it
  finds a match, exhausts the directory, or reaches that cap; unfiltered
  browsing retains the explicit **More files…** row.
- **`$` skills:** type `$` or choose **Add context → Installed skills** to search installed skill names.
  Select a suggestion to insert an exact `$name ` token; selection alone does
  not activate the skill or send a message. Disabled entries cannot be selected.
  A disabled runtime explains how to enable skills at its next explicit start.
- **Keyboard:** arrows move through suggestions; plain Enter or Tab picks an
  enabled result; Escape dismisses the popup. Modified Tab, native text editing,
  and IME composition retain browser behavior. Enter remains explicit
  Send except while choosing an open slash command.

Attachments stay in tab memory, independently for each project/conversation;
there are no disk uploads or automatic sends. Sending forwards their contents
to the chosen provider and saves them in conversation history. Review files for
secrets before sending. Draft attachments survive failed/unknown requests and
permission/question takeover; successful admission removes only the submitted
items. Reloading the browser loses unsent drafts. Limits are eight attachments,
2 MiB total image bytes, 64 KiB attachment text including labels, 64 KiB prompt
text, and a 4 MiB encoded request. Oversized or unsupported content is rejected
rather than truncated. **Queue next**, **Edit & resend**, and **Reuse** remain
text-only and are disabled while attachments are present.

Sent user messages display compact image previews, including when reopening a
saved conversation. Previews are fetched separately through the paired manager,
one at a time; image bytes are not included in general status or history
snapshots. The message remains visible while an image is pending or unavailable.
Unsupported, oversized, failed or timed-out previews show **Image unavailable**
and do not retry automatically. Image-bearing messages do not offer text-only
Edit/reuse actions. These previews require an updated manager and worker; a
browser reload alone cannot upgrade an already-running process.

Installed skills are enabled by default for newly registered web workspaces.
Start and Resume inherit the saved per-project policy without repeating a
checkbox. To opt out, close the runtime and switch the workspace's **Skills** toggle under
**Settings → Workspaces**; the same toggle re-enables them. Settings are shared by
the manager's paired browsers and affect future starts only, never a running
worker. Archiving/removing the project registration clears an explicit opt-out,
so restoring or re-registering returns to the enabled default. Existing saved
preferences are preserved during upgrade.

Enabling skills admits the worker's normal installed-skill catalog, not only
the skill you mention: the model can activate applicable enabled skills too.
Project skills still require Snow's separate CLI extension trust; this option
does not grant it or alter tool permissions, plugins, MCP, or subagents.
The saved skill preference is independent of remembered project activation consent.
Conversation menus use compact, monochrome SVG icons with their existing text
labels; `$` and `@` remain visible as shortcuts in the Add context menu.

### Choose a model

Click the model selector to load the host's available provider/model pairs and
open the searchable list directly. There is no extra Load or Model submenu step.
Search locally by model name, model ID or provider; typing never sends a request
or changes the selected model. Choices are cached for the current runtime
instance. **Refresh models** explicitly reloads them; failures offer a retry,
and empty, partial or bounded inventories are labeled rather than fabricated.

Opening an uncached picker is explicit metadata work through the activated,
connected, idle worker and may contact provider discovery. Merely loading the
page does not discover models, start a second worker or select anything. The
existing discovery operation also loads saved conversations. The separate
conversation-switch menu still labels its initial discovery **Load conversations
& models** for the same reason.

Models are grouped by provider. Search keeps keyboard focus as choices arrive;
Arrow Down enters the results, Arrow Up from the first result returns to search,
and Escape closes the picker and returns focus to the model selector. Choosing a model applies that exact host pair
while idle—there is no separate Provider field or Apply form. Selecting the
current pair merely closes the menu. Selection is saved with the current
conversation and restored when that conversation is explicitly resumed after a
worker or manager restart. It does not rewrite host configuration or the
operator-owned project selection; the effective thinking level appears in the
separate context/usage panel. Menus support keyboard navigation, Escape/back,
click-away dismissal, and focus return.
Snow does not advertise unsupported Harness agent presets. Reasoning selection
is a separate explicit, capability-gated current-session control, not part of
model discovery or a promise of provider support.

The controls can create a new conversation, rename the current conversation,
or switch to a listed saved conversation without manually closing the runtime.
Switching away from active work requires explicit Stop-and-switch confirmation;
the manager waits for definitive completion before rebinding the session. Every
session change creates a new control identity, so another tab's stale prompts,
approvals or controls cannot target the new conversation. The worker retains its
selected provider/model when switching; restored goals remain deferred.

**Plan Mode** uses the existing RPC/core gates to restrict mutating tools, not a
browser-only toggle. Public proposed plans stream into the conversation and are
restored from saved history. Changing back to Default mode does not automatically
execute a plan or send a prompt. Mode/model changes and renaming require an idle
conversation. Token totals and context counts distinguish measured data from
estimates and unavailable telemetry.

Connection state is separate from agent work state. Reconnecting does not stop
admitted work, retry mutations, or silently adopt a replacement session. Review
an uncertain action's outcome before resubmitting it. Hidden tabs pause their
subscription; returning to the tab reconnects with a read-only GET and receives
a fresh full snapshot, with no POST replay. Transport errors retry with bounded
backoff; closed/replaced runtimes and expired/revoked browser access end that
subscription and require explicit review or sign-in. After a control POST,
mutation controls remain disabled until a fresh bound snapshot synchronizes the
state; an acknowledgment alone is not proof of current runtime state.
A canceled turn shows an explicit notice even if it returned no text; the notice
survives explicit resume and clears when another turn starts. A failed prompt's
accepted root-agent diagnostic appears in the error notice using the same wrapper
cleanup as the terminal UI, bounded to 8 KiB and followed by explicit review/retry
guidance. Raw RPC completion errors, worker stderr, child-agent diagnostics and
stale or foreign turn events are not shown. Use the notice's **Dismiss error**
button to hide it locally without changing runtime or recovery state or sending a
request. Repeated snapshots of that same error stay dismissed; a changed error or
a later prompt begins a new notice lifecycle, so even an identical new failure is
shown again. Nothing retries automatically. Send and Stop share a position, but the
continuation of a pointer multi-click on Send cannot cancel the newly started
turn; an intentional single
Stop click or keyboard activation still cancels.
Drafts stay in browser
memory per conversation during workspace navigation/switching; they are not
written to browser storage and do not survive a full page reload or browser exit.

Live history retains up to 100 messages, 256 KiB total and 64 KiB per
message/prompt. Assistant text renders as sanitized Markdown, including lists,
tables and fenced code with copy controls. Raw HTML cannot execute; remote
images are not loaded. User text, file content, diffs and tool results remain
plain text. Omitted history is marked; close the live session to browse catalog
history.

The live tool timeline shows running, completed, failed, canceled, and unknown
outcomes for this runtime. Expand an operation to read its explicitly public
text result, when available. Saved tool calls and results also appear inside
their owning assistant messages when browsing or explicitly resuming a session,
including assistant messages with no text. Saved disclosures do not rebuild or
replay the live timeline. Both views exclude arguments, private display/plugin
metadata, thinking, and provider continuity. Each view keeps at most 64 tools
and 128 KiB of output, with an 8 KiB per-result cap and visible omission notices.
A recorded result without explicit public provenance says **Public output was
not recorded**; legacy content is never guessed or backfilled. An absent or
ambiguous result is **unresolved**, not running, failed, or canceled. Newly
recorded interruption repairs also remain unresolved: a bookkeeping error added
on resume does not establish whether the tool already changed a file. Bounded
reads can omit results; an unresolved display is not proof that execution never
happened. Tool output stays literal text and is excluded from Copy message.

Browser disconnects do not cancel admitted work. Stop requests cancellation;
Close and manager shutdown stop owned workers, but cannot prove that arbitrary
tool side effects were canceled or reversed. A failed worker must be explicitly
closed before replacement. Close takes you to the same saved session for review.
The visible **Resume session** remains an explicit activation; deliberately
selecting that saved conversation again in the same tab serves as the same action
when workspace trust is remembered. If a crashed session needs WAL recovery and
the read-only catalog cannot display it, the explicit resume form still retains
that exact session ID instead of silently
creating a new conversation. Activation must independently verify the saved
session; inspect its reloaded history before sending new work. No prompt, tool
execution, approval, or answer is automatically replayed.

The private manager registry retains one small recovery hint per registered
project: the last verified saved-session ID, observed admission/completion state,
and timestamp. It contains no prompt, transcript, tool output, or usable old
instance authority. Prompt intent must be saved before dispatch; failure to save
it prevents sending the prompt. An acknowledgment establishes admission, **not**
durable user-message persistence. Missing acknowledgment means admission is
unknown; acknowledged work without observed completion remains interrupted or
uncertain. Later outcome writes are best effort, so a restart can conservatively
retain an older uncertainty warning. Definitive completion, failure, or
cancellation evidence is not downgraded by a later worker disconnect. Manager
restart retains saved sessions, browser access, and recovery hints, but starts
with **zero live workers**. Review the indicated saved conversation and activate
it deliberately. Recovery hints are navigation metadata, never execution
authority or an exactly-once guarantee.

The React bundle, first-party workspace navigator, and styles are embedded; no
Node server, CDN, or third-party navigation runtime is needed. The workspace uses
project/session navigation beside the conversation, with mobile drawers and a
mounted composer. The separate preview fixture remains explicitly static.

Use the inspector's **Files** tab to navigate the selected host project and
preview UTF-8 text; **Changes** lists staged, unstaged and untracked paths and
opens a selected patch or untracked text preview. These are read-only operations:
no runtime is activated, and no project file or original Git index is written.
Refresh the view to see new changes. On narrow screens, open the inspector drawer.

Directory pages scan at most 256 entries, up to 4,096 entries per directory.
Files must be regular, non-linked UTF-8 text without NUL bytes and at most
128 KiB; previews show up to 64 KiB. Symlinks, hard links, `.git`, all `.env*`
names (including examples), and common credential/key names are excluded.
This name policy is not secret detection; ordinary source files may contain
sensitive text.

Git runs with isolated temporary control metadata and a fixed configuration;
repository/global configuration, custom filters, text conversion and external
diff drivers are ignored. Its raw view can differ from a locally configured Git
client. It supports bounded conventional SHA-1 repositories; linked worktrees,
shallow repositories, alternates, unsupported/extended indexes and oversized
object layouts report **unavailable**, not a clean worktree. At most two Git
inspections run without queuing, with a five-second command/snapshot budget,
256 KiB status output and 64 KiB selected patch output. Git still reads the live
host worktree and object store with OS privileges; metadata checks are not a
filesystem sandbox against another process changing files concurrently.

Directory deletion, Git worktree forks, image history and automatic worker
recovery remain unimplemented. Runtime/configuration CLI flags are rejected in
Web mode; choose provider/model during explicit activation instead. The mode
cannot be combined with subcommands. Legacy `--web-*` networking flags and the
`snow web` configuration subcommands were removed. Use Ctrl+C to stop the
foreground server.

Do not expose the manager to the public Internet. The only private-network
contract is exact-origin HTTP on one assigned private address plus a same-port
localhost origin serving the shared manager directly; an offline host serves
loopback HTTP directly. Each origin has exact Host/Origin checks and separate
host-only cookie names. There is no TLS, certificate, saved-profile,
named-origin, trusted-proxy, or forwarding-header mode. Cookies are host-only, HttpOnly, SameSite=Strict, and
non-Secure because the supported transports are HTTP. Host-side folder selection
and private network addressing do not expand network or browser authority.

The web package uses public process/RPC clients, not runtime/session internals or
a second agent loop. Shutdown reaps direct workers, not arbitrary detached tool
descendants. See the [implementation plan](https://github.com/elmissouri16/snow-core/blob/main/docs/web-manager-implementation-plan.md)
for remaining phases. Worktree forks, remote access, browser OAuth, plugin
enablement, browser-side MCP configuration, general Git writes
(commit/push/reset), a file editor, PTY, preview fleet and direct subagent
management controls remain out of scope. Configured MCP capabilities and
model-directed subagent tools are available inside explicitly activated
conversations. The local
additions above describe source behavior with focused verification; full new
end-to-end acceptance is still pending. They do not claim the installed/running
manager has been updated.

## Use common flags

| Flag | Purpose |
|---|---|
| `-p, --prompt TEXT` | Run a prompt outside the TUI |
| `--provider ID` | Select a provider or named compatible profile |
| `--model ID` | Override the configured model |
| `--thinking LEVEL` | Select a supported reasoning effort; wins over the level saved with a resumed conversation for this run |
| `--collaboration-mode MODE` | Start in `default` or `plan` |
| `--permission MODE` | Select `ask`, `allow`, or `deny` |
| `--tools LIST` | Restrict built-in tools to a comma-separated list |
| `--session PATH` | Open or create a chosen SQLite session |
| `--no-session` | Keep conversation history in memory |
| `--config PATH`, `--auth PATH` | Override global config or auth paths |
| `--api-key VALUE`, `--base-url URL` | Override provider connection values |
| `--mcp VALUE` | Add an explicit MCP server; repeatable |
| `--skill-dir PATH` | Add a trusted skills directory; repeatable |
| `--js-plugin <directory>` | Load a local JavaScript package for this launch; see [Plugins](plugins.md) |
| `--no-plugins`, `--no-mcp`, `--no-skills` | Disable an extension family |
| `--subagents`, `--no-subagents` | Override child-agent enablement |
| `--usage` | Print normalized usage after a print-mode prompt |

Use [Providers](providers.md) for authentication commands and
[Configuration](configuration.md) for persistent equivalents.

## Use print and JSON output

Print mode writes assistant text to standard output and lifecycle/tool status to
standard error:

```sh
snow -p "summarize this repository"
snow --usage -p "review this package"
```

JSON mode emits one `protocol.AgentEvent` object per line:

```sh
snow --mode json -p "run the focused tests"
```

Redirect or parse JSONL as a stream rather than waiting for one final object.
If an output consumer blocks longer than Snow's bounded event-subscriber
deadline, print and JSON modes return an explicit error instead of silently
reporting a truncated stream as successful. Both modes fail closed for `ask`;
use `deny` or deliberately grant `allow` in a trusted external environment.

## Manage capabilities

Use `/plugins` to enable or disable individual registered JavaScript plugins.
Type to filter, choose a plugin with ↑/↓, and press Enter for its details.
Use ↑/↓ and Enter for that plugin's actions; Escape returns to the list.
You can also type
`/plugins enable <id>` / `/plugins disable <id>`. Saved changes apply after
restarting Snow; disabled plugins remain in the list. See [Plugins](plugins.md)
for global/project scope and explicit launch-option behavior.

Use dedicated guides for setup. Common inspection commands are:

```sh
snow mcp list
snow mcp check NAME
snow skills list
snow skills get NAME
```

Disable capabilities for one launch with:

```sh
snow --no-plugins --no-mcp --no-skills --no-subagents
```

## Related documents

- [Getting started](getting-started.md)
- [Providers](providers.md)
- [Configuration](configuration.md)
- [Sessions and branches](sessions.md)
- [Plan Mode](plan-mode.md)
- [Agent Skills](skills.md)
- [MCP](mcp.md)
- [Security model](security.md)
