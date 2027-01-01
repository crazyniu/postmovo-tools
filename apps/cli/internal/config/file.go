// Package config reads the settings of the command line: flags, environment
// and the profiles in config.toml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/postmovo/postmovo/apps/cli/internal/safefile"
)

// Profile is one named address with its workspace. Scripts read the JSON
// names, which `instance list` prints.
type Profile struct {
	Instance      string `toml:"instance" json:"Instance"`
	WorkspaceID   string `toml:"workspace_id" json:"WorkspaceID"`
	WorkspaceName string `toml:"workspace_name" json:"WorkspaceName"`
	DefaultSet    string `toml:"default_set" json:"DefaultSet"`
	Timezone      string `toml:"timezone" json:"Timezone"`
	Output        string `toml:"output" json:"Output"`
	TokenLabel    string `toml:"token_label" json:"TokenLabel"`
}

// File is config.toml. Keys it does not know stay when it is written.
type File struct {
	CurrentProfile string             `toml:"current_profile" json:"CurrentProfile"`
	Profiles       map[string]Profile `toml:"profiles" json:"Profiles"`

	path string
	tree map[string]any
}

// readFile answers an empty file with the error when the file is broken.
func readFile(path string) (*File, error) {
	file := &File{Profiles: map[string]Profile{}, path: path, tree: map[string]any{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return file, err
	}
	read := *file
	if err = toml.Unmarshal(data, &read); err == nil {
		err = toml.Unmarshal(data, &read.tree)
	}
	if err != nil {
		return file, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	return &read, nil
}

// Names lists the profiles in the order of the alphabet.
func (f *File) Names() []string { return slices.Sorted(maps.Keys(f.Profiles)) }

// Save writes the file with the profiles as they are now.
func (f *File) Save() error {
	known, _ := f.tree["profiles"].(map[string]any)
	profiles := make(map[string]any, len(f.Profiles))
	for name, profile := range f.Profiles {
		table, _ := known[name].(map[string]any)
		if table == nil {
			table = map[string]any{}
		}
		for key, value := range map[string]string{
			"instance": profile.Instance, "workspace_id": profile.WorkspaceID, "workspace_name": profile.WorkspaceName,
			"default_set": profile.DefaultSet, "timezone": profile.Timezone, "output": profile.Output, "token_label": profile.TokenLabel,
		} {
			if _, present := table[key]; present || value != "" {
				table[key] = value
			}
		}
		profiles[name] = table
	}
	f.tree["current_profile"], f.tree["profiles"] = f.CurrentProfile, profiles
	var data bytes.Buffer
	encoder := toml.NewEncoder(&data)
	encoder.Indent = ""
	if err := encoder.Encode(f.tree); err != nil {
		return err
	}
	return safefile.Write(f.path, data.Bytes())
}
