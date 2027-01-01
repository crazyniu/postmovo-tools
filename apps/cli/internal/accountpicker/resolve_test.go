package accountpicker

import (
	"errors"
	"strings"
	"testing"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

var accounts = []api.SocialAccount{
	{ID: "acc-x", Slug: "news", Platform: "x", Username: "daily", IsActive: true},
	{ID: "acc-b", Slug: "x", Platform: "bluesky", Username: "daily.example.org", IsActive: true},
	{ID: "acc-m1", Slug: "fedi", Platform: "mastodon", Username: "@daily", InstanceURL: "https://social.example.org", IsActive: true},
	{ID: "acc-m2", Platform: "mastodon", Username: "daily", InstanceURL: "https://local.example:3000", IsActive: true},
	{ID: "acc-t", Slug: "clips", Platform: "tiktok", Username: "clips"},
}

func TestTheMostExactNameOfAnAccountDecides(t *testing.T) {
	for selector, want := range map[string]string{
		"acc-m1": "acc-m1", "News": "acc-x", // an ID, a slug
		"x":                           "acc-b", // a slug goes before the network of the same name
		"twitter":                     "acc-x",
		"X:@Daily":                    "acc-x",
		"twitter:news":                "", // a slug is no user name
		"mastodon:social.example.org": "acc-m1", "mastodon:LOCAL.example:3000": "acc-m2",
		"mastodon:local.example": "", "bluesky:daily.example.org": "acc-b",
		"clips": "", "tiktok": "", "threads": "", // not active, or not there
	} {
		found, err := Resolve([]string{selector}, accounts)
		if want == "" {
			if !errors.Is(err, ErrNoMatch) || !strings.Contains(err.Error(), selector) {
				t.Errorf("%s = %v, %v; want no match that names it", selector, IDs(found), err)
			}
		} else if err != nil || strings.Join(IDs(found), ",") != want {
			t.Errorf("%s = %v, %v; want %s", selector, IDs(found), err, want)
		}
	}
}

func TestAnAmbiguousAccountNamesTheChoices(t *testing.T) {
	for _, selector := range []string{"mastodon", "mastodon:daily"} {
		_, err := Resolve([]string{selector}, accounts)
		if err == nil || !strings.Contains(err.Error(), "fedi, acc-m2") {
			t.Errorf("%s: err = %v", selector, err)
		}
	}
}

func TestAccountsKeepTheOrderOfTheirNames(t *testing.T) {
	found, err := Resolve([]string{" fedi", "", "news", "acc-m1", "twitter"}, accounts)
	if got := strings.Join(IDs(found), ","); err != nil || got != "acc-m1,acc-x" {
		t.Errorf("accounts = %s, %v", got, err)
	}
}
