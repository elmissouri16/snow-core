package permission

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const maxProjectRulesBytes = 1 << 20

// ProjectRules are approvals a user chose to keep for one project: exact shell
// commands, and the file tools. They live in the user's own configuration
// directory, never in the project.
type ProjectRules struct {
	mu      sync.Mutex
	path    string
	project string
}

type projectRuleFile struct {
	Projects map[string]projectRuleSet `json:"projects"`
}

type projectRuleSet struct {
	Commands []string `json:"commands,omitempty"`
	Tools    []string `json:"tools,omitempty"`
}

// NewProjectRules reads and writes the rules for project in the file at path.
func NewProjectRules(path, project string) *ProjectRules {
	return &ProjectRules{path: path, project: project}
}

// ProjectRuleTarget reports what a saved rule for a tool call would cover: the
// exact command of a shell call, or the whole tool for write and edit.
func ProjectRuleTarget(tool string, args json.RawMessage) (command string, ok bool) {
	switch tool {
	case "write", "edit":
		return "", true
	case "bash":
		var in struct {
			Command string `json:"command"`
			Outside string `json:"outside_sandbox_reason"`
		}
		if json.Unmarshal(args, &in) != nil || strings.TrimSpace(in.Command) == "" || in.Outside != "" {
			return "", false
		}
		return in.Command, true
	}
	return "", false
}

func (p *ProjectRules) read() (projectRuleFile, error) {
	file := projectRuleFile{Projects: map[string]projectRuleSet{}}
	info, err := os.Lstat(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return file, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxProjectRulesBytes {
		return file, fmt.Errorf("permission: %s is not a regular file of a sensible size", p.path)
	}
	data, err := os.ReadFile(p.path)
	if err != nil {
		return file, err
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return file, fmt.Errorf("permission: %s: %w", p.path, err)
	}
	if file.Projects == nil {
		file.Projects = map[string]projectRuleSet{}
	}
	return file, nil
}

// allows reports whether a saved rule covers the call. An unreadable file
// allows nothing.
func (p *ProjectRules) allows(tool string, args json.RawMessage) bool {
	command, ok := ProjectRuleTarget(tool, args)
	if !ok {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	file, err := p.read()
	if err != nil {
		return false
	}
	set := file.Projects[p.project]
	if command != "" {
		return slices.Contains(set.Commands, command)
	}
	return slices.Contains(set.Tools, tool)
}

// add saves a rule for the call.
func (p *ProjectRules) add(tool string, args json.RawMessage) error {
	command, ok := ProjectRuleTarget(tool, args)
	if !ok {
		return fmt.Errorf("permission: %s approvals cannot be saved", tool)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	file, err := p.read()
	if err != nil {
		return err
	}
	set := file.Projects[p.project]
	switch {
	case command != "" && !slices.Contains(set.Commands, command):
		set.Commands = append(set.Commands, command)
	case command == "" && !slices.Contains(set.Tools, tool):
		set.Tools = append(set.Tools, tool)
	}
	file.Projects[p.project] = set
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxProjectRulesBytes {
		return errors.New("permission: saved rules are full")
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(p.path), ".permissions-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(append(data, '\n'))
	if err = errors.Join(err, temp.Chmod(0o600), temp.Sync(), temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), p.path)
}

// SetProjectRules makes ask mode honor saved project approvals. Only an
// interactive host that can also show and save them should call it.
func (s *SimpleService) SetProjectRules(rules *ProjectRules) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.project = rules
}

// AllowInProject saves an approval the user chose to keep for this project.
func (s *SimpleService) AllowInProject(tool string, args json.RawMessage) error {
	s.mu.Lock()
	rules := s.project
	s.mu.Unlock()
	if rules == nil {
		return errors.New("permission: saved approvals are not available")
	}
	return rules.add(tool, args)
}

func (s *SimpleService) allowedInProject(req Request) bool {
	s.mu.Lock()
	rules := s.project
	s.mu.Unlock()
	return rules != nil && req.Plugin == nil && !req.NeedsApproval && rules.allows(req.Tool, req.Args)
}
