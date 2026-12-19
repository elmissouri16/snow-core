# Use Snow in a Code Editor

Run Snow as the agent in an editor that supports the Agent Client Protocol
(ACP), such as Zed or a JetBrains IDE. The editor starts `snow acp` and shows
replies, tool activity, diffs, and approvals in its own panel. Snow uses the
same settings, sign-in, tools, and saved conversations as in the terminal.

## On this page

- [Set up your editor](#set-up-your-editor)
- [Work in a conversation](#work-in-a-conversation)
- [Approve tools](#approve-tools)
- [Change options](#change-options)
- [Use the editor's MCP servers](#use-the-editors-mcp-servers)
- [Files and commands](#files-and-commands)
- [Use slash commands](#use-slash-commands)
- [Follow subagents](#follow-subagents)
- [Feature support](#feature-support)
- [Solve problems](#solve-problems)
- [Related documents](#related-documents)

## Set up your editor

First [install Snow](getting-started.md) and sign in from a terminal:

```sh
snow login <provider>
```

**Zed:** add this to `settings.json`, then choose **Snow** for a new thread.

```json
{
  "agent_servers": {
    "Snow": {
      "type": "custom",
      "command": "snow",
      "args": ["acp"]
    }
  }
}
```

**JetBrains IDEs:** add this to `~/.jetbrains/acp.json`.

```json
{
  "agent_servers": {
    "Snow": {
      "command": "snow",
      "args": ["acp"]
    }
  }
}
```

**T3 Code:** open **Settings → Providers → Add provider → Show more → Local ACP
command**. Enter the path of `snow` as the executable and `acp` as its only
argument. T3 Code's default permission mode, **Full access**, approves every
Snow request automatically. Choose **Supervised** to be asked. Snow reads and
writes files and runs commands itself there, because T3 Code does not offer its
own to local agents.

Other ACP editors need the same command and argument. If the editor cannot find
`snow`, use its full path, which `command -v snow` prints.

Add flags after `acp` to set a starting point for every conversation, for
example `["acp", "--model", "<model-id>"]`. Flags that choose a run mode, a
prompt, or a saved conversation are rejected, because the editor controls those.

## Work in a conversation

- Each conversation has its own project folder and Snow runtime. One editor
  connection can hold 32 open conversations.
- Messages can include text, file mentions, attached text files, and images.
  Images need a model that can read them.
- Stop ends the current turn, including a running command and subagents.
- Conversations are saved with your other Snow sessions, so you can start in
  the editor and continue with `snow resume`, or the other way around. Do not
  open the same conversation in both at once.
- Reopening a conversation shows its newest 4,000 messages and continues with
  the model that last answered in it.

## Approve tools

The editor shows Snow's normal approvals, with the change or command and the
effects Snow expects. The default is `ask`, and nothing the
editor sends can raise it. The choices are:

- **Allow once**
- **Allow … for this conversation**, shown only when Snow can safely limit the
  approval to one kind of action
- **Deny**

A stopped turn, a closed editor, or an unexpected answer counts as Deny.

Project trust also works as in the terminal. Run `snow` in the folder once to
review and trust project settings; the editor cannot grant trust.

## Change options

The editor shows controls for the mode (Default or [Plan](plan-mode.md)), the
model, and the thinking level. They change only the open conversation, not your
saved defaults, and not while Snow is working. The model list covers every
provider that you are signed in to.

## Use the editor's MCP servers

Snow connects to the stdio, HTTP, and SSE MCP servers that the editor passes, in
addition to [its own](mcp.md). They last for that conversation and are never
written to Snow's configuration. A server with the same name as one of yours
replaces it there.

## Files and commands

When the editor offers it, Snow works through the editor:

- Snow reads the text you see, including unsaved changes, and writes through the
  editor, so you can follow and undo the change there. If the editor can only
  show unsaved text and not save it, Snow asks you to save first.
- Commands run in the editor's terminal panel, with the environment that the
  editor gives its terminals. Subagent commands and background processes stay in
  Snow.
- With the [sandbox](configuration.md#sandbox-shell-commands-on-macos) on, writes and commands stay in Snow,
  because the editor runs outside the sandbox.

Searches use saved files only. Extra project folders that the editor passes can
be read and edited like the main one. With the sandbox on, commands can read
them but not change them.

## Use slash commands

Type `/` to see the commands:

- `/compact` summarizes earlier messages to free up context.
- `/init` creates or updates `AGENTS.md`.
- Each [skill](skills.md) and [plugin](plugins.md) command is listed under its
  own name.

## Follow subagents

An editor that supports subagents shows each one as its own session, with its
task, work, approvals, and result. You can watch it and stop it, but only Snow
can give it work. In other editors, only subagent approvals appear.

## Feature support

Snow supports ACP version 1 over standard input and output. What you see also
depends on your editor, and some of these features are still drafts in ACP.

| Area | Supported |
| --- | --- |
| Conversations | Start, list, reopen, resume, close, copy, rename, delete, status |
| Setup | Extra folders, starting options, an added or replaced system prompt |
| Messages | Text, images, file mentions, attached files, slash commands, stop |
| Progress | Replies, thinking, tools, diffs, terminals, to-do list, summaries, notices, token use, cost |
| Questions | Approvals and question forms |
| Sign-in | Sign in from a terminal, sign out, status |
| MCP servers | stdio, HTTP, and SSE |

A replaced system prompt removes Snow's built-in guidance but keeps your
`AGENTS.md` instructions. Deleting a conversation removes it from Snow for good;
your project files are not touched. Sign out affects only the provider that new
conversations use.

Not supported:

- audio messages, because no model that Snow supports accepts them;
- archiving conversations, suggested prompts, account quotas, and copying or
  rewinding a conversation from a chosen message;
- changing providers, or MCP servers that run inside the editor; and
- [Thread Goals](goals.md), file rewind, and branches, which are available in
  the terminal.

## Solve problems

- **Sign-in required:** choose **Sign in** if the editor shows it, or run
  `snow login <provider>` in a terminal, then try again. The editor never
  receives your credentials.
- **The agent does not start:** run `snow acp` in a terminal. It should wait
  silently; an error there is the cause. Press Ctrl-C to leave.
- **A setting seems ignored:** Snow writes configuration warnings to standard
  error, which editors show in the agent log. In Zed, run `dev: open acp logs`.

## Related documents

- [Security model](security.md) — permissions and host privileges
- [Configuration](configuration.md) — models, paths, and permissions
- [Sessions and branches](sessions.md) — resume saved conversations
- [JSONL RPC](https://github.com/elmissouri16/snow-core/blob/main/docs/rpc.md) —
  control Snow from your own program
