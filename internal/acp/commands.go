package acp

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// command is one slash command of a conversation.
type command struct {
	name, description, hint string
	run                     func(ctx context.Context, arguments string, images []protocol.ContentBlock) error
}

// commands lists what the user can start by typing "/". Earlier entries win
// when a skill or plugin uses the same name.
func (c *conversation) commands() []command {
	all := []command{
		{name: "compact", description: "Summarize earlier messages to free up context", run: c.compact},
		{name: "init", description: "Create or update AGENTS.md for this project", run: func(ctx context.Context, _ string, images []protocol.ContentBlock) error {
			text, err := c.app.PrepareProjectInit()
			if err != nil {
				return err
			}
			return c.app.Agent.PromptContent(ctx, text, images)
		}},
	}
	for _, plugin := range c.app.PluginCommands() {
		all = append(all, command{
			name: cmp.Or(plugin.Alias, plugin.ID), description: cmp.Or(plugin.Description, plugin.Name), hint: plugin.ArgumentHint,
			run: func(ctx context.Context, arguments string, _ []protocol.ContentBlock) error {
				return c.runPlugin(ctx, plugin.ID, arguments)
			},
		})
	}
	if c.app.Skills != nil {
		for _, skill := range c.app.Skills.List() {
			all = append(all, command{
				name: skill.Name, description: skill.Description, hint: "what to do with this skill",
				run: func(ctx context.Context, arguments string, images []protocol.ContentBlock) error {
					return c.app.Agent.PromptContent(ctx, strings.TrimSpace("$"+skill.Name+" "+arguments), images)
				},
			})
		}
	}
	seen := make(map[string]bool, len(all))
	out := all[:0]
	for _, command := range all {
		if command.name != "" && !strings.ContainsAny(command.name, " \t\n/") && !seen[command.name] {
			seen[command.name] = true
			out = append(out, command)
		}
	}
	return out
}

// work returns what a message asks for: a command, or a turn with the model.
// Text that only looks like a command, such as a path, goes to the model.
func (c *conversation) work(text string, images []protocol.ContentBlock) func(context.Context) error {
	if rest, ok := strings.CutPrefix(text, "/"); ok {
		name, arguments := rest, ""
		if end := strings.IndexAny(rest, " \t\n"); end >= 0 {
			name, arguments = rest[:end], strings.TrimSpace(rest[end:])
		}
		for _, command := range c.commands() {
			if command.name == name {
				return func(ctx context.Context) error { return command.run(ctx, arguments, images) }
			}
		}
	}
	return func(ctx context.Context) error { return c.app.Agent.PromptContent(ctx, text, images) }
}

func (c *conversation) compact(ctx context.Context, _ string, _ []protocol.ContentBlock) error {
	result, err := c.app.Agent.Compact(ctx)
	if err != nil {
		return err
	}
	// Show the summary before the closing message.
	c.drain(ctx)
	if result.SummarizedMessages == 0 {
		return c.send(sdk.UpdateAgentMessageText("There is nothing to summarize yet."))
	}
	return c.send(sdk.UpdateAgentMessageText(fmt.Sprintf("Summarized %d earlier messages. Snow keeps the full history.", result.SummarizedMessages)))
}

func (c *conversation) runPlugin(ctx context.Context, id, arguments string) error {
	result, err := c.app.RunPluginCommand(ctx, id, arguments)
	if err != nil {
		return err
	}
	c.drain(ctx)
	for _, block := range result.Content {
		if block.Type == protocol.BlockText && block.Text != "" {
			if err := c.send(sdk.UpdateAgentMessageText(block.Text)); err != nil {
				return err
			}
		}
	}
	return nil
}

// announce tells the editor what it can offer in a conversation it now knows.
func (c *conversation) announce() {
	commands := make([]sdk.AvailableCommand, 0)
	for _, command := range c.commands() {
		available := sdk.AvailableCommand{Name: command.name, Description: command.description}
		if command.hint != "" {
			available.Input = &sdk.AvailableCommandInput{Unstructured: &sdk.UnstructuredCommandInput{Hint: command.hint}}
		}
		commands = append(commands, available)
	}
	_ = c.send(sdk.SessionUpdate{AvailableCommandsUpdate: &sdk.SessionAvailableCommandsUpdate{
		SessionUpdate: "available_commands_update", AvailableCommands: commands,
	}})
	for _, diagnostic := range c.app.Diagnostics {
		c.notice(sdk.NoticeSeverityWarning, "Snow settings: "+diagnostic.Path, diagnostic.Message)
	}
}

// notice shows a message that is not part of the conversation.
func (c *conversation) notice(severity sdk.NoticeSeverity, title, description string) {
	if session := c.server.client.Session; session == nil || session.Notices == nil {
		return
	}
	_ = c.send(sdk.SessionUpdate{Notice: &sdk.SessionUpdateNotice{
		SessionUpdate: "notice", Severity: severity, Title: title, Description: &description,
	}})
}
