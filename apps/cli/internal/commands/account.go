package commands

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/accountpicker"
	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

func accountCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "account", Short: "Connect and manage channels",
		Long: "Connect and manage channels. Where a command asks for an account, name it by its ID, its slug, network:@user, network:server for networks with many servers, or by the network alone when only one is connected.",
	}
	cmd.AddCommand(accountListCommand(), accountConnectCommand(), accountConnectionCommand(), accountRenameCommand(), accountDisconnectCommand(),
		accountMentionsCommand(), accountSettingsCommand(), accountOptionsCommand(), accountCreateOptionCommand())
	return cmd
}

func channelsPage(instance string) string { return instance + "/settings?tab=channels" }

func noChannelsYet(platform, instance string) string {
	which := "channel"
	if platform != "" {
		which = platform + " channel"
	}
	return fmt.Sprintf("No %s is connected. Connect one with `postmovo account connect` or on %s", which, channelsPage(instance))
}

// channelsNamed finds the accounts people name. Without a name it asks nobody.
func channelsNamed(cmd *cobra.Command, client *api.Client, workspaceID string, selectors []string) ([]string, []api.SocialAccount, error) {
	if firstGiven(selectors...) == "" {
		return nil, nil, nil
	}
	accounts, err := client.Channels(cmd.Context(), workspaceID)
	if err != nil {
		return nil, nil, err
	}
	chosen, err := accountpicker.Resolve(selectors, accounts)
	return accountpicker.IDs(chosen), chosen, err
}

// accountOrID finds an account by any of its names. A word that fits none goes
// to the server as an ID: accounts that are switched off are not looked through.
func accountOrID(cmd *cobra.Command, cfg *config.Settings, client *api.Client, selector string) (string, error) {
	if strings.TrimSpace(selector) == "" {
		return "", errAccountRequired
	}
	id := ""
	workspaceID, err := chosenWorkspaceID(cmd.Context(), cfg, client)
	if err == nil {
		id, err = resolveAccount(cmd, client, workspaceID, selector)
	}
	if errors.Is(err, errNoWorkspace) || errors.Is(err, accountpicker.ErrNoMatch) {
		return selector, nil
	}
	return id, err
}

func accountListCommand() *cobra.Command {
	var network string
	cmd := &cobra.Command{
		Use: "list", Short: "List the connected channels", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			_, answer, err := api.Call[[]api.Item[api.SocialAccount]](cmd.Context(), client, http.MethodGet, "/accounts", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			accounts := *answer
			if network != "" {
				accounts = slices.DeleteFunc(accounts, func(item api.Item[api.SocialAccount]) bool {
					return accountpicker.Network(item.View.Platform) != accountpicker.Network(network)
				})
			}
			return showList(cfg, accounts, []string{"ID", "SLUG", "PLATFORM", "USERNAME", "LABEL", "INSTANCE", "ACTIVE", "RECONNECT"}, noChannelsYet(network, cfg.Instance), func(item api.Item[api.SocialAccount]) []string {
				account, reconnect := item.View, ""
				if account.NeedsReconnect {
					reconnect = "needed"
				}
				return []string{account.ID, account.Slug, account.Platform, account.Username, account.Alias, account.InstanceURL, yesOrNo(account.IsActive), reconnect}
			})
		},
	}
	cmd.Flags().StringVar(&network, "platform", "", "show the channels of one network")
	return cmd
}

func accountRenameCommand() *cobra.Command {
	var slug string
	cmd := &cobra.Command{
		Use: "rename <account>", Short: "Give a channel a new slug, the short name for commands", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			id, err := resolveAccount(cmd, client, workspaceID, args[0])
			if err != nil {
				return err
			}
			raw, account, err := api.Call[api.SocialAccount](cmd.Context(), client, http.MethodPatch, "/accounts/"+url.PathEscape(id), nil, map[string]string{"slug": strings.TrimSpace(slug)})
			if err != nil {
				return err
			}
			return writerOf(cfg).Done(raw, "Account %s is now called %s.", account.ID, account.Slug)
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "new slug")
	_ = cmd.MarkFlagRequired("slug")
	return cmd
}

func accountDisconnectCommand() *cobra.Command {
	return &cobra.Command{
		Use: "disconnect <account>", Short: "Take a channel out of PostMovo", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			id, err := accountOrID(cmd, cfg, client, args[0])
			if err != nil {
				return err
			}
			if err := askYes(cfg, fmt.Sprintf("Disconnect account %s?", args[0])); err != nil {
				return err
			}
			path := "/accounts/" + url.PathEscape(id)
			_, _, err = api.Call[struct{}](cmd.Context(), client, http.MethodDelete, path, nil, nil)
			// The last account of a sign-in goes together with the sign-in.
			var answer *api.Error
			if errors.As(err, &answer) && answer.StatusCode == http.StatusConflict {
				_, _, err = api.Call[struct{}](cmd.Context(), client, http.MethodDelete, path+"/grant", nil, nil)
			}
			if err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": id, "status": "disconnected"}, "Disconnected account %s.", args[0])
		},
	}
}

func accountMentionsCommand() *cobra.Command {
	var search string
	cmd := &cobra.Command{
		Use: "mentions <account>", Short: "Find people and pages a post can mention, as JSON", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			id, err := resolveAccount(cmd, client, workspaceID, args[0])
			if err != nil {
				return err
			}
			query := url.Values{}
			if search != "" {
				query.Set("query", search)
			}
			raw, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodGet, "/accounts/"+url.PathEscape(id)+"/mentions", query, nil)
			if err != nil {
				return err
			}
			return writerOf(cfg).JSON(raw)
		},
	}
	cmd.Flags().StringVar(&search, "query", "", "name to look for; on Discord leave it out to list the roles")
	return cmd
}
