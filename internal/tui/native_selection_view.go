package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (m *Model) infoCard() selectionCard {
	card := selectionCard{title: fmt.Sprintf("%s (%d)", m.infoTitle, len(m.infoItems)), selected: m.infoIndex,
		footer: "↑/↓ inspect · PgUp/PgDn page · Enter/Esc close"}
	if m.infoLoading {
		card.loading = "Loading…"
	}
	for _, item := range m.infoItems {
		card.items = append(card.items, item.Label)
	}
	if len(m.infoItems) > 0 {
		card.detail = m.infoItems[clampPickerIndex(m.infoIndex, len(m.infoItems))].Detail
	}
	if m.skillsPanel.active {
		card = m.decorateSkillsCard(card)
	}
	return card
}

func (m *Model) infoPickerVisibleItems() int {
	return m.selectionCardLayout(m.infoCard()).listRows
}

func (m *Model) renderInfoPicker() string {
	if !m.pickInfo {
		return ""
	}
	return m.renderSelectionCard(m.infoCard())
}

func (m *Model) sessionCard() selectionCard {
	card := selectionCard{title: fmt.Sprintf("sessions (%d)", len(m.sessions)), selected: m.sessionIndex,
		footer:        fmt.Sprintf("%s choose · %s resume · %s cancel\n%s rename · %s delete · PgUp/PgDn scroll", m.keys.PickerDown.Help().Key, m.keys.Accept.Help().Key, m.keys.Close.Help().Key, m.keys.BranchRename.Help().Key, m.keys.BranchDelete.Help().Key),
		compactFooter: fmt.Sprintf("%s · %s · %s\n%s rename · %s delete", m.keys.PickerDown.Help().Key, m.keys.Accept.Help().Key, m.keys.Close.Help().Key, m.keys.BranchRename.Help().Key, m.keys.BranchDelete.Help().Key)}
	if m.sessionLoading {
		card.loading = "loading sessions…"
		card.footer = m.keys.Close.Help().Key + " cancel"
		card.compactFooter = card.footer
		if m.sessionDeleteInFlight {
			card.loading = "deleting session and subagent histories…"
			card.footer = "Deleting; please wait"
			card.compactFooter = card.footer
		}
	}
	active := currentSessionID(m.app)
	card.itemCount = len(m.sessions)
	now := m.currentTime()
	card.itemAt = func(i int) string { return formatSessionPickerInfo(m.sessions[i], active, now) }
	if len(m.sessions) > 0 {
		if updated := m.sessions[clampPickerIndex(m.sessionIndex, len(m.sessions))].UpdatedAt; updated > 0 {
			card.detail = "Last active " + time.UnixMilli(updated).In(now.Location()).Format("Mon, Jan 2, 2006 at 15:04")
		}
	}
	if m.sessionRenaming {
		card.input = "Rename session: " + m.sessionRenameInput + "_"
		card.footer = "Enter save · Esc cancel"
		card.compactFooter = card.footer
	}
	if m.sessionDeleting && m.sessionIndex >= 0 && m.sessionIndex < len(m.sessions) {
		name := m.sessions[m.sessionIndex].Name
		if name == "" {
			name = shortSessionID(m.sessions[m.sessionIndex].ID)
		}
		card.title = "Permanently delete " + strconv.Quote(name) + "?"
		card.detail = "Deletes this session and its subagent histories. This cannot be undone."
		card.footer = "Enter confirm · Esc cancel"
		card.compactFooter = card.footer
	}
	return card
}

func (m *Model) sessionPickerVisibleItems() int {
	return m.selectionCardLayout(m.sessionCard()).listRows
}

func (m *Model) renderSessionPicker() string {
	if !m.pickSession {
		return ""
	}
	return m.renderSelectionCard(m.sessionCard())
}

func (m *Model) treeCard() selectionCard {
	card := selectionCard{title: fmt.Sprintf("branches (%d)", len(m.branches)), selected: m.branchIndex,
		footer:        fmt.Sprintf("%s choose · %s switch · %s cancel\n%s fork · %s rename · %s delete", m.keys.PickerDown.Help().Key, m.keys.Accept.Help().Key, m.keys.Close.Help().Key, m.keys.BranchFork.Help().Key, m.keys.BranchRename.Help().Key, m.keys.BranchDelete.Help().Key),
		compactFooter: fmt.Sprintf("%s · %s · %s\n%s fork · %s rename · %s delete", m.keys.PickerDown.Help().Key, m.keys.Accept.Help().Key, m.keys.Close.Help().Key, m.keys.BranchFork.Help().Key, m.keys.BranchRename.Help().Key, m.keys.BranchDelete.Help().Key)}
	if m.treeLoading {
		card.loading = "loading branches…"
		card.footer = m.keys.Close.Help().Key + " cancel"
		card.compactFooter = card.footer
	}
	parents := branchParents(m.branches)
	for _, branch := range m.branches {
		marker := "  "
		if branch.Active {
			marker = "✓ "
		}
		name := branch.Name
		if name == "" {
			name = branch.ID
		}
		indent := strings.Repeat("  ", branchDepth(parents, branch))
		connector := "└─ "
		if branch.ParentID == "" {
			connector = ""
		}
		card.items = append(card.items, fmt.Sprintf("%s%s%s%s  ·  %s  ·  %d messages", marker, indent, connector, name, shortSessionID(branch.ID), branch.Messages))
	}
	if len(m.branches) > 0 {
		card.detail = m.branches[clampPickerIndex(m.branchIndex, len(m.branches))].Preview
	}
	switch m.branchAction {
	case "fork":
		card.input = "Fork name (blank = automatic): " + m.branchInput + "_"
		card.footer = "Enter create · Esc cancel"
		card.compactFooter = card.footer
	case "rename":
		card.input = "Rename: " + m.branchInput + "_"
		card.footer = "Enter save · Esc cancel"
		card.compactFooter = card.footer
	case "delete":
		card.title = "Delete selected leaf branch?"
		card.footer = m.keys.Confirm.Help().Key + " confirm · " + m.keys.Close.Help().Key + " cancel"
		card.compactFooter = card.footer
	}
	return card
}

func (m *Model) treePickerVisibleItems() int {
	return m.selectionCardLayout(m.treeCard()).listRows
}

func (m *Model) renderTreePicker() string {
	if !m.pickTree {
		return ""
	}
	return m.renderSelectionCard(m.treeCard())
}

func (m *Model) renderForkPicker() string {
	if !m.pickFork {
		return ""
	}
	card := selectionCard{title: "Fork conversation", items: forkChoices, selected: m.forkIndex,
		footer: "↑/↓ choose · Enter confirm · Esc cancel"}
	if m.forkLoading {
		card.loading = "validating and creating fork…"
		card.footer = "Creating safely; the current workspace remains active"
	}
	return m.renderSelectionCard(card)
}

func (m *Model) renderPermissionModePicker() string {
	if !m.pickPermissionMode {
		return ""
	}
	return m.renderSelectionCard(selectionCard{title: "permissions", selected: m.permissionModeIndex,
		items:  []string{"ask", "allow", "deny"},
		detail: "ask: request approval · allow: grant tool authority · deny: refuse gated tools",
		footer: "↑/↓ choose · Enter apply · Esc cancel"})
}
