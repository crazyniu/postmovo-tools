// Package auth keeps the API key of each profile.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/zalando/go-keyring"

	"github.com/postmovo/postmovo/apps/cli/internal/safefile"
)

// ErrSignInNeeded says that no key is known for the profile.
var ErrSignInNeeded = errors.New("you are not signed in: run `postmovo auth login`, or set POSTMOVO_TOKEN to an API key")

const keyringEntry = "postmovo-cli"

// Store keeps one key per profile. Get answers "" for a profile without one.
type Store interface {
	Name() string
	Get(profile string) (string, error)
	Set(profile, token string) error
	Delete(profile string) error
}

type keyringStore struct{}

// KeysInKeyring keeps keys in the keyring of the system.
func KeysInKeyring() Store { return keyringStore{} }

func (keyringStore) Name() string { return "keyring" }

func keyringUser(profile string) string { return "profile:" + profile }

func (keyringStore) Get(profile string) (string, error) {
	token, err := keyring.Get(keyringEntry, keyringUser(profile))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the system keyring: %w", err)
	}
	return token, nil
}

func (keyringStore) Set(profile, token string) error {
	if err := keyring.Set(keyringEntry, keyringUser(profile), token); err != nil {
		return fmt.Errorf("write to the system keyring: %w", err)
	}
	return nil
}

func (keyringStore) Delete(profile string) error {
	if err := keyring.Delete(keyringEntry, keyringUser(profile)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("remove from the system keyring: %w", err)
	}
	return nil
}

type fileStore struct{ path string }

// KeysInFile keeps keys unencrypted in a file only its owner can read.
func KeysInFile(path string) Store { return fileStore{path} }

func (fileStore) Name() string { return "credentials.json" }

func (s fileStore) read() (map[string]string, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Profiles map[string]string `json:"profiles"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", s.path, err)
	}
	if file.Profiles == nil {
		file.Profiles = map[string]string{}
	}
	return file.Profiles, nil
}

func (s fileStore) write(profiles map[string]string) error {
	data, err := json.MarshalIndent(map[string]any{"profiles": profiles}, "", "  ")
	if err != nil {
		return err
	}
	return safefile.Write(s.path, append(data, '\n'))
}

func (s fileStore) Get(profile string) (string, error) {
	profiles, err := s.read()
	return profiles[profile], err
}

func (s fileStore) Set(profile, token string) error {
	profiles, err := s.read()
	if err != nil {
		return err
	}
	profiles[profile] = token
	return s.write(profiles)
}

func (s fileStore) Delete(profile string) error {
	profiles, err := s.read()
	if err != nil {
		return err
	}
	if _, known := profiles[profile]; !known {
		return nil
	}
	delete(profiles, profile)
	return s.write(profiles)
}

// Stores are the two places a key can lie in.
type Stores struct {
	Keyring, File Store
	// Insecure prefers the file even for a profile that has no key in it.
	Insecure bool
}

// InUse is the store the commands read for a profile.
func (s Stores) InUse(profile string) (Store, error) {
	if s.Insecure {
		return s.File, nil
	}
	token, err := s.File.Get(profile)
	if err != nil {
		return nil, err
	}
	if token != "" {
		return s.File, nil
	}
	return s.Keyring, nil
}

// Token reads the key of a profile from the store in use.
func (s Stores) Token(profile string) (string, Store, error) {
	store, err := s.InUse(profile)
	if err != nil {
		return "", nil, err
	}
	token, err := store.Get(profile)
	if err != nil {
		return "", store, err
	}
	if token == "" {
		return "", store, ErrSignInNeeded
	}
	return token, store, nil
}

// Forget removes a profile's key from both stores. A computer without a
// keyring has none there. That is a failure only when the key was expected
// there, because then nobody knows whether the profile is signed out.
func (s Stores) Forget(profile string) error {
	token, err := s.File.Get(profile)
	if err != nil {
		return err
	}
	if err := s.File.Delete(profile); err != nil {
		return err
	}
	if err := s.Keyring.Delete(profile); err != nil && token == "" && !s.Insecure {
		return err
	}
	return nil
}
