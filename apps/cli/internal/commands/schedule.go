package commands

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

func scheduleCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "schedule", Short: "Manage posting times, which the queue fills"}
	cmd.AddCommand(scheduleListCommand(), scheduleCreateCommand(), scheduleUpdateCommand(), scheduleDeleteCommand(),
		scheduleSuggestCommand(), scheduleNextCommand(), scheduleGoalCommand())
	return cmd
}

type postingTime struct {
	ID       string `json:"id"`
	Day      int    `json:"local_day_of_week"`
	Hour     int    `json:"local_hour"`
	Minute   int    `json:"local_minute"`
	Label    string `json:"label"`
	IsActive bool   `json:"is_active"`
}

var postingTimeHeader = []string{"ID", "DAY", "TIME", "LABEL", "ACTIVE"}

func (t postingTime) row() []string {
	return []string{t.ID, time.Weekday(t.Day).String(), fmt.Sprintf("%02d:%02d", t.Hour, t.Minute), t.Label, yesOrNo(t.IsActive)}
}

// clockFlags are a weekday and a time on the clock of the workspace.
type clockFlags struct {
	day, hour, minute int
	label             string
}

func (f *clockFlags) add(cmd *cobra.Command) {
	cmd.Flags().IntVar(&f.day, "day", 0, "day of the week, from 0 for Sunday to 6 for Saturday")
	cmd.Flags().IntVar(&f.hour, "hour", 0, "hour from 0 to 23, on the clock of the workspace")
	cmd.Flags().IntVar(&f.minute, "minute", 0, "minute from 0 to 59")
	cmd.Flags().StringVar(&f.label, "label", "", "name of the time")
}

func (f *clockFlags) check() error {
	for _, field := range []struct {
		flag       string
		value, max int
	}{{"--day", f.day, 6}, {"--hour", f.hour, 23}, {"--minute", f.minute, 59}} {
		if field.value < 0 || field.value > field.max {
			return fmt.Errorf("%s must be from 0 to %d", field.flag, field.max)
		}
	}
	return nil
}

// addAccount puts the ID of the named account into a query or body.
func addAccount(cmd *cobra.Command, client *api.Client, workspaceID, selector string, set func(id string)) error {
	ids, _, err := channelsNamed(cmd, client, workspaceID, []string{selector})
	if len(ids) > 0 {
		set(ids[0])
	}
	return err
}

func scheduleListCommand() *cobra.Command {
	var account string
	cmd := &cobra.Command{
		Use: "list", Short: "List the posting times of the workspace or of one account", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			query := url.Values{"workspace_id": {workspaceID}}
			if err := addAccount(cmd, client, workspaceID, account, func(id string) { query.Set("social_account_id", id) }); err != nil {
				return err
			}
			_, times, err := api.Call[[]api.Item[postingTime]](cmd.Context(), client, http.MethodGet, "/posting-schedules", query, nil)
			if err != nil {
				return err
			}
			return showList(cfg, *times, postingTimeHeader, "", func(item api.Item[postingTime]) []string { return item.View.row() })
		},
	}
	cmd.Flags().StringVar(&account, "account", "", "account with posting times of its own")
	return cmd
}

func scheduleCreateCommand() *cobra.Command {
	var clock clockFlags
	var account string
	cmd := &cobra.Command{
		Use: "create", Short: "Add a posting time", Args: cobra.NoArgs,
		Example: "postmovo schedule create --day 1 --hour 9 --minute 30 --account news",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := clock.check(); err != nil {
				return err
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			// The API wants the older fields too and does not read them when the
			// local ones are there.
			body := map[string]any{
				"workspace_id": workspaceID, "local_day_of_week": clock.day, "local_hour": clock.hour, "local_minute": clock.minute,
				"day_of_week": 0, "utc_hour": 0, "utc_minute": 0,
			}
			if clock.label != "" {
				body["label"] = clock.label
			}
			if err := addAccount(cmd, client, workspaceID, account, func(id string) { body["social_account_id"] = id }); err != nil {
				return err
			}
			raw, created, err := api.Call[postingTime](cmd.Context(), client, http.MethodPost, "/posting-schedules", nil, body)
			if err != nil {
				return err
			}
			return writerOf(cfg).ResultRows(raw, postingTimeHeader, [][]string{created.row()})
		},
	}
	clock.add(cmd)
	cmd.Flags().StringVar(&account, "account", "", "account the time is for; without it, it is for the workspace")
	_ = cmd.MarkFlagRequired("day")
	_ = cmd.MarkFlagRequired("hour")
	return cmd
}

func scheduleUpdateCommand() *cobra.Command {
	var clock clockFlags
	var active, inactive bool
	cmd := &cobra.Command{
		Use: "update <schedule-id>", Short: "Change a posting time or switch it off", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := clock.check(); err != nil {
				return err
			}
			// These names are older than the workspace's own clock, which they mean.
			body := map[string]any{}
			for _, field := range []struct {
				flag, name string
				value      any
			}{
				{"day", "day_of_week", clock.day}, {"hour", "utc_hour", clock.hour}, {"minute", "utc_minute", clock.minute}, {"label", "label", clock.label},
				{"active", "is_active", active}, {"inactive", "is_active", !inactive},
			} {
				if cmd.Flags().Changed(field.flag) {
					body[field.name] = field.value
				}
			}
			if len(body) == 0 {
				return errors.New("pass a flag to change")
			}
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			raw, updated, err := api.Call[postingTime](cmd.Context(), client, http.MethodPatch, "/posting-schedules/"+url.PathEscape(args[0]), nil, body)
			if err != nil {
				return err
			}
			return writerOf(cfg).ResultRows(raw, postingTimeHeader, [][]string{updated.row()})
		},
	}
	clock.add(cmd)
	cmd.Flags().BoolVar(&active, "active", false, "use the time again")
	cmd.Flags().BoolVar(&inactive, "inactive", false, "keep the time but do not use it")
	cmd.MarkFlagsMutuallyExclusive("active", "inactive")
	return cmd
}

func scheduleDeleteCommand() *cobra.Command {
	return &cobra.Command{
		Use: "delete <schedule-id>", Short: "Delete a posting time", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if err := askYes(cfg, fmt.Sprintf("Delete posting time %s?", args[0])); err != nil {
				return err
			}
			raw, answer, err := api.Call[api.ActionResult](cmd.Context(), client, http.MethodDelete, "/posting-schedules/"+url.PathEscape(args[0]), nil, nil)
			if err != nil {
				return err
			}
			return writerOf(cfg).Done(raw, "%s", firstGiven(answer.Message, "Deleted."))
		},
	}
}

func scheduleSuggestCommand() *cobra.Command {
	var perDay int
	cmd := &cobra.Command{
		Use: "suggest", Short: "Add posting times for every day of the week", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if perDay < 1 || perDay > 10 {
				return errors.New("--posts-per-day must be from 1 to 10")
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			if err := askYes(cfg, fmt.Sprintf("Add %d posting times?", 7*perDay)); err != nil {
				return err
			}
			raw, answer, err := api.Call[struct {
				Schedules []postingTime `json:"schedules"`
			}](cmd.Context(), client, http.MethodPost, "/posting-schedules/suggest", nil, map[string]any{"workspace_id": workspaceID, "posts_per_day": perDay})
			if err != nil {
				return err
			}
			rows := make([][]string, len(answer.Schedules))
			for i, added := range answer.Schedules {
				rows[i] = added.row()
			}
			return writerOf(cfg).ResultRows(raw, postingTimeHeader, rows)
		},
	}
	cmd.Flags().IntVar(&perDay, "posts-per-day", 3, "posting times for each day, from 1 to 10")
	return cmd
}

func scheduleNextCommand() *cobra.Command {
	var account string
	cmd := &cobra.Command{
		Use: "next", Short: "Show the next free posting time", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			query := url.Values{"workspace_id": {workspaceID}}
			if err := addAccount(cmd, client, workspaceID, account, func(id string) { query.Set("social_account_id", id) }); err != nil {
				return err
			}
			raw, next, err := api.Call[struct {
				Time    string      `json:"slot_time"`
				Message string      `json:"message"`
				Slot    postingTime `json:"slot"`
			}](cmd.Context(), client, http.MethodGet, "/posting-schedules/next-slot", query, nil)
			if err != nil {
				return err
			}
			if next.Time == "" {
				return writerOf(cfg).Done(raw, "%s", firstGiven(next.Message, "No posting time is free."))
			}
			return writerOf(cfg).ResultRows(raw, []string{"TIME", "SLOT", "MESSAGE"}, [][]string{{next.Time, next.Slot.ID, next.Message}})
		},
	}
	cmd.Flags().StringVar(&account, "account", "", "account with a queue of its own")
	return cmd
}

type postingGoal struct {
	AccountID   string `json:"social_account_id"`
	WeeklyPosts int    `json:"weekly_posts"`
	Sent        int    `json:"sent"`
}

func scheduleGoalCommand() *cobra.Command {
	var perWeek int
	cmd := &cobra.Command{
		Use: "goal [account]", Short: "Show or set how many posts a week an account should have", Args: cobra.MaximumNArgs(1),
		Long: "Show how many posts a week each account should have and how many went out in the last 7 days. With --per-week, set the number for one account.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			accountID := ""
			if len(args) == 1 {
				if accountID, err = resolveAccount(cmd, client, workspaceID, args[0]); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("per-week") {
				if accountID == "" {
					return errors.New("name the account the goal is for")
				}
				if perWeek < 0 || perWeek > 100 {
					return errors.New("--per-week must be from 0 to 100")
				}
				raw, goal, err := api.Call[postingGoal](cmd.Context(), client, http.MethodPut, "/accounts/"+url.PathEscape(accountID)+"/posting-goal", nil, map[string]int{"weekly_posts": perWeek})
				if err != nil {
					return err
				}
				return writerOf(cfg).Done(raw, "The goal for account %s is %d posts a week.", accountID, goal.WeeklyPosts)
			}
			now := time.Now().UTC()
			_, answer, err := api.Call[queueItems[api.Item[postingGoal]]](cmd.Context(), client, http.MethodGet, "/posting-schedules/posting-goals", url.Values{
				"workspace_id": {workspaceID}, "from": {now.AddDate(0, 0, -7).Format(time.RFC3339)}, "before": {now.Format(time.RFC3339)},
			}, nil)
			if err != nil {
				return err
			}
			goals := answer.Items
			if accountID != "" {
				goals = slices.DeleteFunc(goals, func(goal api.Item[postingGoal]) bool { return goal.View.AccountID != accountID })
			}
			return showList(cfg, goals, []string{"ACCOUNT", "WEEKLY POSTS", "SENT"}, "", func(goal api.Item[postingGoal]) []string {
				return []string{goal.View.AccountID, strconv.Itoa(goal.View.WeeklyPosts), strconv.Itoa(goal.View.Sent)}
			})
		},
	}
	cmd.Flags().IntVar(&perWeek, "per-week", 0, "set the goal, from 0 to 100; 0 takes it away")
	return cmd
}
