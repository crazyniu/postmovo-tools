package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/accountpicker"
	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

func providerCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "provider", Short: "See the networks and what each of them takes"}
	cmd.AddCommand(providerListCommand(), providerReadinessCommand(), providerCapabilitiesCommand())
	return cmd
}

type provider struct {
	Platform    string `json:"platform"`
	DisplayName string `json:"display_name"`
	Name        string `json:"name"`
	InstanceURL string `json:"instance_url"`
	AuthMode    string `json:"auth_mode"`
	Status      string `json:"status"`
	Configured  bool   `json:"configured"`
}

func (p provider) state() string { return cmp.Or(p.Status, "unknown") }

func listProviders(ctx context.Context, client *api.Client) ([]api.Item[provider], error) {
	_, providers, err := api.Call[[]api.Item[provider]](ctx, client, http.MethodGet, "/accounts/providers", nil, nil)
	if err != nil {
		return nil, err
	}
	return *providers, nil
}

func providerListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List the networks and whether they can be connected", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			providers, err := listProviders(cmd.Context(), client)
			if err != nil {
				return err
			}
			return showList(cfg, providers, []string{"PROVIDER", "NAME", "AUTH", "CONFIGURED", "STATUS"}, "This PostMovo offers no networks.", func(item api.Item[provider]) []string {
				network := item.View
				return []string{network.Platform, cmp.Or(network.DisplayName, network.Name), network.AuthMode, yesOrNo(network.Configured), network.state()}
			})
		},
	}
}

type providerReadiness struct {
	Provider           string   `json:"provider"`
	State              string   `json:"state"`
	ConfiguredAppState string   `json:"configured_app_state"`
	ConnectedAccounts  int      `json:"connected_accounts"`
	BlockingIssues     []string `json:"blocking_issues"`
}

const (
	setKeys   = "set the keys of the network's app"
	reconnect = "reconnect the account"
)

func (r providerReadiness) nextAction() string {
	var actions []string
	add := func(action string) {
		if !slices.Contains(actions, action) {
			actions = append(actions, action)
		}
	}
	if r.ConfiguredAppState == "missing" {
		add(setKeys)
	}
	for _, issue := range r.BlockingIssues {
		switch issue {
		case "missing_configuration":
			add(setKeys)
		case "reconnect_required", "authorization_expired", "missing_scope":
			add(reconnect)
		case "disabled":
			add("ask an administrator to turn it on")
		case "readiness_evidence_unavailable":
			add("try again later")
		}
	}
	return strings.Join(actions, "; ")
}

func providerReadinessCommand() *cobra.Command {
	return &cobra.Command{
		Use: "readiness", Short: "Show what stops a network from publishing", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			_, answer, err := api.Call[struct {
				Providers []api.Item[providerReadiness] `json:"providers"`
			}](cmd.Context(), client, http.MethodGet, "/provider-readiness", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			return showList(cfg, answer.Providers, []string{"PROVIDER", "STATE", "APP", "ACCOUNTS", "BLOCKERS", "NEXT ACTION"}, "", func(item api.Item[providerReadiness]) []string {
				network := item.View
				return []string{network.Provider, network.State, network.ConfiguredAppState, strconv.Itoa(network.ConnectedAccounts), strings.Join(network.BlockingIssues, ","), network.nextAction()}
			})
		},
	}
}

type capability struct {
	Provider      string            `json:"provider"`
	Profile       string            `json:"profile"`
	OutputProfile string            `json:"output_profile"`
	Intents       []string          `json:"intents"`
	MediaShapes   []string          `json:"media_shapes"`
	Settings      []json.RawMessage `json:"settings"`
	TextLimit     int               `json:"text_limit"`
	Media         struct {
		MaxCount int `json:"max_count"`
	} `json:"media"`
}

func providerCapabilitiesCommand() *cobra.Command {
	var network, profile string
	cmd := &cobra.Command{
		Use: "capabilities", Short: "List the kinds of posts each network takes, with their limits", Args: cobra.NoArgs,
		Example: "postmovo provider capabilities --provider bluesky\npostmovo provider capabilities --content-profile short_video --json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			_, document, err := api.Call[map[string]json.RawMessage](cmd.Context(), client, http.MethodGet, "/capabilities", nil, nil)
			if err != nil {
				return err
			}
			var items []api.Item[capability]
			if list := (*document)["capabilities"]; list != nil {
				if err := json.Unmarshal(list, &items); err != nil {
					return err
				}
			}
			items = slices.DeleteFunc(items, func(item api.Item[capability]) bool {
				found := item.View
				return network != "" && accountpicker.Network(network) != found.Provider ||
					profile != "" && profile != found.Profile && profile != found.OutputProfile
			})
			if cfg.AsJSON {
				list, err := json.Marshal(append([]api.Item[capability]{}, items...))
				if err != nil {
					return err
				}
				(*document)["capabilities"] = list
				return writerOf(cfg).JSON(document)
			}
			return showList(cfg, items, []string{"PROVIDER", "PROFILE", "OUTPUT", "INTENTS", "MEDIA", "TEXT LIMIT", "MAX MEDIA", "SETTINGS"}, "", func(item api.Item[capability]) []string {
				found, limit := item.View, ""
				if found.TextLimit > 0 {
					limit = strconv.Itoa(found.TextLimit)
				}
				return []string{found.Provider, found.Profile, found.OutputProfile, strings.Join(found.Intents, ","), strings.Join(found.MediaShapes, ","), limit, strconv.Itoa(found.Media.MaxCount), strconv.Itoa(len(found.Settings))}
			})
		},
	}
	cmd.Flags().StringVar(&network, "provider", "", "show one network")
	cmd.Flags().StringVar(&profile, "content-profile", "", "show one kind of post, by the profile it is written in or comes out as")
	return cmd
}
