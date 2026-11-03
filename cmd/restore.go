package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/clean"
	"github.com/fakihariefnoto/storaclaim/internal/render"
)

func newRestoreCmd() *cobra.Command {
	var session string
	var list bool
	cmd := &cobra.Command{
		Use:   "restore",
		Short: "Undo a clean session from the trash",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if list {
				return printSessions(cmd)
			}
			res, err := clean.Restore(cfg, session)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "  restored %d targets (%s), %d failed\n", res.Restored, render.Bytes(res.Bytes), res.Failed)
			return nil
		},
	}
	cmd.Flags().StringVar(&session, "session", "latest", "session id, or latest")
	cmd.Flags().BoolVar(&list, "list", false, "list sessions instead of restoring")
	return cmd
}

func newSessionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sessions",
		Short: "List clean sessions that can be restored",
		RunE:  func(cmd *cobra.Command, args []string) error { return printSessions(cmd) },
	}
}

func printSessions(cmd *cobra.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	sessions, err := clean.Sessions(cfg)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if len(sessions) == 0 {
		fmt.Fprintln(out, "  no clean sessions")
		return nil
	}
	for _, s := range sessions {
		state := "active"
		if _, err := clean.ManifestFor(cfg, s.ID); err != nil {
			state = "missing"
		}
		fmt.Fprintf(out, "  %s  %-8s  %d entries  %s  [%s]\n",
			s.ID, render.Bytes(s.Freed), s.Entries, render.Age(s.Created), state)
	}
	return nil
}
