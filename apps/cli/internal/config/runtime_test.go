package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// load reads the settings as a command with these arguments does.
func load(t *testing.T, args ...string) (*Settings, error) {
	t.Helper()
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	AddFlags(flags)
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}
	return Load(flags)
}

func settings(t *testing.T, text string) string {
	t.Helper()
	folder := t.TempDir()
	t.Setenv("POSTMOVO_CONFIG_DIR", folder)
	path := filepath.Join(folder, "config.toml")
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestAFlagGoesBeforeTheEnvironmentAndThatBeforeTheProfile(t *testing.T) {
	settings(t, `current_profile = "work"
[profiles.work]
instance = "https://work.example/"
output = "json"
[profiles.home]
instance = "https://home.example"
`)
	show := func(args ...string) string {
		cfg, err := load(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		found := []string{cfg.ProfileName, cfg.Instance, cfg.Token}
		if cfg.AsJSON {
			found = append(found, "json")
		}
		return strings.Join(found, " ")
	}
	if got := show(); got != "work https://work.example  json" {
		t.Errorf("profile: %s", got)
	}
	t.Setenv("POSTMOVO_PROFILE", " home ")
	t.Setenv("POSTMOVO_TOKEN", "op_environment")
	t.Setenv("POSTMOVO_OUTPUT_JSON", " TRUE ")
	if got := show(); got != "home https://home.example op_environment json" {
		t.Errorf("environment: %s", got)
	}
	t.Setenv("POSTMOVO_INSTANCE", "https://environment.example")
	if got := show("--profile", "work", "--token", "op_flag", "--json=false"); got != "work https://environment.example op_flag" {
		t.Errorf("flags: %s", got)
	}
	if got := show("--instance", "https://flag.example/"); got != "home https://flag.example op_environment json" {
		t.Errorf("flag for the address: %s", got)
	}
}

func TestSettingsAreWrittenWithoutLosingWhatTheProgramDoesNotKnow(t *testing.T) {
	path := settings(t, `current_profile = "work"
theme = "dark"
[profiles.work]
instance = "https://work.example"
default_set = "set-1"
token_label = "laptop"
colour = "red"
`)
	cfg, err := load(t)
	if err != nil {
		t.Fatal(err)
	}
	profile := cfg.File.Profiles["work"]
	profile.WorkspaceID = "ws-1"
	cfg.File.Profiles["work"] = profile
	if err := cfg.File.Save(); err != nil {
		t.Fatal(err)
	}
	written, _ := os.ReadFile(path)
	for _, want := range []string{`theme = "dark"`, `default_set = "set-1"`, `token_label = "laptop"`, `colour = "red"`, `workspace_id = "ws-1"`, `instance = "https://work.example"`} {
		if !strings.Contains(string(written), want) {
			t.Errorf("%s is gone:\n%s", want, written)
		}
	}
}

func TestSettingsAreForTheirOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has other rights")
	}
	path := settings(t, "")
	folder := filepath.Dir(path)
	if err := os.WriteFile(path, []byte("current_profile = \"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.File.Save(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{path: 0o600, folder: 0o700} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Errorf("rights of %s = %v, want %v", name, info.Mode().Perm(), want)
		}
	}
	if left, _ := os.ReadDir(folder); len(left) != 1 {
		t.Errorf("a half written file stays: %v", left)
	}
}

func TestBrokenSettingsAreNamedAndUnknownProfilesRefused(t *testing.T) {
	path := settings(t, "current_profile = \n")
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("broken file: %v", err)
	}
	settings(t, "")
	cfg, err := load(t, "--profile", "unknown")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.CheckProfile(); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("unknown profile: %v", err)
	}
	if cfg, _ := load(t); cfg.CheckProfile() != nil || cfg.Instance != DefaultInstance {
		t.Errorf("no settings at all must work: %+v", cfg)
	}
}
