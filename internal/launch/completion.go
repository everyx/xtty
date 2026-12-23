package launch

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// Completion returns the generated completion script for shell.
func Completion(shell string) (string, error) {
	if !validShell(shell) {
		return "", fmt.Errorf("unsupported shell %q (use %s)", shell, strings.Join(completionShells, ", "))
	}
	root, _ := newCommand()
	var b strings.Builder
	if err := writeCompletion(root, shell, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

// HandleCLI handles Cobra's non-window commands before nsgo.Run: the
// `completion` subcommand, `--list-themes`, help, and the hidden `__complete`
// / `__completeNoDesc` commands called by generated scripts. It reports
// whether args were handled; bad arguments return an error without writing to
// stdout.
func HandleCLI(args []string, stdout, stderr io.Writer) (handled bool, err error) {
	if len(args) == 0 {
		return false, nil
	}
	rootArgs := args
	switch args[0] {
	case "completion", "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
	default:
		wantHelp := wantsHelp(args)
		wantThemes := wantsListThemes(args)
		if !wantHelp && !wantThemes {
			return false, nil
		}
		opts, command, marker := splitCommand(args)
		if wantThemes && (marker != noCommandMarker || len(command) > 0) {
			return true, errors.New("--list-themes cannot be combined with launch options")
		}
		rootArgs = opts
	}
	root, _ := newCommand()
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(normalizeLegacyFlags(rootArgs))
	if err := root.Execute(); err != nil {
		return true, err
	}
	return true, nil
}
