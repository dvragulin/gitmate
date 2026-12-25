package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := command().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "GitMate:", err)
		os.Exit(1)
	}
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "gitmate", Short: "GitMate · GitLab and GitHub repository manager", Version: version,
		Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: withApp(func(cmd *cobra.Command, a *app.App, paths config.Paths) error {
			// Include startup scans in the very first frame.
			a.Start()
			initial, err := a.Snapshot()
			if err != nil {
				return err
			}
			settings := tui.LoadSettings(paths.Dir, a.UI())
			settings.Version = version
			options := []tea.ProgramOption{tea.WithAltScreen(), tea.WithContext(cmd.Context()), tea.WithoutSignalHandler()}
			if a.UI().EnableMouse {
				options = append(options, tea.WithMouseAllMotion())
			}
			ui := tui.NewWithSettings(a, initial, settings)
			_, err = tea.NewProgram(ui, options...).Run()
			if err == nil {
				return ui.SaveState()
			}
			if cmd.Context().Err() != nil && errors.Is(err, tea.ErrProgramKilled) {
				return nil
			}
			return err
		}),
	}
	root.SetVersionTemplate("GitMate version {{.Version}}\n")
	var language string
	demo := &cobra.Command{Use: "demo", Short: "Explore a read-only sample catalog", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if language != "en" && language != "ru" {
			return errors.New("language must be en or ru")
		}
		_, err := tea.NewProgram(tui.Demo(version, language), tea.WithAltScreen(), tea.WithMouseAllMotion(), tea.WithContext(cmd.Context())).Run()
		return err
	}}
	demo.Flags().StringVar(&language, "language", "en", "Interface language (en or ru)")
	root.AddCommand(demo)
	addCatalogCommands(root)
	root.AddCommand(&cobra.Command{
		Use: "init", Short: "Initialize the application data directory", Args: cobra.NoArgs,
		RunE: withApp(func(cmd *cobra.Command, _ *app.App, p config.Paths) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), p.Dir)
			return err
		}),
	})
	root.AddCommand(&cobra.Command{
		Use: "check-config", Short: "Validate config.yaml", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, err := config.ResolvePaths()
			if err != nil {
				return err
			}
			unlock, err := paths.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			if _, err := config.Load(paths.Config); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), paths.Config)
			return err
		},
	})
	return root
}

func withApp(run func(*cobra.Command, *app.App, config.Paths) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) (err error) {
		paths, err := config.ResolvePaths()
		if err != nil {
			return err
		}
		a, err := app.Open(cmd.Context(), paths)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, a.Close()) }()
		return run(cmd, a, paths)
	}
}
