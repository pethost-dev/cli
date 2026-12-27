package workspace

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	pethost "github.com/pethost-dev/sdk/go"

	"github.com/pethost-dev/cli/internal/operation"
	"github.com/pethost-dev/cli/internal/say"
	"github.com/pethost-dev/cli/internal/target"
	"github.com/pethost-dev/cli/internal/ui"
)

// Where a move landed: the folder's .pethost written for the new workspace, what changed and
// what stayed behind, the project's address alone on stdout, and what to type next.

func (m *move) land(ctx context.Context, done *operation.Result) error {
	to := m.to
	if done.Project != nil {
		to = done.Project.WorkspaceID // Where it is now: the name typed may be another's since.
	}
	machine, err := m.a.Client().GetMachine(ctx, &pethost.GetMachineRequest{Workspace: to})
	if err != nil {
		return err
	}
	rewritten := m.rewriteFile(machine)

	if m.a.JSON {
		return m.a.PrintJSON(done.Answer)
	}

	there := m.project
	if !rewritten && machine.Workspace != nil {
		there = target.Project{ID: m.project.ID, Workspace: machine.Workspace.WorkspaceID}
	}
	m.say(machine, done, rewritten)
	m.showAddress(machine)
	m.a.UI.Next("pethost status"+there.Flag(), "pethost open"+there.Flag())
	return nil
}

// rewriteFile writes the folder's .pethost for the workspace the project is in now, when it
// named the project, and says whether it did.
func (m *move) rewriteFile(machine *pethost.GetMachineResponse) bool {
	if m.project.Source != target.FromFile {
		return false
	}
	file, ok := target.FileFrom(m.project.File.Dir, machine, m.project.ID)
	if !ok {
		return false
	}
	if err := target.WriteFile(file); err != nil {
		m.a.UI.Problem("%s could not be written here: %s", target.FileName, err)
		return false
	}
	return true
}

// say writes how the move ended and what it changed, in the CLI's words: MoveMessage is written
// for an agent ("add the person's with RunMachineAction add_ssh_key"). The project as it is in
// the destination says its addresses there; the destination's facts say the rest.
func (m *move) say(machine *pethost.GetMachineResponse, done *operation.Result, rewritten bool) {
	screen := m.a.UI
	where := ui.Clean(m.to)
	if machine.Workspace != nil {
		where = say.WorkspaceName(machine.Workspace)
	}
	screen.Done("%s", fmt.Sprintf("%s moved to %s in %s", ui.Clean(m.project.ID), where, done.Took()))

	if done.Project != nil && machine.Workspace != nil {
		sayChanges(screen, done.Project, machine.Workspace)
	}
	screen.Info("  Stayed behind: the operation history, logs, incidents and uptime, and the snapshots taken before the move.")
	if rewritten {
		screen.Info("This folder's %s names the new workspace now (commit it).", target.FileName)
	}
}

// sayChanges says the moved project's addresses under the destination's domain, why a name of
// the panel's answers nobody (one left under the source's domain), the person's own domains,
// which answer there once their CNAME points at its machine, and where SSH logs in: each host
// sorted by the API's facts of it (unavailable_message, own_domain).
func sayChanges(screen *ui.Screen, project *pethost.Project, to *pethost.Workspace) {
	var ours, left, own []string
	for _, host := range project.Hosts {
		switch {
		case host.UnavailableMessage != "":
			left = append(left, ui.Clean(host.UnavailableMessage))
		case host.OwnDomain:
			own = append(own, ui.Clean(host.Host))
		default:
			ours = append(ours, ui.Clean(cmp.Or(host.URL, "https://"+host.Host)))
		}
	}
	if len(ours) > 0 {
		screen.Info("  Its new addresses: %s", strings.Join(ours, ", "))
	}
	for _, reason := range left {
		screen.Info("  %s", reason)
	}
	if to.Hostname == "" {
		return
	}
	if len(own) > 0 {
		screen.Info("  Your own domains answer there once their CNAME points at %s: %s.", ui.Clean(to.Hostname), strings.Join(own, ", "))
	}
	screen.Info("  SSH, SFTP and tunnels log in at %s, with that workspace's SSH keys.", ui.Clean(to.Hostname))
}

// showAddress writes the project's address there alone on stdout, when it has one.
func (m *move) showAddress(machine *pethost.GetMachineResponse) {
	if project := target.Listed(machine, m.project.ID); project != nil && project.URL != "" {
		fmt.Fprintln(m.a.UI.Out, ui.Clean(project.URL))
	}
}
