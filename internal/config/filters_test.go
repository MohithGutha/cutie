package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestOwnerAndRepoFilters(t *testing.T) {
	fresh(t)
	writeConfig(t, `
[github]
include_owners = ["acme", "me"]
exclude_owners = ["noisy-bot-org"]
exclude_repos  = ["acme/old.archive", "me/scratch_pad"]
`)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Owners, []string{"acme", "me"}) || !reflect.DeepEqual(c.NotOwners, []string{"noisy-bot-org"}) ||
		!reflect.DeepEqual(c.NotRepos, []string{"acme/old.archive", "me/scratch_pad"}) {
		t.Fatalf("%+v", c)
	}
	if got := c.SearchScope(); got != "user:acme user:me -user:noisy-bot-org -repo:acme/old.archive -repo:me/scratch_pad" {
		t.Fatalf("scope = %q", got)
	}
}

func TestNoFiltersMeanEverything(t *testing.T) {
	fresh(t)
	c, err := Load()
	if err != nil || c.SearchScope() != "" || c.Owners != nil {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestFilterEntriesAreValidated(t *testing.T) {
	cases := map[string]string{
		`include_owners = ["acme corp"]`:      `github.include_owners entries must be GitHub user or org names, got "acme corp"`,
		`include_owners = ["-acme"]`:          `github.include_owners entries must be GitHub user or org names, got "-acme"`,
		`exclude_owners = ["a\"b"]`:           `github.exclude_owners entries must be GitHub user or org names, got "a\"b"`,
		`exclude_owners = [""]`:               `github.exclude_owners entries must be GitHub user or org names, got ""`,
		`exclude_repos = ["just-a-name"]`:     `github.exclude_repos entries must be repos written owner/name, got "just-a-name"`,
		`exclude_repos = ["acme/a b"]`:        `github.exclude_repos entries must be repos written owner/name, got "acme/a b"`,
		`exclude_repos = ["acme/x repo:y/z"]`: `github.exclude_repos entries must be repos written owner/name`,
		`include_owners = "acme"`:             "include_owners",
	}
	for line, want := range cases {
		fresh(t)
		path := writeConfig(t, "[github]\n"+line+"\n")
		if _, err := Load(); err == nil || !strings.HasPrefix(err.Error(), path+": ") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s:\n got  %v\n want …%s…", line, err, want)
		}
	}
	fresh(t)
	writeConfig(t, "[github]\ninclude_owners = [\""+strings.Repeat("a", 39)+"\"]\n")
	if _, err := Load(); err != nil {
		t.Fatalf("a 39-character login is valid: %v", err)
	}
	writeConfig(t, "[github]\ninclude_owners = [\""+strings.Repeat("a", 40)+"\"]\n")
	if _, err := Load(); err == nil {
		t.Fatal("GitHub logins are at most 39 characters")
	}
}
