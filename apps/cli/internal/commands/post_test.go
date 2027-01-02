package commands

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	draftedThread = `{"id":"post-1","workspace_id":"ws-1","status":"draft","revision":4,"title":"My title","source_text":"One\n\nTwo\n\nThree","content_profile":"thread",
"segments":[
 {"id":"s1","body":"One","title":"T","settings":{"mentions":{"spans":[]},"reply":"x"},"media":[{"id":"m1","role":"attachment","alt_text":"","settings":{"fit":"cover"},"thumbnail_timestamp_ms":5},{"id":"card","role":"text_card"}]},
 {"id":"s2","body":"Two","settings":{"poll":{"options":["a"]}},"media":[]},
 {"id":"s3","body":"Three","settings":null,"media":[]}],
"renditions":[
 {"social_account_id":"acc-9","segments":[]},
 {"social_account_id":"acc-1","target_key":"general","profile":"thread","output_profile":"discord.thread","format_locked":true,"schedule_override":"2030-01-01T10:00:00Z","settings":{"tts":true},"segments":[
  {"publication_segment_id":"s1","body":"","body_override":"","title_override":null,"settings":{"embed":1},"source_overrides":[{"publication_segment_id":"s1","text":""}],"media_inherited":false,"media":[{"id":"m2","role":"attachment","alt_text":"B"}]},
  {"publication_segment_id":"s2","body":"Two\n1. a","media_inherited":true,"media":[]},
  {"publication_segment_id":"s3","body":"Drei","media_inherited":true,"media":[]}]}]}`
	twoAccounts = "videos,news"
)

func TestChangingTheChannelsKeepsWhatWasWrittenForThem(t *testing.T) {
	server := newCommandServer(t, map[string]string{"GET /publications/post-1": draftedThread, "PUT /publications/post-1": `{"id":"post-1"}`})
	server.mustRun(t, "post", "update", "post-1", "--accounts", twoAccounts)
	// s1: an empty text stays empty. s2: the server wrote the text of the poll,
	// so it is no override. s3: an older post has an override without a mark.
	server.mustHaveWritten(t, `PUT /publications/post-1 {"expected_revision":4,"renditions":[{"social_account_id":"acc-2"},`+
		`{"format_locked":true,"output_profile":"discord.thread","profile":"thread","schedule_override":"2030-01-01T10:00:00Z","segments":[`+
		`{"body_override":"","media":[{"alt_text":"B","media_id":"m2","role":"attachment"}],"media_inherited":false,"publication_segment_id":"s1","settings":{"embed":1},"source_overrides":[{"publication_segment_id":"s1","text":""}]},`+
		`{"media_inherited":true,"publication_segment_id":"s2"},`+
		`{"body_override":"Drei","media_inherited":true,"publication_segment_id":"s3"}],"settings":{"tts":true},"social_account_id":"acc-1","target_key":"general"}]}`)
}

func TestANewTimeOfThePostHoldsForTheChannelsNamedWithIt(t *testing.T) {
	post := `{"id":"post-1","workspace_id":"ws-1","revision":4,"renditions":[{"social_account_id":"acc-1","schedule_override":"2030-01-01T10:00:00Z","segments":[]}]}`
	server := newCommandServer(t, map[string]string{"GET /publications/post-1": post, "PUT /publications/post-1": `{"id":"post-1"}`})
	for _, at := range []string{"2030-02-01T10:00:00Z", "draft"} {
		server.mustRun(t, "post", "update", "post-1", "--accounts", "news", "--schedule", at)
		if body := fmt.Sprint(server.writes[len(server.writes)-1].body); strings.Contains(body, "schedule_override") {
			t.Errorf("--schedule %s keeps the old time of a channel: %s", at, body)
		}
	}
}

func TestChangingTheFilesKeepsTheOtherBlocks(t *testing.T) {
	server := newCommandServer(t, map[string]string{"GET /publications/post-1": draftedThread, "PUT /publications/post-1": `{"id":"post-1"}`, "GET /media": `{"media":[{"id":"m3"}]}`})
	server.mustRun(t, "post", "update", "post-1", "--media", "m3", "--media-alt", "C")
	server.mustRun(t, "post", "update", "post-1", "--media", "", "--content", "New")
	rest := `{"body":"Two","id":"s2","settings":{"poll":{"options":["a"]}}},{"body":"Three","id":"s3"}]`
	server.mustHaveWritten(t,
		`PUT /publications/post-1 {"expected_revision":4,"segments":[{"body":"One","id":"s1","media":[{"alt_text":"C","media_id":"m3"}],"settings":{"mentions":{"spans":[]},"reply":"x"},"title":"T"},`+rest+`}`,
		// The places of the mentions belong to the old text.
		`PUT /publications/post-1 {"expected_revision":4,"segments":[{"body":"New","id":"s1","settings":{"reply":"x"},"title":"T"},`+rest+`,"source_text":"New\n\nTwo\n\nThree"}`)
}

func TestATitleSomebodyWroteStays(t *testing.T) {
	server := newCommandServer(t, map[string]string{"PUT /publications/post-1": `{"id":"post-1"}`})
	for title, want := range map[string]any{"Old text": "New text", "Untitled post": "New text", "My title": nil} {
		server.routes["GET /publications/post-1"] = `{"id":"post-1","workspace_id":"ws-1","status":"draft","revision":4,"title":"` + title + `","source_text":"Old text\nand more"}`
		server.mustRun(t, "post", "update", "post-1", "--content", "New text\nand more")
		if got := server.writes[len(server.writes)-1].body["title"]; got != want {
			t.Errorf("title %q became %v, want %v", title, got, want)
		}
	}
}

func TestOnlyForceOverwritesTheChangeOfSomebodyElse(t *testing.T) {
	const save = "PUT /publications/post-1"
	server := newCommandServer(t, map[string]string{"GET /publications/post-1": `{"id":"post-1","workspace_id":"ws-1","revision":4}`, save: `{"id":"post-1"}`})
	saves := 0
	server.before = func(route string) {
		if route == save {
			saves++
			server.status[save] = map[bool]int{true: 409, false: 200}[saves%2 == 1]
			server.routes["GET /publications/post-1"] = `{"id":"post-1","workspace_id":"ws-1","revision":5}`
		}
	}
	if _, err := server.run(t, "post", "update", "post-1", "--title", "New"); err == nil || saves != 1 {
		t.Errorf("without --force: err = %v after %d requests", err, saves)
	}
	saves, server.writes, server.routes["GET /publications/post-1"] = 0, nil, `{"id":"post-1","workspace_id":"ws-1","revision":4}`
	server.mustRun(t, "post", "update", "post-1", "--title", "New", "--force")
	server.mustHaveWritten(t, save+` {"expected_revision":4,"title":"New"}`, save+` {"expected_revision":5,"title":"New"}`)
}

func TestAPostIsScheduledInTheStateItHasWithItsTime(t *testing.T) {
	server := newCommandServer(t, map[string]string{
		"GET /publications/post-1": `{"id":"post-1","workspace_id":"ws-1","revision":4}`, "PUT /publications/post-1": `{"id":"post-1","revision":5}`, "POST /publications/post-1/schedule": `{"message":"scheduled"}`,
	})
	server.mustRun(t, "post", "schedule", "post-1", "--at", "2030-01-01T10:00:00+0800")
	server.mustHaveWritten(t, `PUT /publications/post-1 {"expected_revision":4,"scheduled_at":"2030-01-01T10:00:00+08:00"}`, `POST /publications/post-1/schedule {"expected_revision":5}`)
}

// The chosen workspace is ws-1, and the key opens ws-2 as well.
func TestAPostIsPlannedInTheTimeZoneOfItsOwnWorkspace(t *testing.T) {
	server := newCommandServer(t, map[string]string{
		"GET /workspaces/ws-1/settings": `{"timezone":"Asia/Taipei"}`,
		"GET /workspaces/ws-2/settings": `{"timezone":"America/New_York"}`,
		"GET /publications/post-1":      `{"id":"post-1","workspace_id":"ws-2","revision":4,"status":"scheduled","renditions":[{"id":"var-1","social_account_id":"acc-1","status":"scheduled"}]}`,
		"PUT /publications/post-1":      `{"id":"post-1","revision":5}`, "POST /publications/post-1/schedule": `{"message":"scheduled"}`,
		"POST /publications/post-1/variants/var-1/reschedule": `{"id":"post-1","revision":5}`,
		"GET /posting-schedules/channel-free-slots":           `{"items":[{"social_account_id":"acc-1","at":"2030-01-01T09:00:00Z"}]}`,
		"POST /renditions/var-1/reply":                        `{"message":"reply queued"}`,
	})
	nine := "2030-01-31T09:00:00-05:00"
	server.mustRun(t, "post", "schedule", "post-1", "--at", "2030-01-31 09:00")
	server.mustRun(t, "post", "update", "post-1", "--schedule", "2030-01-31 09:00")
	server.mustRun(t, "post", "reschedule", "post-1", "news", "--at", "2030-01-31 09:00")
	server.mustHaveWritten(t, `PUT /publications/post-1 {"expected_revision":4,"scheduled_at":"`+nine+`"}`, `POST /publications/post-1/schedule {"expected_revision":5}`,
		`PUT /publications/post-1 {"expected_revision":4,"scheduled_at":"`+nine+`"}`,
		`POST /publications/post-1/variants/var-1/reschedule {"expected_revision":4,"other_variant_ids":[],"scheduled_at":"2030-01-31T14:00:00Z"}`)
	server.mustRun(t, "post", "schedule", "post-1", "--at", "next-slot")
	for _, read := range server.reads {
		if asked := read.query["workspace_id"]; asked != nil && asked[0] != "ws-2" {
			t.Errorf("%s was asked for %s", read.path, asked)
		}
	}

	// A variant ID does not say where the post is, so the server compares.
	server.writes = nil
	server.mustRun(t, "post", "reply", "var-1", "--body", "Hi", "--at", "2030-01-31 09:00")
	server.mustRun(t, "post", "reply", "var-1", "--body", "Hi")
	for i, want := range []any{"ws-1", nil} {
		if sent := server.writes[i].body["workspace_id"]; sent != want {
			t.Errorf("reply %d was sent for workspace %v, want %v", i+1, sent, want)
		}
	}
	server.mustHaveWritten(t, `POST /renditions/var-1/reply {"body":"Hi","run_at":"2030-01-31T09:00:00+08:00"}`, `POST /renditions/var-1/reply {"body":"Hi"}`)
}

func TestAScriptIsNotAskedHowATimeWasMeant(t *testing.T) {
	server := newCommandServer(t, map[string]string{"POST /publications": `{"id":"post-1"}`, "POST /publications/post-1/schedule": `{}`, "GET /publications/post-1": `{"id":"post-1"}`})
	pipeToStdin(t, "")
	_, messages, err := executeRoot(t, "--instance", server.URL, "--token", "op_test", "--workspace", "ws-1", "post", "create", "--content", "Hello", "--accounts", "news", "--schedule", "tomorrow 2pm")
	if err != nil || len(server.writes) == 0 || server.writes[0].body["scheduled_at"] == nil {
		t.Fatalf("err = %v, writes = %+v", err, server.writes)
	}
	mustContain(t, messages, "Time: ", " 14:00 UTC")
}

func TestADeletionWaitsForAYes(t *testing.T) {
	server := newCommandServer(t, map[string]string{"GET /publications/post-1": `{"id":"post-1","workspace_id":"ws-1","status":"draft","revision":4}`, "DELETE /publications/post-1": ""})
	pipeToStdin(t, "no\n")
	if out := server.mustRun(t, "post", "delete", "post-1"); !strings.Contains(out, "Canceled.") || len(server.writes) != 0 {
		t.Errorf("after a no: %s, writes %v", out, server.writes)
	}
	pipeToStdin(t, "")
	server.mustRefuse(t, "--yes", "post", "delete", "post-1")
	server.mustRefuse(t, "--yes", "--json", "post", "delete", "post-1")
	pipeToStdin(t, "Y\n")
	server.mustRun(t, "post", "delete", "post-1")
	if len(server.writes) != 1 || server.writes[0].query["expected_revision"][0] != "4" {
		t.Errorf("after a yes: %+v", server.writes)
	}
}

func TestEveryNetworkGetsTheTextsOfItsKind(t *testing.T) {
	server := newCommandServer(t, map[string]string{
		"GET /accounts":      `[{"id":"y","platform":"youtube","is_active":true},{"id":"t","platform":"tiktok","is_active":true},{"id":"p","platform":"peertube","is_active":true},{"id":"b","platform":"bluesky","is_active":true},{"id":"d","platform":"discord","is_active":true}]`,
		"POST /publications": `{"id":"post-1"}`,
	})
	server.mustRun(t, "post", "create", "--content-profile", "short_video", "--video-title", "Kites", "--caption", "Look up", "--video-description", "All about kites", "--accounts", "y,t,p")
	server.mustRun(t, "post", "create", "--content-profile", "link_share", "--content", "Read this", "--title", "Kites", "--description", "All about kites", "--url", "https://example.org", "--accounts", "b,d")
	film := `"body":"All about kites","description":"All about kites","profile":"short_video","settings":{"description":"All about kites",`
	server.mustHaveWritten(t,
		`POST /publications {"content_profile":"short_video","creation_preset":"short_video","intent":"short_video","metadata":{"created_from":"cli"},"renditions":[`+
			`{`+film+`"privacy":"private","title":"Kites"},"social_account_id":"y","title":"Kites"},`+
			`{"body":"Look up","profile":"short_video","settings":{"content_posting_method":"DIRECT_POST","privacy_level":"SELF_ONLY"},"social_account_id":"t","title":"Kites"},`+
			`{`+film+`"title":"Kites"},"social_account_id":"p","title":"Kites"}],"source_text":"All about kites","title":"Kites"}`,
		`POST /publications {"content_profile":"link_share","creation_preset":"post","intent":"post","metadata":{"created_from":"cli"},"renditions":[`+
			`{"body":"Read this","profile":"link_share","settings":{"link_description":"All about kites","link_title":"Kites","link_url":"https://example.org"},"social_account_id":"b","title":"Kites"},`+
			`{"body":"Read this","profile":"link_share","settings":{"url":"https://example.org"},"social_account_id":"d","title":"Kites"}],"source_text":"Read this","source_url":"https://example.org","title":"Kites"}`)
}

func TestATextLosesNothingButTheLastLineEnd(t *testing.T) {
	server := newCommandServer(t, map[string]string{"POST /publications": `{"id":"post-1"}`})
	pipeToStdin(t, "  Hello\r\n\r\n#kites \r\n\r\n")
	server.mustRun(t, "post", "create", "--file", "-")
	if text := server.writes[0].body["source_text"]; text != "  Hello\n\n#kites \n" {
		t.Errorf("text = %q", text)
	}
}

func TestWrongFilesAreFoundBeforeTheFirstIsSent(t *testing.T) {
	server := newCommandServer(t, map[string]string{"GET /media": `{"media":[]}`})
	photo := filepath.Join(t.TempDir(), "one, two.png")
	if err := os.WriteFile(photo, []byte("a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	create := []string{"post", "create", "--content", "Hello", "--media", photo}
	server.mustRefuse(t, "file gone.png not found", append(create, "--media", "gone.png")...)
	server.mustRefuse(t, `media "m9" is not`, append(create, "--media", "m9")...)
	server.mustRefuse(t, "is a folder", append(create, "--media", filepath.Dir(photo))...)
	server.mustRefuse(t, "more --media-alt than --media", append(create, "--media-alt", "A", "--media-alt", "B")...)
	inputs := mediaOfFlags([]string{photo, "m1, m2", "m3"}, []string{"A", "B", "C"})
	want := []mediaFile{{photo, "A", true}, {"m1", "", false}, {"m2", "", false}, {"m3", "C", false}}
	if !reflect.DeepEqual(inputs, want) {
		t.Errorf("files = %+v", inputs)
	}
}

func TestAThreadIsReadFromAFile(t *testing.T) {
	for _, test := range []struct {
		name, text string
		settings   map[string]string
		posts      []string
		reason     string
	}{
		{"settings", "---\n# where\naccounts: \"x, news\"\nschedule: next-slot\nother: 1\n---\nOne\n --- \nTwo\n", map[string]string{"accounts": "x, news", "schedule": "next-slot", "other": "1"}, []string{"One", "Two"}, ""},
		{"no settings", "One\n\nmore\n---\nTwo -- dashes\n----\n", nil, []string{"One\n\nmore", "Two -- dashes\n----"}, ""},
		{"a post between two lines", "---\nWe start here\n---\nTwo\n", nil, []string{"We start here", "Two"}, ""},
		{"a link is no setting", "---\nhttps://example.org\n---\nTwo\n", nil, []string{"https://example.org", "Two"}, ""},
		{"an empty post", "One\n---\n\n---\nThree\n", nil, nil, "post 2 of the thread is empty"},
		{"a broken setting", "---\naccounts: x\nschedule tomorrow\n---\nOne\n", nil, nil, "schedule tomorrow"},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings, posts, err := readThread(test.text)
			if test.reason != "" {
				if err == nil || !strings.Contains(err.Error(), test.reason) {
					t.Errorf("err = %v, want %q", err, test.reason)
				}
				return
			}
			if test.settings == nil && len(posts) > 0 && posts[0] == "" {
				posts = posts[1:]
			}
			if err != nil || !maps.Equal(settings, test.settings) || !reflect.DeepEqual(posts, test.posts) {
				t.Errorf("settings = %v, posts = %q, err = %v", settings, posts, err)
			}
		})
	}
}

func TestAThreadBecomesOnePostWithBlocks(t *testing.T) {
	server := newCommandServer(t, map[string]string{"POST /publications": `{"id":"post-1"}`})
	file := filepath.Join(t.TempDir(), "thread.md")
	write := func(text string) {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("---\r\naccounts: news\r\nrandom_delay: 5\r\n---\r\nOne\r\nmore\r\n---\r\nTwo\r\n")
	server.mustRun(t, "thread", "create", file, "--accounts", "videos")
	server.mustHaveWritten(t, `POST /publications {"content_profile":"thread","creation_preset":"thread","intent":"thread","random_delay_minutes":5,"segments":[{"body":"One\nmore","id":"segment-1"},{"body":"Two","id":"segment-2"}],"social_account_ids":["acc-2"],"source_text":"One\nmore\n\nTwo","title":"One"}`)
	write("---\nrandom_delay: soon\n---\nOne\n")
	server.mustRefuse(t, `random_delay cannot be "soon"`, "thread", "create", file)
}
