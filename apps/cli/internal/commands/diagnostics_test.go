package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestALogIsShownWithoutItsSecrets(t *testing.T) {
	for line, want := range map[string]string{
		`run --token abc123 now`:                           `run --token [redacted] now`,
		`Authorization: Bearer abc.def-1 sent`:             `Authorization: Bearer [redacted] sent`,
		`key op_1a2b_3c in use`:                            `key [redacted] in use`,
		`{"client_secret":"with a space","name":"x"}`:      `{"client_secret":[redacted],"name":"x"}`,
		`{"client_secret":"with a \"quote\" in it","n":1}`: `{"client_secret":[redacted],"n":1}`,
		`password='two words' user=me`:                     `password=[redacted] user=me`,
		`msg="{\"api_key\":\"abc def\",\"n\":1}"`:          `msg="{\"api_key\":[redacted],\"n\":1}"`,
		`POSTMOVO_ENCRYPTION_KEY=abc POSTMOVO_X_TOKEN=def`: `POSTMOVO_ENCRYPTION_KEY=[redacted] POSTMOVO_X_TOKEN=[redacted]`,
		`secret="never closed and long`:                    `secret=[redacted]`,
		`postgres://user:word@db.example/app`:              `postgres://[redacted]@db.example/app`,
		`post pub_1 published`:                             `post pub_1 published`,
	} {
		if got := redact(line); got != want {
			t.Errorf("%s\n = %s\nwant %s", line, got, want)
		}
	}
}

func TestDiagnosticsCollectWhatStillWorks(t *testing.T) {
	useOwnSettings(t)
	log := filepath.Join(t.TempDir(), "server.log")
	if err := os.WriteFile(log, []byte("first\n"+strings.Repeat("line\n", 98)+strings.Repeat("x", 200_000)+"\nlast token=abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Nobody answers at this address.
	out := mustRunRoot(t, "--instance", "http://127.0.0.1:1", "--token", "op_hidden", "--json", "instance", "diagnostics", "--logs-file", log)
	var found struct {
		Health, Ready string
		Token         bool
		Authenticated *bool
		Log           []string `json:"redacted_log_tail"`
		Errors        []string
	}
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		t.Fatal(err)
	}
	if found.Health != "error" || found.Ready != "error" || !found.Token || found.Authenticated == nil || *found.Authenticated || len(found.Errors) == 0 {
		t.Errorf("diagnostics = %+v", found)
	}
	if len(found.Log) != 100 || found.Log[0] != "line" || len(found.Log[98]) != 200_000 || found.Log[99] != "last token=[redacted]" {
		t.Errorf("%d lines, the last one %q", len(found.Log), found.Log[len(found.Log)-1])
	}
	if strings.Contains(out, "op_hidden") {
		t.Error("the key is shown")
	}
}

func TestDoctorFailsWithoutAKeyAndNeverShowsOne(t *testing.T) {
	useOwnSettings(t)
	out, err := runForOutput(t, "--json", "doctor")
	if err == nil || !strings.Contains(out, `"ready": false`) || !strings.Contains(err.Error(), "postmovo auth login") {
		t.Errorf("without a key: %v\n%s", err, out)
	}
	if out := mustRunRoot(t, "--token", "op_hidden", "--json", "doctor"); !strings.Contains(out, `"ready": true`) || strings.Contains(out, "op_hidden") {
		t.Errorf("with a key:\n%s", out)
	}
}
