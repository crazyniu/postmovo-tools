package config

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/pflag"
)

const (
	// DefaultProfile is used when nobody names one.
	DefaultProfile = "default"
	// DefaultInstance is the hosted service.
	DefaultInstance = "https://app.postmovo.com"
)

// Settings is what one command works with.
type Settings struct {
	File        *File
	Path        string
	ProfileName string
	Profile     Profile
	Instance    string
	// InstanceGiven says that a flag, the environment or the profile names the
	// address; otherwise it is the hosted service.
	InstanceGiven bool
	// Workspace is the name or ID of a flag or the environment. The one of the
	// profile stays in Profile.
	Workspace string
	// Token is the key of a flag or the environment, not a stored one.
	Token string
	// InsecureStorage prefers credentials.json to the keyring.
	InsecureStorage bool

	AsJSON, Quiet, Yes bool

	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// AddFlags declares the flags that every command takes.
func AddFlags(flags *pflag.FlagSet) {
	flags.String("profile", "", "profile to use")
	flags.String("instance", "", "address of PostMovo")
	flags.String("token", "", "API key; POSTMOVO_TOKEN keeps it out of the list of running programs")
	flags.String("workspace", "", "workspace, by name or ID")
	flags.Bool("json", false, "print the answer as JSON")
	flags.Bool("quiet", false, "print only errors")
	flags.Bool("yes", false, "answer every question with yes")
	flags.Bool("no-color", false, "print without colors")
}

// Load reads flags, environment and file, in this order of rank. With a broken
// file it answers what the other two say, beside the error.
func Load(flags *pflag.FlagSet) (*Settings, error) {
	folder, err := settingsFolder()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(folder, "config.toml")
	file, err := readFile(path)
	runtime := &Settings{File: file, Path: path}
	runtime.ProfileName = cmp.Or(given(flags, "profile", "POSTMOVO_PROFILE"), file.CurrentProfile, DefaultProfile)
	runtime.Profile = file.Profiles[runtime.ProfileName]
	address := cmp.Or(given(flags, "instance", "POSTMOVO_INSTANCE"), strings.TrimSpace(runtime.Profile.Instance))
	runtime.InstanceGiven = address != ""
	runtime.Instance = strings.TrimRight(cmp.Or(address, DefaultInstance), "/")
	runtime.Workspace = given(flags, "workspace", "POSTMOVO_WORKSPACE")
	runtime.Token = given(flags, "token", "POSTMOVO_TOKEN")
	runtime.InsecureStorage = parseBool(os.Getenv("POSTMOVO_INSECURE_STORAGE"))
	runtime.AsJSON = isOn(flags, "json", "POSTMOVO_OUTPUT_JSON", runtime.Profile.Output == "json")
	runtime.Quiet = isOn(flags, "quiet", "POSTMOVO_QUIET", false)
	runtime.Yes = isOn(flags, "yes", "POSTMOVO_YES", false)
	return runtime, err
}

// CheckProfile refuses a profile that nobody made.
func (r *Settings) CheckProfile() error {
	if _, known := r.File.Profiles[r.ProfileName]; known || r.ProfileName == DefaultProfile {
		return nil
	}
	return fmt.Errorf("profile %q not found in %s; add it with `postmovo instance add %s <address>`", r.ProfileName, r.Path, r.ProfileName)
}

// CredentialsPath is where keys lie that are not in the keyring.
func (r *Settings) CredentialsPath() string {
	return filepath.Join(filepath.Dir(r.Path), "credentials.json")
}

func settingsFolder() (string, error) {
	if folder := os.Getenv("POSTMOVO_CONFIG_DIR"); folder != "" {
		return folder, nil
	}
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the folder for settings, or set POSTMOVO_CONFIG_DIR: %w", err)
	}
	return filepath.Join(folder, "postmovo"), nil
}

func given(flags *pflag.FlagSet, flag, variable string) string {
	value, _ := flags.GetString(flag)
	return cmp.Or(strings.TrimSpace(value), strings.TrimSpace(os.Getenv(variable)))
}

func isOn(flags *pflag.FlagSet, flag, variable string, otherwise bool) bool {
	if flags.Changed(flag) {
		on, _ := flags.GetBool(flag)
		return on
	}
	if value := os.Getenv(variable); value != "" {
		return parseBool(value)
	}
	return otherwise
}

func parseBool(value string) bool {
	on, _ := strconv.ParseBool(strings.ToLower(strings.TrimSpace(value)))
	return on
}
