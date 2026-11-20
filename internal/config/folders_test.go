package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFoldersAndAgentArgs(t *testing.T) {
	home := fresh(t)
	path := writeConfig(t, `
[agent]
kind = "claude"
args = ["--model", "sonnet", "~/global.json"]

[[folders]]
path = "~/work"
start_in = "folder"
agent = { kind = "codex", args = ["--settings", "~/work/lean.json", "x y"] }

[[folders]]
path = "side"

[[folders]]
path = "/abs/none"
start_in = "clone"
[folders.agent]
args = []
`)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []Folder{
		{Path: filepath.Join(home, "work"), StartIn: StartInFolder, Agent: "codex", Args: []string{"--settings", filepath.Join(home, "work", "lean.json"), "x y"}},
		{Path: filepath.Join(filepath.Dir(path), "side"), StartIn: StartInClone},
		{Path: "/abs/none", StartIn: StartInClone, Args: []string{}},
	}
	if !reflect.DeepEqual(c.Folders, want) {
		t.Fatalf("folders:\n got  %+v\n want %+v", c.Folders, want)
	}
	if !reflect.DeepEqual(c.AgentArgs, []string{"--model", "sonnet", filepath.Join(home, "global.json")}) {
		t.Fatalf("agent args: %q", c.AgentArgs)
	}

	for i, w := range []struct {
		kind string
		args []string
	}{
		{"codex", want[0].Args}, // the folder's own agent and args
		{"claude", c.AgentArgs}, // inherits both
		{"claude", []string{}},  // args = [] means none, not inherit
	} {
		kind, args := c.AgentFor(c.Folders[i])
		if kind != w.kind || !reflect.DeepEqual(args, w.args) {
			t.Errorf("folder %d: %s %q, want %s %q", i+1, kind, args, w.kind, w.args)
		}
	}
}

func TestCutieRootReplacesTheFolders(t *testing.T) {
	fresh(t)
	writeConfig(t, "[[folders]]\npath = \"/a\"\n[[folders]]\npath = \"/b\"\n")
	t.Setenv("CUTIE_ROOT", "/src")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Folders, []Folder{{Path: "/src", StartIn: StartInClone}}) {
		t.Fatalf("folders = %+v", c.Folders)
	}
}

func TestFolderErrors(t *testing.T) {
	cases := map[string]string{
		"[[folders]]\nstart_in = \"clone\"\n":                    `folders[1].path must be the folder holding your clones, got ""`,
		"[[folders]]\npath = \"/a\"\n[[folders]]\npath = \"\"\n": `folders[2].path must be the folder holding your clones, got ""`,
		"[[folders]]\npath = \"/a\"\nstart_in = \"repo\"\n":      `folders[1].start_in must be "clone" or "folder", got "repo"`,
		"[[folders]]\npath = \"/a\"\nagent = { kind = \"\" }\n":  `folders[1].agent.kind must be an agent kind such as omp or claude, got ""`,
		"[[folders]]\npath = \"/a\"\nstartin = \"clone\"\n":      "unknown setting(s): folders.startin",
		"[agent]\nargs = \"--model sonnet\"\n":                   "args",
	}
	for body, want := range cases {
		fresh(t)
		path := writeConfig(t, body)
		_, err := Load()
		if err == nil || !strings.HasPrefix(err.Error(), path+": ") || !strings.Contains(err.Error(), want) {
			t.Errorf("file %q:\n got  %v\n want …%s…", body, err, want)
		}
	}
}

func TestHomePathsNeedAHome(t *testing.T) {
	for body, want := range map[string]string{
		"[agent]\nargs = [\"~/x\"]\n":                                ": agent.args: ",
		"[[folders]]\npath = \"~/work\"\n":                           ": folders[1].path: ",
		"[[folders]]\npath = \"/a\"\nagent = { args = [\"~/x\"] }\n": ": folders[1].agent.args: ",
	} {
		fresh(t)
		path := writeConfig(t, body)
		t.Setenv("CUTIE_CONFIG", path)
		t.Setenv("HOME", "")
		if _, err := Load(); err == nil || !strings.HasPrefix(err.Error(), path+want) {
			t.Errorf("%q: err = %v", body, err)
		}
	}
}

func TestArgsWithoutAHomePrefixAreKept(t *testing.T) {
	fresh(t)
	writeConfig(t, "[agent]\nargs = [\"~user/x\", \"a~/b\", \"~\"]\n")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AgentArgs[0] != "~user/x" || c.AgentArgs[1] != "a~/b" || c.AgentArgs[2] == "~" {
		t.Fatalf("only a leading ~/ or a lone ~ is your home: %q", c.AgentArgs)
	}
}
