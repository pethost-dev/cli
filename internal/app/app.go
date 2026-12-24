// Package app is what every command gets: the global flags, the screen, the sign-in and the
// SDK's client, made when a command first calls the API. One App is made for a run, and each
// command's function closes over it. It also has what commands share of a run: its command line
// as a refusal repeats it (CommandLine, ShellWord), --debug's lines (Debugf), and Together, which
// makes independent calls at once.
//
// The context a command works under is cobra's: cmd.Context(), which Ctrl-C cancels.
package app

import (
	"os"
	"slices"
	"strings"

	pethost "github.com/pethost-dev/sdk/go"
	"github.com/spf13/pflag"

	"github.com/pethost-dev/cli/internal/fail"
	"github.com/pethost-dev/cli/internal/jsonout"
	"github.com/pethost-dev/cli/internal/signin"
	"github.com/pethost-dev/cli/internal/ui"
)

// An App is one run of the CLI.
type App struct {
	// The three streams, and what is printed and asked on them.
	UI *ui.Screen
	// Which build this is.
	Build Build
	// The command line after the program's name, as typed: what a refusal repeats in the
	// commands it names.
	Args []string

	// -p, --project: the project a command acts on. Empty = not given: internal/target finds it.
	Project string
	// -w, --workspace: the workspace a command acts in, by its id or name. Empty = not given
	// (workspace.go).
	Workspace string
	// A workspace chosen for this run after it began, which counts as -w: picked from the
	// account's when a call needed one, or where the project was found to have moved.
	Chosen string
	// --json: the answer is the API's own JSON, and an error is an object on stderr.
	JSON bool
	// --debug: each call's name, time and outcome on stderr.
	Debug bool
	// The project this run means came from a .pethost (target.Named): a NOT_FOUND may then be
	// that file's, which target.Explain says.
	ProjectFromFile bool
	// The command changes the project it means (target.ForChange): one that has moved is then
	// not followed to its new workspace.
	Changes bool

	client *pethost.Client
	signIn *signin.SignIn
	// The workspace the calls name; empty = none (workspace.go).
	workspace string
}

// Build says which release a binary is and how it came.
type Build struct {
	// "0.3.1"; "dev" for a build that is no release.
	Version string
	// It came by `go install`, which is then how it is updated.
	GoInstall bool
}

// New is the App of a process.
func New(screen *ui.Screen, build Build, args []string) *App {
	return &App{UI: screen, Build: build, Args: args}
}

// Flags adds the global flags, which every command takes.
func (a *App) Flags(flags *pflag.FlagSet) {
	flags.StringVarP(&a.Project, "project", "p", "", "the project to act on, by its id")
	a.workspaceFlag(flags)
	flags.BoolVar(&a.JSON, "json", false, "print the API's own answer as JSON")
	flags.BoolVarP(&a.UI.Yes, "yes", "y", false, "answer yes to a question")
	flags.BoolVarP(&a.UI.Quiet, "quiet", "q", false, "print the answer alone")
	flags.BoolVar(&a.Debug, "debug", false, "print each call to the API on stderr")
}

// Start is called once the flags are read, before a command runs: --json prints one answer, so
// it silences progress as -q does. The calls name the workspace the run was given, until a
// folder's .pethost names its own.
func (a *App) Start() {
	a.UI.Quiet = a.UI.Quiet || a.JSON
	given, _ := a.GivenWorkspace()
	a.UseWorkspace(given)
}

// SignIn is the sign-in this run uses, read once: its Token is empty when there is none.
func (a *App) SignIn() (signin.SignIn, error) {
	if a.signIn == nil {
		current, err := signin.Current()
		if err != nil {
			return signin.SignIn{}, err
		}
		a.signIn = &current
	}
	return *a.signIn, nil
}

// SayToken says, before a command changes something, that it acts by PETHOST_TOKEN where this
// computer also has a sign-in of its own: the two may be different accounts.
func (a *App) SayToken() {
	if current, err := a.SignIn(); err == nil && current.OverStored {
		a.UI.Info("Signed in by PETHOST_TOKEN, not by this computer's own sign-in.")
	}
}

// SignedIn is called after a sign-in was stored during the run: the next call uses it.
func (a *App) SignedIn() {
	a.signIn, a.client = nil, nil
}

// NeedSignIn is nil when the run has a sign-in to call with, and otherwise fail.NotSignedIn. A
// command asks it before it asks the person anything; internal/target does for every command that
// means a project.
func (a *App) NeedSignIn() error {
	current, err := a.SignIn()
	if err != nil {
		return err
	}
	if current.Token == "" {
		return fail.NotSignedIn()
	}
	return nil
}

// Client is the SDK's client, made on first use. Past NeedSignIn it has the token; a command that
// missed that gate calls without one, and the panel's refusal then says to sign in. Each of its
// calls names the run's workspace where the request names none.
func (a *App) Client() *pethost.Client {
	if a.client == nil {
		current, _ := a.SignIn()
		a.client = pethost.NewClient(pethost.Config{
			Token: current.Token, BaseURL: current.URL, HTTPClient: a.HTTPClient(), Workspace: a.workspace,
		})
	}
	return a.client
}

// PrintJSON writes a command's answer for --json: the SDK's value as the API's JSON, on one
// line of stdout. A stream's answers are one call each.
func (a *App) PrintJSON(value any) error {
	return jsonout.Write(a.UI.Out, value)
}

// WithAnswer writes a failed call's answer for --json and returns err as it is: the answer says
// more than the error's one line.
func (a *App) WithAnswer(answer any, err error) error {
	if a.JSON {
		if printErr := a.PrintJSON(answer); printErr != nil {
			return printErr
		}
	}
	return err
}

// CommandLine is this run's command line with more arguments added, as a refusal names it:
// CommandLine("-p", "recipes") is "pethost logs -f -p recipes". They go before a "--": what
// follows it is another program's command line, as in "pethost run web -- ls -l". What the run was
// given in another way than typed is in it as if typed, so that it means the same wherever it is
// run: a workspace of PETHOST_WORKSPACE or chosen during the run, the project of PETHOST_PROJECT.
func (a *App) CommandLine(more ...string) string {
	if given, _ := a.GivenWorkspace(); given != "" && a.Workspace == "" {
		more = append([]string{"-w", given}, more...)
	}
	return a.commandLine(a.Args, more)
}

// Corrected is this run's command line, as CommandLine writes it, with the word right in place of
// wrong: every other word stands as typed, so that the corrected command does no more than was
// asked.
func (a *App) Corrected(wrong, right string) string {
	other := *a
	other.Args = slices.Clone(a.Args)
	if at := slices.Index(other.Args, wrong); at >= 0 {
		other.Args[at] = right
	}
	return other.CommandLine()
}

// commandLine is the arguments args with more added, and the project of PETHOST_PROJECT where the
// run goes by it.
func (a *App) commandLine(args, more []string) string {
	if project := os.Getenv("PETHOST_PROJECT"); project != "" && a.Project == "" {
		more = append([]string{"-p", project}, more...)
	}
	own, rest := args, []string(nil)
	if dash := slices.Index(args, "--"); dash >= 0 {
		own, rest = args[:dash], args[dash:]
	}

	words := []string{"pethost"}
	for _, word := range slices.Concat(own, more, rest) {
		words = append(words, ShellWord(word))
	}
	return strings.Join(words, " ")
}

// ShellWord is a word as a shell takes it: in single quotes unless it is plainly safe.
func ShellWord(word string) string {
	if word != "" && strings.Trim(word, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._:/=%+,@-") == "" {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
