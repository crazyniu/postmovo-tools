// Package accountpicker finds the channels a person names on the command line.
package accountpicker

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

// ErrNoMatch says that a selector fits no active account.
var ErrNoMatch = errors.New("no active account")

// ownServers are the networks whose accounts live on many servers, so that the
// name of the server can choose one.
var ownServers = []string{"mastodon", "pixelfed", "peertube", "lemmy", "piefed"}

// kinds are the ways to name an account, the most exact one first.
var kinds = []func(selector string, account api.SocialAccount) bool{
	func(selector string, account api.SocialAccount) bool { return account.ID == selector },
	func(selector string, account api.SocialAccount) bool {
		return account.Slug != "" && strings.EqualFold(account.Slug, selector)
	},
	func(selector string, account api.SocialAccount) bool {
		network, name, found := strings.Cut(selector, ":")
		if !found || !sameNetwork(network, account) {
			return false
		}
		name = strings.TrimPrefix(name, "@")
		return name != "" && (strings.EqualFold(strings.TrimPrefix(account.Username, "@"), name) ||
			slices.Contains(ownServers, account.Platform) && strings.EqualFold(host(account.InstanceURL), name))
	},
	func(selector string, account api.SocialAccount) bool { return sameNetwork(selector, account) },
}

// Network is the name of a network as the API writes it.
func Network(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "twitter" {
		return "x"
	}
	return name
}

func sameNetwork(name string, account api.SocialAccount) bool {
	return Network(name) == Network(account.Platform)
}

func host(address string) string {
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return address
}

// Resolve returns the active accounts the selectors name, in their order and
// each once. Empty selectors are left out.
func Resolve(selectors []string, accounts []api.SocialAccount) ([]api.SocialAccount, error) {
	var chosen []api.SocialAccount
	for _, selector := range selectors {
		if selector = strings.TrimSpace(selector); selector == "" {
			continue
		}
		account, err := pick(selector, accounts)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(chosen, func(other api.SocialAccount) bool { return other.ID == account.ID }) {
			chosen = append(chosen, account)
		}
	}
	return chosen, nil
}

func pick(selector string, accounts []api.SocialAccount) (api.SocialAccount, error) {
	for _, fits := range kinds {
		var found []api.SocialAccount
		for _, account := range accounts {
			if account.IsActive && fits(selector, account) {
				found = append(found, account)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			names := make([]string, len(found))
			for i, account := range found {
				if names[i] = account.Slug; names[i] == "" {
					names[i] = account.ID
				}
			}
			return api.SocialAccount{}, fmt.Errorf("%q fits more than one account; name one of them: %s", selector, strings.Join(names, ", "))
		}
	}
	return api.SocialAccount{}, fmt.Errorf("%w for %q; see `postmovo account list`", ErrNoMatch, selector)
}

// IDs are the IDs of accounts.
func IDs(accounts []api.SocialAccount) []string {
	ids := make([]string, len(accounts))
	for i, account := range accounts {
		ids[i] = account.ID
	}
	return ids
}
