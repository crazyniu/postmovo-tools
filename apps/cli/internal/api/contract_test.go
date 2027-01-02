package api_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/commands"
)

// The command line sends and reads types written by hand. This test runs every
// command against a server that knows nothing but the description of the API:
// it checks each request and answers with an example that has every field.

type schema struct {
	Ref        string            `json:"$ref"`
	Type       any               `json:"type"`
	Format     string            `json:"format"`
	Enum       []any             `json:"enum"`
	Properties map[string]schema `json:"properties"`
	Required   []string          `json:"required"`
	Items      *schema           `json:"items"`
	Additional json.RawMessage   `json:"additionalProperties"`
}

type operation struct {
	Parameters []struct {
		Name     string `json:"name"`
		In       string `json:"in"`
		Required bool   `json:"required"`
		Schema   schema `json:"schema"`
	} `json:"parameters"`
	Body struct {
		Content map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Content map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

type contract struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

func readContract(t *testing.T) *contract {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "openapi.json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("the description of the API is not beside this module")
	}
	if err != nil {
		t.Fatal(err)
	}
	var found contract
	if err := json.Unmarshal(data, &found); err != nil {
		t.Fatal(err)
	}
	return &found
}

func (c *contract) resolve(s schema) schema {
	if s.Ref != "" {
		return c.Components.Schemas[s.Ref[strings.LastIndex(s.Ref, "/")+1:]]
	}
	return s
}

func (s schema) is(kind string) bool {
	if list, several := s.Type.([]any); several {
		return slices.Contains(list, any(kind))
	}
	return s.Type == kind
}

// find gives the operation of a request. A fixed part of a path goes before a
// part that stands for an ID.
func (c *contract) find(method, path string) (*operation, string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	best, fixed := "", -1
	for candidate, methods := range c.Paths {
		pattern := strings.Split(strings.Trim(candidate, "/"), "/")
		if methods[strings.ToLower(method)] == nil || len(pattern) != len(parts) {
			continue
		}
		same := 0
		for i, part := range pattern {
			if part == parts[i] {
				same++
			} else if !strings.HasPrefix(part, "{") {
				same = -1
				break
			}
		}
		if same > fixed {
			best, fixed = candidate, same
		}
	}
	if fixed < 0 {
		return nil, "", false
	}
	found := &operation{}
	return found, best, json.Unmarshal(c.Paths[best][strings.ToLower(method)], found) == nil
}

func (o *operation) answer() (schema, bool) {
	for status, response := range o.Responses {
		if strings.HasPrefix(status, "2") {
			for _, content := range response.Content {
				return content.Schema, true
			}
		}
	}
	return schema{}, false
}

// deepest ends the example of a schema that contains itself.
const deepest = 20

// example has every field of a schema. All IDs are the same, so that commands
// find what they look for.
func (c *contract) example(name string, s schema, depth int) any {
	s = c.resolve(s)
	switch {
	case len(s.Enum) > 0:
		return s.Enum[0]
	case s.is("array"):
		if depth > deepest {
			return []any{}
		}
		return []any{c.example(name, *s.Items, depth+1)}
	case s.is("object"):
		object := map[string]any{}
		for field, value := range s.Properties {
			if depth < deepest {
				object[field] = c.example(field, value, depth+1)
			}
		}
		return object
	case s.is("integer"), s.is("number"):
		return 1
	case strings.HasSuffix(name, "error"):
		return ""
	case s.is("boolean"):
		return true
	case name == "id" || strings.HasSuffix(name, "_id"):
		return "id-1"
	case s.Format == "date-time" || strings.HasSuffix(name, "_at") || name == "at":
		return "2030-01-01T10:00:00Z"
	default:
		return "text"
	}
}

// check compares what was sent with a schema.
func (c *contract) check(at string, s schema, value any) []string {
	s = c.resolve(s)
	switch value := value.(type) {
	case nil:
		if !s.is("null") && s.Type != nil {
			return []string{at + " must not be null"}
		}
	case map[string]any:
		if s.Type != nil && !s.is("object") {
			return []string{at + " is an object"}
		}
		var problems []string
		for _, field := range s.Required {
			if _, present := value[field]; !present {
				problems = append(problems, at+"."+field+" is missing")
			}
		}
		for field, inner := range value {
			known, present := s.Properties[field]
			if present {
				problems = append(problems, c.check(at+"."+field, known, inner)...)
			} else if string(s.Additional) == "false" {
				problems = append(problems, at+"."+field+" is unknown")
			}
		}
		return problems
	case []any:
		if !s.is("array") {
			return []string{at + " is a list"}
		}
		var problems []string
		for _, item := range value {
			problems = append(problems, c.check(at+"[]", *s.Items, item)...)
		}
		return problems
	case string:
		if s.Type != nil && !s.is("string") {
			return []string{fmt.Sprintf("%s is the text %q", at, value)}
		}
	case bool:
		if s.Type != nil && !s.is("boolean") {
			return []string{at + " is a yes or no"}
		}
	case float64:
		if s.Type != nil && !s.is("integer") && !s.is("number") {
			return []string{at + " is a number"}
		}
	}
	if len(s.Enum) > 0 && !slices.Contains(s.Enum, value) {
		return []string{fmt.Sprintf("%s is %v, not one of %v", at, value, s.Enum)}
	}
	return nil
}

// readFields notes for every field that a type reads whether this answer has
// it. One type may serve several answers, so a field counts as wrong only when
// none of them has it.
func (c *contract) readFields(view reflect.Type, s schema, found map[string]bool) {
	s = c.resolve(s)
	for view.Kind() == reflect.Pointer {
		view = view.Elem()
	}
	switch view.Kind() {
	case reflect.Slice:
		if s.Items != nil {
			c.readFields(view.Elem(), *s.Items, found)
		}
	case reflect.Struct:
		if strings.HasPrefix(view.Name(), "Item[") {
			c.readFields(view.Field(0).Type, s, found)
			return
		}
		for _, field := range reflect.VisibleFields(view) {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			known, present := s.Properties[name]
			found[view.String()+" "+name] = found[view.String()+" "+name] || present
			if present {
				c.readFields(field.Type, known, found)
			}
		}
	}
}

func TestEveryCommandKeepsTheContractOfTheAPI(t *testing.T) {
	spec := readContract(t)
	folder := t.TempDir()
	file := func(name, text string) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	answers := map[string]string{
		"POST /cli/auth/poll":      `{"status":"approved","token":"op_right"}`,
		"POST /cli/auth/start":     `{"device_code":"d","user_code":"U","verification_url":"","interval":1,"expires_in":60}`,
		"GET /health":              `{"status":"ok"}`,
		"GET /ready":               `{"status":"ready","database":"ok"}`,
		"POST /webhooks/{id}/test": `{"id":"id-1","status":"delivered","response_status":200}`,
	}
	current := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		request := r.Method + " " + path
		if strings.HasPrefix(path, "/upload/") {
			return
		}
		found, pattern, known := spec.find(r.Method, path)
		if !known {
			t.Errorf("%s: %s is no request of the API", current, request)
			http.NotFound(w, r)
			return
		}
		declared := map[string]bool{}
		for _, parameter := range found.Parameters {
			if parameter.In != "query" {
				continue
			}
			declared[parameter.Name] = true
			value := r.URL.Query().Get(parameter.Name)
			if value == "" && parameter.Required {
				t.Errorf("%s: %s lacks the query %s", current, request, parameter.Name)
			}
			if value != "" && len(parameter.Schema.Enum) > 0 && !slices.Contains(parameter.Schema.Enum, any(value)) {
				t.Errorf("%s: %s has the query %s=%s, not one of %v", current, request, parameter.Name, value, parameter.Schema.Enum)
			}
		}
		for name := range r.URL.Query() {
			if !declared[name] {
				t.Errorf("%s: %s has the unknown query %s", current, request, name)
			}
		}
		data, _ := io.ReadAll(r.Body)
		body := found.Body.Content["application/json"].Schema
		switch {
		case len(data) == 0 && len(found.Body.Content) > 0:
			t.Errorf("%s: %s lacks its body", current, request)
		case len(data) > 0 && len(found.Body.Content) == 0:
			t.Errorf("%s: %s takes no body and got %s", current, request, data)
		case len(data) > 0:
			var sent any
			if err := json.Unmarshal(data, &sent); err != nil {
				t.Errorf("%s: %s: %v", current, request, err)
			}
			for _, problem := range spec.check("body", body, sent) {
				t.Errorf("%s: %s: %s", current, request, problem)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if answer, fixed := answers[r.Method+" "+pattern]; fixed {
			_, _ = io.WriteString(w, answer)
			return
		}
		answer, present := found.answer()
		if !present {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		example := spec.example("", answer, 0)
		if page, isObject := example.(map[string]any); isObject && r.URL.Query().Get("cursor") != "" {
			delete(page, "next_cursor")
		}
		_ = json.NewEncoder(w).Encode(example)
	}))
	defer server.Close()
	answers["POST /media/upload-session"] = `{"media_id":"id-1","complete_url":"` + server.URL + `/api/v1/media/upload-session/id-1/complete","upload":{"mode":"single","method":"PUT","url":"` + server.URL + `/upload/id-1"}}`
	answers["GET /accounts"] = `[{"id":"id-1","slug":"news","platform":"tiktok","is_active":true},{"id":"id-2","slug":"films","platform":"youtube","is_active":true}]`

	fields := map[string]bool{}
	api.ObserveViews(t, func(method, path string, view any) {
		path, _, _ = strings.Cut(strings.TrimPrefix(path, "/api/v1"), "?")
		found, _, known := spec.find(method, path)
		if !known || view == nil {
			return
		}
		answer, present := found.answer()
		if !present {
			return
		}
		spec.readFields(reflect.TypeOf(view), answer, fields)
	})

	keyring.MockInit()
	t.Setenv("POSTMOVO_CONFIG_DIR", folder)
	photo := file("photo.png", "a picture")
	csvFile := file("posts.csv", "text,title,accounts,schedule,media,alt_text,tags\nHello,Title,news,2030-01-01T10:00:00Z,"+photo+",A kite,id-1\nTwo,,news,queue,,,\n")
	blocks := file("blocks.json", `[{"id":"one","body":"One","title":"T","description":"D","url":"https://example.org","settings":{},"media":[{"media_id":"id-1","role":"attachment","alt_text":"A","settings":{},"thumbnail_timestamp_ms":1}]},{"body":"Two"}]`)
	versions := file("versions.json", `[{"social_account_id":"id-1","target_key":"k","profile":"p","output_profile":"o","format_locked":true,"delivery_mode":"automatic","schedule_override":"2030-01-01T10:00:00Z","title":"T","body":"B","description":"D","settings":{},"media":[],"segments":[{"publication_segment_id":"id-1","body_override":"B","title_override":"T","description_override":"D","url_override":"U","settings":{},"source_overrides":[],"media_inherited":false,"media":[]}]}]`)
	links := file("links.json", `[{"destination":"https://example.org","title":"T","campaign":"C","tags":["a"],"targets":[{"url":"https://example.org","weight":1}]}]`)
	thread := file("thread.md", "---\naccounts: news\n---\nOne\n---\nTwo\n")
	settings := file("settings.json", `{"fit":"contain"}`)
	text := file("text.txt", "Hello\n")
	const at = "2030-01-01T10:00:00Z"

	runs := map[string][][]string{
		"account connect":       {{"--platforms", "tiktok"}},
		"account connection":    {{"id-1"}},
		"account create-option": {{"news", "pinterest_boards", "Name", "--description", "D", "--secret"}},
		"account disconnect":    {{"news"}},
		"account list":          {{"--platform", "x"}},
		"account mentions":      {{"news", "--query", "ab"}},
		"account options":       {{"news", "pinterest_boards", "--search", "a", "--context", "b", "--region", "US", "--language", "en", "--limit", "5", "--cursor", "c"}},
		"account rename":        {{"news", "--slug", "other"}},
		"account settings":      {{"news"}},
		"analytics audience":    {{"news"}},
		"analytics export":      {{"--output", filepath.Join(folder, "numbers.csv"), "--accounts", "news"}},
		"analytics overview":    {{"--accounts", "news", "--tags", "id-1", "--days", "7", "--sort", "views", "--limit", "5", "--cursor", "c"}},
		"analytics post":        {{"id-1"}},
		"analytics refresh":     {{}, {"id-1"}},
		"analytics replies":     {{"--days", "7"}},
		"api":                   {{"GET", "/workspaces"}},
		"approval list":         {{}, {"--post", "id-1"}},
		"approval request":      {{"id-1", "--reviewer", "id-1", "--note", "Please"}},
		"auth logout":           {{}},
		"auth status":           {{}},
		"auth token create":     {{"Name"}, {"Name", "--all-workspaces", "--expires-in-days", "never"}},
		"auth token list":       {{}},
		"auth token revoke":     {{"id-1"}},
		"completion":            {{"bash"}},
		"discord event create":  {{"news", "Party", "--start", at, "--end", at, "--location", "Hall", "--description", "D"}},
		"discord event delete":  {{"news", "id-1"}},
		"discord event update":  {{"news", "id-1", "--name", "Other"}},
		"discord events":        {{"news"}},
		"discord role add":      {{"news", "member", "role"}},
		"discord role remove":   {{"news", "member", "role"}},
		"discord roles":         {{"news"}},
		"doctor":                {{}},
		"feed add":              {{"https://example.org/feed"}},
		"feed items":            {{"--offset", "1"}, {"id-1"}},
		"feed list":             {{}},
		"feed refresh":          {{"id-1"}},
		"feed delete":           {{"id-1"}},
		"automation list":       {{}},
		"automation save":       {{"--account-id", "id-1", "--kind", "comment_words", "--words", "link,price", "--message", "Hi", "--private-message", "Hi"}, {"--id", "id-1", "--account-id", "id-1", "--kind", "post_likes", "--likes", "5", "--repost", "--off"}, {"--account-id", "id-1", "--kind", "new_video", "--to", "id-2,id-3", "--draft"}},
		"automation delete":     {{"id-1"}},
		"inbox act":             {{"id-1", "--operation-id", "op", "--message", "Hi"}},
		"inbox get":             {{"id-1"}},
		"inbox list":            {{"--kind", "comment", "--account-id", "id-1", "--platform", "x", "--post-id", "id-1", "--archived", "--unread", "--cursor", "c"}, {"--all"}},
		"inbox mark-read":       {{"--kind", "comment", "--account-id", "id-1", "--platform", "x", "--post-id", "id-1", "--archived"}},
		"inbox refresh":         {{}},
		"inbox note":            {{"id-1", "Likes blue"}},
		"inbox state":           {{"id-1", "--read", "--archived=false"}},
		"instance diagnostics":  {{"--provider", "tiktok"}},
		"instance health":       {{}},
		"instance list":         {{}},
		"jobs list":             {{"--status", "failed", "--limit", "5", "--offset", "1"}, {"--all"}},
		"link create":           {{"https://example.org", "--title", "T", "--campaign", "C", "--tag", "a,b", "--expires-at", at, "--next-destination", "https://example.org/2", "--switch-at", at, "--target", "1=https://example.org"}, {"--file", links}},
		"link list":             {{"--search", "a", "--offset", "1"}, {"--all"}},
		"link qr":               {{"id-1", "--format", "svg"}},
		"link report":           {{"--link-id", "id-1", "--days", "90"}, {"--post-id", "id-1"}},
		"link update":           {{"id-1", "--destination", "https://example.org", "--status", "paused", "--tag", ""}},
		"media delete":          {{"id-1"}},
		"media list":            {{"--limit", "5", "--search", "a", "--unused", "--trash"}, {"--all"}},
		"media prepare-image":   {{"id-1", "--account", "news", "--output-profile", "tiktok.photo", "--settings-file", settings, "--alt", "A"}},
		"media restore":         {{"id-1"}},
		"media storage":         {{}},
		"media update":          {{"id-1", "--alt", "A"}},
		"media upload":          {{photo, "--alt", "A"}},
		"media usage":           {{"id-1"}},
		"post cancel":           {{"id-1"}},
		"post comments":         {{"id-1"}},
		"post create":           {{"--content", "Hi", "--accounts", "news", "--schedule", at, "--random-delay", "5", "--media", photo, "--media-alt", "A"}, {"--content-profile", "short_video", "--caption", "C", "--video-title", "T", "--url", "https://example.org", "--accounts", "news,films", "--media", "id-1", "--media-alt", "A", "--schedule", "next-slot"}, {"--segments-file", blocks, "--accounts", "news"}},
		"post delete":           {{"id-1", "--confirm"}},
		"post delete-comment":   {{"id-1", "--confirm"}},
		"post delete-variant":   {{"id-1", "news", "--confirm"}},
		"post edit-published":   {{"id-1", "news", "--content", "New"}, {"id-1", "news", "--file", text, "--title", "T", "--part", "2", "--target-key", "k"}},
		"post events":           {{"id-1", "--limit", "5"}},
		"post hide-comment":     {{"id-1"}},
		"post import":           {{csvFile}},
		"post list":             {{"--status", "draft", "--content-profile", "thread", "--search", "a", "--platform", "x", "--from", "2030-01-01", "--before", at, "--limit", "5", "--offset", "1"}, {"--all"}},
		"post pin":              {{"id-1", "news"}},
		"post publish-now":      {{"id-1"}},
		"post queue":            {{"id-1"}},
		"post reply":            {{"id-1", "--body", "Hi", "--parent-id", "p", "--at", at}},
		"post reply-comment":    {{"id-1", "--file", text}},
		"post reschedule":       {{"id-1", "news", "--at", at}},
		"post retry":            {{"id-1", "news"}},
		"post schedule":         {{"id-1", "--at", at}, {"id-1", "--at", "next-slot"}},
		"post unpin":            {{"id-1", "news"}},
		"post unpublish":        {{"id-1", "news"}, {"id-1", "news", "--target-key", "k"}},
		"post update":           {{"id-1", "--content", "New", "--title", "T", "--content-profile", "thread", "--url", "https://example.org", "--schedule", at, "--accounts", "news,films", "--random-delay", "5", "--media", "id-1"}, {"id-1", "--segments-file", blocks, "--schedule", "draft"}, {"id-1", "--accounts", "", "--media", ""}},
		"post validate":         {{"id-1"}},
		"post variants":         {{"id-1", "--file", versions}},
		"post view":             {{"id-1"}},
		"post wait":             {{"id-1"}},
		"provider capabilities": {{}},
		"provider list":         {{}},
		"provider readiness":    {{}},
		"queue pause":           {{"news"}},
		"queue resume":          {{"news"}},
		"queue status":          {{}},
		"saved-reply create":    {{"--title", "T", "--content", "C"}},
		"saved-reply delete":    {{"id-1"}},
		"saved-reply list":      {{}},
		"saved-reply update":    {{"id-1", "--title", "T"}},
		"schedule create":       {{"--day", "1", "--hour", "9", "--label", "L", "--account", "news"}},
		"schedule delete":       {{"id-1"}},
		"schedule goal":         {{}, {"news", "--per-week", "3"}},
		"schedule list":         {{"--account", "news"}},
		"schedule next":         {{"--account", "news"}},
		"schedule suggest":      {{}},
		"schedule update":       {{"id-1", "--day", "1", "--hour", "9", "--minute", "5", "--label", "L", "--inactive"}},
		"snippet create":        {{"--title", "T", "--content", "C", "--in-new-posts"}},
		"snippet delete":        {{"id-1"}},
		"snippet list":          {{}},
		"snippet update":        {{"id-1", "--title", "T"}},
		"tag create":            {{"Name", "--color", "blue"}},
		"tag delete":            {{"id-1"}},
		"tag list":              {{}},
		"tag set":               {{"id-1", "--post-id", "id-1"}},
		"tag update":            {{"id-1", "--name", "Other"}},
		"template create":       {{"--title", "T", "--content", "C"}},
		"template delete":       {{"id-1"}},
		"template list":         {{}},
		"template update":       {{"id-1", "--title", "T"}},
		"template view":         {{"id-1"}},
		"thread create":         {{thread}},
		"usage":                 {{}},
		"version":               {{}},
		"webhook create":        {{"https://example.org/hook", "--name", "N", "--events", "text"}},
		"webhook delete":        {{"id-1"}},
		"webhook deliveries":    {{"--webhook-id", "id-1"}},
		"webhook list":          {{}},
		"webhook new-secret":    {{"id-1"}},
		"webhook resend":        {{"id-1"}},
		"webhook test":          {{"id-1"}},
		"webhook update":        {{"id-1", "--name", "N", "--url", "https://example.org", "--events", "text", "--enable"}},
		"workspace create":      {{"Name"}},
		"workspace list":        {{}},
		"workspace use":         {{"id-1"}},
	}
	// They ask no server that speaks this API, or have tests of their own.
	elsewhere := []string{"api list", "auth login", "instance add", "instance remove", "instance use"}
	seen := map[string]bool{}
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		name := strings.TrimPrefix(cmd.CommandPath(), "postmovo ")
		for _, below := range cmd.Commands() {
			walk(below)
		}
		if cmd.HasSubCommands() && cmd.Args == nil {
			return
		}
		seen[name] = true
		if _, listed := runs[name]; !listed && !slices.Contains(elsewhere, name) {
			t.Errorf("%s is not tried: add it to the list", name)
		}
	}
	walk(commands.Root("test"))
	for name, variants := range runs {
		if !seen[name] {
			t.Errorf("%s is no command any more", name)
		}
		for _, args := range variants {
			current = strings.TrimSpace(name + " " + strings.Join(args, " "))
			root := commands.Root("test")
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs(append(append([]string{"--instance", server.URL, "--token", "op_right", "--workspace", "id-1", "--yes", "--json"}, strings.Fields(name)...), args...))
			if err := root.ExecuteContext(t.Context()); err != nil {
				t.Errorf("%s: %v", current, err)
			}
		}
	}
	for field, present := range fields {
		if !present {
			t.Errorf("no answer has this field: %s", field)
		}
	}
}
