package app

import managedprocess "github.com/elmissouri16/snow-core/internal/process"

// runningProcesses lists the live background processes by ID and name. Commands
// are left out because they may carry secrets.
func runningProcesses(manager *managedprocess.Manager) func() []string {
	return func() []string {
		var running []string
		for _, state := range manager.List() {
			if state.Status == "running" {
				running = append(running, state.ProcessID+" "+state.Name)
			}
		}
		return running
	}
}
