package permission

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type refusingAsker struct{ asked int }

func (a *refusingAsker) Ask(context.Context, Request) (Decision, error) {
	a.asked++
	return DecisionDeny, nil
}

func TestSavedProjectApprovalIsExactAndScoped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "permissions.json")
	bash := func(command string) Request {
		args, _ := json.Marshal(map[string]string{"command": command})
		return Request{Tool: "bash", Args: args, Risk: RiskExec, Unknown: true, ScopeKey: "k"}
	}
	first := NewService(ModeAsk, &refusingAsker{})
	first.SetProjectRules(NewProjectRules(path, "/work/a"))
	if err := first.AllowInProject("bash", bash("go test ./...").Args); err != nil {
		t.Fatal(err)
	}
	if err := first.AllowInProject("edit", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("rules file: %v %v", info, err)
	}

	outside := bash("go test ./...")
	outside.NeedsApproval = true
	for name, test := range map[string]struct {
		project string
		req     Request
		want    Decision
	}{
		"same command":    {"/work/a", bash("go test ./..."), DecisionAllow},
		"longer command":  {"/work/a", bash("go test ./...; rm -rf build"), DecisionDeny},
		"other project":   {"/work/b", bash("go test ./..."), DecisionDeny},
		"saved tool":      {"/work/a", Request{Tool: "edit", Risk: RiskWrite}, DecisionAllow},
		"unsaved tool":    {"/work/a", Request{Tool: "write", Risk: RiskWrite}, DecisionDeny},
		"outside sandbox": {"/work/a", outside, DecisionDeny},
	} {
		asker := &refusingAsker{}
		service := NewService(ModeAsk, asker)
		service.SetProjectRules(NewProjectRules(path, test.project))
		if got, err := service.Authorize(t.Context(), test.req); err != nil || got != test.want {
			t.Errorf("%s: got %q %v, want %q", name, got, err, test.want)
		}
	}
	denying := NewService(ModeDeny, DenyAll{})
	denying.SetProjectRules(NewProjectRules(path, "/work/a"))
	if got, _ := denying.Authorize(t.Context(), bash("go test ./...")); got != DecisionDeny {
		t.Fatalf("deny mode honored a saved rule: %q", got)
	}
}
