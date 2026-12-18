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
		fmt.Fprintln(os.Stderr, "gitmate:", err)
		os.Exit(1)
	}
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "gitmate", Short: "GitLab project catalog and local workspace", Version: version,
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
	root.AddCommand(&cobra.Command{
		Use: "init", Short: "Initialize the application data directory", Args: cobra.NoArgs,
		RunE: withApp(func(cmd *cobra.Command, _ *app.App, p config.Paths) error {
			fmt.Fprintln(cmd.OutOrStdout(), p.Dir)
			return nil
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
			fmt.Fprintln(cmd.OutOrStdout(), paths.Config)
			return nil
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
