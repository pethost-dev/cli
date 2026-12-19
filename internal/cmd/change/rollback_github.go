package change

import (
	"context"

	pethost "github.com/pethost-dev/sdk/go"

	"github.com/pethost-dev/cli/internal/fail"
	"github.com/pethost-dev/cli/internal/ui"
)

// A rollback of a project that deploys from GitHub: an earlier commit of its branch is deployed.
// The machine then stops following the branch (the project is pinned), and the command says so
// and how to follow it again.

// toCommit goes back to a commit: the one named, else that of the version before.
func (r *rollback) toCommit(ctx context.Context, project *pethost.Project, github pethost.GithubSource) error {
	sha := r.version
	if sha == "" {
		kept := keptDeploys(project)
		if len(kept) == 0 || kept[0].GithubCommit == nil {
			return fail.Choice("The machine keeps no earlier deploy of another commit: name the commit to go back to.").
				WithLead("See them:", "pethost rollback --list"+r.project.Flag())
		}
		sha = kept[0].GithubCommit.Sha
	}

	done, err := deploy(ctx, r.a, r.project, r.noQueue, &pethost.DeployProjectRequest{
		BaseDeployID: project.DeployID,
		Version:      pethost.DeployProjectCommit(sha),
	}, rollbackWords)
	if err != nil {
		return err
	}

	screen := r.a.UI
	screen.Done("Back on commit %s, in %s.", commitWords(done.Operation.GithubCommit, sha), done.Took())
	screen.Info("  %s", whatStays)
	if now, ok := githubSource(done.Project); ok && now.AutoDeploy != nil && !*now.AutoDeploy {
		follow := "pethost github " + ui.Clean(text(github.Repository)) + r.project.Flag()
		screen.Info("  Auto-deploy is off now: a push no longer deploys. To follow the branch again:  %s", screen.Err.Bold(follow))
	}
	return r.said(done)
}

// shownSha is how many characters of a commit's SHA a line shows.
const shownSha = 7

// shortSha is a commit's SHA as a line shows it: its start.
func shortSha(sha string) string {
	if len(sha) > shownSha {
		sha = sha[:shownSha]
	}
	return ui.Clean(sha)
}

// commitWords are a commit in a line: its SHA's start and its title, `1a2b3c4 "Fix search"`.
// The title is other people's text.
func commitWords(commit *pethost.GithubCommit, sha string) string {
	title := ""
	if commit != nil {
		sha, title = commit.Sha, ui.Clean(commit.Title)
	}
	if title == "" {
		return shortSha(sha)
	}
	return shortSha(sha) + ` "` + title + `"`
}

// text is a field that may be absent as text: empty when it is.
func text(field *string) string {
	if field == nil {
		return ""
	}
	return *field
}
