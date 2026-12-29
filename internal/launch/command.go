package launch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"xtty/internal/config"
	"xtty/internal/pathx"
)

const (
	flagWorkingDirectory = "working-directory"
	flagNewTab           = "new-tab"
	flagNewWindow        = "new-window"
	flagHold             = "hold"
	flagListThemes       = "list-themes"

	usageWorkingDirectory = "open the terminal in DIR"
	usageNewTab           = "open a new tab in the last-used window"
	usageNewWindow        = "open a new window"
	usageHold             = "keep the terminal open after its program exits"
	usageListThemes       = "list the terminal themes and exit"
)

var completionShells = []string{"bash", "zsh", "fish"}

type completionGenerator func(root *cobra.Command, out io.Writer) error

var completionGenerators = map[string]completionGenerator{
	"bash": func(root *cobra.Command, out io.Writer) error { return root.GenBashCompletionV2(out, true) },
	"zsh":  func(root *cobra.Command, out io.Writer) error { return root.GenZshCompletion(out) },
	"fish": func(root *cobra.Command, out io.Writer) error { return root.GenFishCompletion(out, true) },
}

// launchFlags holds the values bound to the root command's flags.
type launchFlags struct {
	dir        string
	newTab     bool
	newWindow  bool
	hold       bool
	listThemes bool
}

// newCommand builds the Cobra command tree shared by launch parsing and
// shell completion generation, so flags cannot drift between them.
func newCommand() (*cobra.Command, *launchFlags) {
	f := &launchFlags{}
	root := &cobra.Command{
		Use:               "xtty [flags] [-e COMMAND [ARG...] | -- COMMAND [ARG...]]",
		Short:             "A terminal emulator for Linux",
		Args:              cobra.NoArgs,
		SilenceUsage:      true,
		SilenceErrors:     true,
		ValidArgsFunction: cobra.NoFileCompletions,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !f.listThemes {
				return cmd.Help()
			}
			if cmd.Flags().Changed(flagWorkingDirectory) || cmd.Flags().Changed(flagNewTab) || cmd.Flags().Changed(flagNewWindow) || cmd.Flags().Changed(flagHold) {
				return errors.New("--list-themes cannot be combined with launch options")
			}
			// Pre-nsgo.Run there is no app scope, so use the scope-free app
			// config directory.
			dir := config.AppConfigDir()
			for _, name := range config.ThemeNamesIn(dir) {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
					return err
				}
			}
			return nil
		},
	}
	root.Flags().StringVarP(&f.dir, flagWorkingDirectory, "d", "", usageWorkingDirectory)
	root.Flags().BoolVar(&f.newTab, flagNewTab, false, usageNewTab)
	root.Flags().BoolVar(&f.newWindow, flagNewWindow, false, usageNewWindow)
	root.Flags().BoolVar(&f.hold, flagHold, false, usageHold)
	root.Flags().BoolVar(&f.listThemes, flagListThemes, false, usageListThemes)
	_ = root.RegisterFlagCompletionFunc(flagWorkingDirectory, completeDirectories)
	root.AddCommand(newCompletionCommand())
	return root, f
}

func newCompletionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "completion <bash|zsh|fish>",
		Short: "Print a shell completion script",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("usage: xtty completion <bash|zsh|fish>")
			}
			if !validShell(args[0]) {
				return fmt.Errorf("unsupported shell %q (use %s)", args[0], strings.Join(completionShells, ", "))
			}
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			var out []string
			for _, shell := range completionShells {
				if strings.HasPrefix(shell, toComplete) {
					out = append(out, shell)
				}
			}
			return out, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return writeCompletion(cmd.Root(), args[0], cmd.OutOrStdout())
		},
	}
}

// completeDirectories lists directories matching toComplete, keeping the
// prefix the user typed (including a leading ~/). Cobra's Bash and Zsh
// scripts support ShellCompDirectiveFilterDirs, but its Fish script does not
// implement that directive and falls back to regular file completion, so
// returning the matching directories directly keeps all three shells
// directory-only.
func completeDirectories(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if toComplete == "~" {
		return []string{"~/"}, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
	displayDir := ""
	displayBase := toComplete
	if i := lastSep(toComplete); i >= 0 {
		displayDir = toComplete[:i+1]
		displayBase = toComplete[i+1:]
	}
	searchDir := displayDir
	if searchDir == "" {
		searchDir = "."
	} else if expanded, err := pathx.ExpandHome(searchDir); err == nil {
		searchDir = expanded
	}
	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, displayBase) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(displayBase, ".") {
			continue
		}
		info, err := os.Stat(filepath.Join(searchDir, name))
		if err != nil || !info.IsDir() {
			continue
		}
		out = append(out, displayDir+name+"/")
	}
	return out, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
}

// lastSep is the index of the separator between the directory and the
// name being completed, or -1 when there is none. It follows
// pathx.ExpandHome: '/' is the separator, and a backslash counts only as
// the single separator right after a leading "~" ("~\\rest") — and only
// when no '/' follows it. Every later backslash is an ordinary character
// in a Linux filename, so "~/sub\\dir" and "~\\sub\\dir" complete the
// literal entry "sub\\dir" in the home directory, while "~\\/sub" still
// splits at its '/'.
func lastSep(s string) int {
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		return i
	}
	if strings.HasPrefix(s, `~\`) {
		return 1
	}
	return -1
}

func validShell(shell string) bool {
	_, ok := completionGenerators[shell]
	return ok
}

func writeCompletion(root *cobra.Command, shell string, out io.Writer) error {
	gen, ok := completionGenerators[shell]
	if !ok {
		return fmt.Errorf("unsupported shell %q (use %s)", shell, strings.Join(completionShells, ", "))
	}
	return gen(root, out)
}
