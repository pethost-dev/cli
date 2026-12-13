package kernel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	pethost "github.com/pethost-dev/sdk/go"

	"github.com/pethost-dev/cli/internal/operation"
	"github.com/pethost-dev/cli/internal/say"
	"github.com/pethost-dev/cli/internal/transfer"
	"github.com/pethost-dev/cli/internal/ui"
)

// The addresses a deploy gives. Which ports get one is the machine's to decide, during the
// deploy: what this deploy gave are the hosts the project has after it that it did not have when
// it began. This file says where each leads, and tells a project left without an address how to
// give it one; --private asks the machine to give a new project none.

// sayAddress says where each host this deploy gave the project leads; and under any deploy of a
// project that has no address, how to give it one.
func (d *deploy) sayAddress(result *operation.Result) {
	project := result.Project
	if project == nil {
		return
	}
	if len(project.Routes) > 0 {
		d.sayRoutes(project)
		return
	}

	switch {
	case listeningPorts(project) == 0:
		d.a.UI.Info("  No service of it listens on a TCP port, so it has no address.")
	case d.private:
		d.noAddress(project, "It has no public address, as --private asked. To give it one later:")
	default:
		d.noAddress(project, "It has no address. To give it one:")
	}
	if d.private {
		d.sayPublished(project)
	}
}

// sayPublished says which machine ports the compose file opens, under a project that asked for
// no address: they answer anyone, whatever --private asked of the proxy.
func (d *deploy) sayPublished(project *pethost.Project) {
	for _, service := range project.Services {
		for _, port := range service.PublishedPorts {
			d.a.UI.Info("  The compose file publishes %s's port %s, so it is open on the machine all the same, at %s.",
				ui.Clean(service.Service), say.PublishedPort(port), say.MachinePort(port))
		}
	}
}

// sayRoutes says where each host this deploy gave the project leads, "web listens on 3000 →
// https://…": the addresses the machine just gave, or a new project's own routes.
func (d *deploy) sayRoutes(project *pethost.Project) {
	said := map[string]bool{}
	for _, host := range d.hostsBefore() {
		said[host] = true
	}
	for _, route := range project.Routes {
		if said[route.Host] {
			continue
		}
		said[route.Host] = true
		d.a.UI.Done("%s listens on %d → %s", ui.Clean(route.Service), route.Port, ui.Clean(hostURL(project, route.Host)))
	}
}

// hostURL is the host as the project's hosts give its URL.
func hostURL(project *pethost.Project, host string) string {
	for _, h := range project.Hosts {
		if h.Host == host {
			return h.URL
		}
	}
	return host
}

// hostsBefore are the hosts the project had when the deploy began: none for a new one.
func (d *deploy) hostsBefore() []string {
	if before := d.listed(d.project.ID); before != nil {
		return before.Hosts
	}
	return nil
}

// listeningPorts is how many ports the project's services listen on.
func listeningPorts(project *pethost.Project) int {
	count := 0
	for _, service := range project.Services {
		count += len(service.ListeningPorts)
	}
	return count
}

// noAddress says why the project has no address, with one runnable line for each port that
// listens.
func (d *deploy) noAddress(project *pethost.Project, why string) {
	screen := d.a.UI
	screen.Info("  %s", why)
	for _, command := range d.project.AddressCommands(project, appsDomain(d.machine.Machine)) {
		screen.Info("    %s", screen.Err.Bold(command))
	}
}

// answerWait bounds the one request that asks the address what it answers.
const answerWait = 10 * time.Second

// answers asks the project's address once and says what came back, as seen: "It answers 200."
func answers(ctx context.Context, project *pethost.Project) string {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, project.URL, nil)
	if err != nil {
		return "It was not asked: its address does not read as one."
	}
	request.Header.Set("User-Agent", "pethost-cli")

	// The first answer is the one to report: a redirect is an answer too.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return "It does not answer yet: " + plainCause(err) + "."
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized && project.PasswordProtected {
		return "It answers 401: its password page."
	}
	return fmt.Sprintf("It answers %d.", response.StatusCode)
}

// plainCause is why a request got no answer, without its address.
func plainCause(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("nothing came in %s", ui.Duration(answerWait))
	}
	return strings.TrimSpace(transfer.Cause(err).Error())
}
