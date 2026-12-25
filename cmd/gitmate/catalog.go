package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"gitmate/internal/app"
	"gitmate/internal/config"

	"github.com/spf13/cobra"
)

type catalogOptions struct{ all, tree bool }

func addCatalogCommands(root *cobra.Command) {
	root.AddGroup(&cobra.Group{ID: "catalog", Title: "Saved catalog:"})
	for _, view := range []struct{ use, short string }{
		{"projects", "Main project catalog"},
		{"local", "Absolute paths of local checkouts"},
		{"remote", "Projects without a local checkout"},
		{"starred", "Projects starred on GitHub or GitLab"},
		{"hidden", "Manually hidden projects"},
		{"outdated", "Checkouts behind upstream"},
		{"issues", "Projects with repository or operation errors, missing checkouts or diverged branches"},
		{"dirty", "Checkouts with local changes"},
		{"unassigned", "Projects without a workspace assignment"},
		{"gitlab", "GitLab projects"},
		{"github", "GitHub repositories"},
		{"workspace [name]", "Assigned paths in one or all workspaces"},
	} {
		var options catalogOptions
		cmd := &cobra.Command{
			Use: view.use, Short: view.short, GroupID: "catalog", Args: cobra.NoArgs,
			Long: view.short + ". Reads saved data without scanning workspaces or contacting servers.",
			RunE: options.run,
		}
		if cmd.Name() == "workspace" {
			cmd.Args = cobra.MaximumNArgs(1)
		}
		cmd.Flags().BoolVarP(&options.tree, "tree", "t", false, "Print a directory tree")
		cmd.Flags().Bool("list", false, "Print one path per line (default)")
		cmd.MarkFlagsMutuallyExclusive("tree", "list")
		if cmd.Name() != "hidden" {
			cmd.Flags().BoolVarP(&options.all, "all", "a", false, "Include manually hidden and filtered archived projects")
		}
		root.AddCommand(cmd)
	}
}

func (opts *catalogOptions) run(cmd *cobra.Command, args []string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	s, err := app.ReadSnapshot(cmd.Context(), paths)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("saved catalog incomplete, run gitmate to initialize it: %w", err)
	}
	if err != nil {
		return err
	}
	space := ""
	if len(args) != 0 {
		space = args[0]
		if !slices.ContainsFunc(s.Workspaces, func(w config.Workspace) bool { return w.Name == space }) {
			return fmt.Errorf("unknown workspace %q", space)
		}
	}
	return opts.write(cmd.OutOrStdout(), &s, cmd.Name(), space)
}

type catalogEntry struct {
	root, path, checkout string
}

func (opts catalogOptions) write(out io.Writer, s *app.Snapshot, view, space string) error {
	var entries []catalogEntry
	for i := range s.Rows {
		r := &s.Rows[i]
		if !s.InScope(view, *r) || (!opts.all && !s.Visible(view, *r)) || (space != "" && r.Workspace() != space) {
			continue
		}
		e := catalogEntry{root: r.SourceName(), path: r.NamespacePath}
		switch view {
		case "local":
			e.root, e.path = r.Assignment.WorkspacePath, r.Assignment.RelativePath
		case "workspace":
			e.root, e.path = r.Workspace(), r.Assignment.RelativePath
		default:
			if e.path == "" {
				e.path = fmt.Sprint(r.ProjectID)
			}
			if r.Assignment != nil {
				e.checkout = r.LocalPath
			}
		}
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b catalogEntry) int {
		if c := strings.Compare(a.root, b.root); c != 0 {
			return c
		}
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return strings.Compare(a.checkout, b.checkout)
	})
	w := bufio.NewWriter(out)
	// Only show checkout paths for names that are ambiguous in this view.
	for i, e := range entries {
		same := func(j int) bool {
			return j >= 0 && j < len(entries) && entries[j].root == e.root && entries[j].path == e.path
		}
		if !same(i-1) && !same(i+1) {
			entries[i].checkout = ""
		}
		if !opts.tree {
			_, _ = fmt.Fprintln(w, safeText(e.root)+"/"+entries[i].label())
		}
	}
	for opts.tree && len(entries) > 0 {
		root := entries[0].root
		n := 1
		for n < len(entries) && entries[n].root == root {
			n++
		}
		_, _ = fmt.Fprintln(w, safeText(root))
		printTree(w, "", entries[:n])
		entries = entries[n:]
	}
	return w.Flush()
}

func (e catalogEntry) label() string {
	if e.checkout != "" {
		return safeText(e.path) + "\t" + safeText(e.checkout)
	}
	return safeText(e.path)
}

// The sorted entries of a directory are contiguous. Strip one level in place
// so checkout labels never participate in the namespace hierarchy.
func printTree(w *bufio.Writer, prefix string, entries []catalogEntry) {
	for len(entries) > 0 {
		folder, _, branch := strings.Cut(entries[0].path, "/")
		n := 1
		label := entries[0].label()
		if branch {
			label = safeText(folder) + "/"
			for n < len(entries) && strings.HasPrefix(entries[n].path, folder+"/") {
				n++
			}
			for i := range entries[:n] {
				entries[i].path = entries[i].path[len(folder)+1:]
			}
		}
		connector, indent := "├── ", "│   "
		if n == len(entries) {
			connector, indent = "└── ", "    "
		}
		_, _ = fmt.Fprintln(w, prefix+connector+label)
		if branch {
			printTree(w, prefix+indent, entries[:n])
		}
		entries = entries[n:]
	}
}

func safeText(value string) string {
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return fmt.Sprintf("%q", value)
	}
	return value
}
