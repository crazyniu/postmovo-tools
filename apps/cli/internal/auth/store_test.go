package auth

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func bothStores(t *testing.T) (Stores, string) {
	t.Helper()
	keyring.MockInit()
	path := filepath.Join(t.TempDir(), "credentials.json")
	return Stores{Keyring: KeysInKeyring(), File: KeysInFile(path)}, path
}

func TestTheFileIsReadOnlyWhenItHasTheKey(t *testing.T) {
	stores, path := bothStores(t)
	if err := os.WriteFile(path, []byte(`{"profiles":{"work":"op_file","home":""}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"work", "home"} {
		if err := stores.Keyring.Set(profile, "op_keyring"); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		profile     string
		insecure    bool
		token, name string
	}{{"work", false, "op_file", "credentials.json"}, {"home", false, "op_keyring", "keyring"}, {"home", true, "", "credentials.json"}} {
		stores.Insecure = test.insecure
		token, store, err := stores.Token(test.profile)
		if token != test.token || store.Name() != test.name || (token == "") != errors.Is(err, ErrSignInNeeded) {
			t.Errorf("%+v: %q from %s, %v", test, token, store.Name(), err)
		}
	}
}

func TestKeysInAFileAreForTheirOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has other rights")
	}
	stores, path := bothStores(t)
	if err := os.WriteFile(path, []byte(`{"profiles":{"home":"op_home"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stores.File.Set("work", "op_work"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("rights = %v, %v", info.Mode().Perm(), err)
	}
	if token, _ := stores.File.Get("home"); token != "op_home" {
		t.Errorf("the key of the other profile = %q", token)
	}
}

func TestSigningOutWorksWithoutAKeyring(t *testing.T) {
	stores, _ := bothStores(t)
	if err := stores.File.Set("work", "op_work"); err != nil {
		t.Fatal(err)
	}
	keyring.MockInitWithError(errors.New("no keyring here"))
	t.Cleanup(keyring.MockInit)
	if err := stores.Forget("work"); err != nil {
		t.Fatal(err)
	}
	if token, _ := stores.File.Get("work"); token != "" {
		t.Errorf("the key stays: %q", token)
	}
	// The key is expected in the keyring now, and nobody knows whether it is gone.
	if err := stores.Forget("home"); err == nil {
		t.Error("a key that may still be there was reported as removed")
	}
}
