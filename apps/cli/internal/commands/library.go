package commands

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

// workspaceItemPath reads and writes one item that belongs to a workspace.
func workspaceItemPath(collection, id string) string {
	return "/" + collection + "/" + url.PathEscape(id)
}

// workspaceDeleteCommand deletes one item whose address needs the workspace.
func workspaceDeleteCommand(use, short, noun, collection string, resolve func(*cobra.Command, *api.Client, string, string) (string, error)) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			id := args[0]
			if resolve != nil {
				if id, err = resolve(cmd, client, workspaceID, id); err != nil {
					return err
				}
			}
			if err := askYes(cfg, fmt.Sprintf("Delete %s %s?", noun, args[0])); err != nil {
				return err
			}
			path := "/api/v1" + workspaceItemPath(collection, id) + "?" + url.Values{"workspace_id": {workspaceID}}.Encode()
			if err := client.Remove(cmd.Context(), path, nil); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": id, "status": "deleted"}, "Deleted %s %s.", noun, args[0])
		},
	}
}

type contentTag struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	PostCount int    `json:"post_count"`
}

type tagList struct {
	Tags []contentTag `json:"tags"`
}

func tagCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "tag", Short: "Manage tags and put them on posts"}
	cmd.AddCommand(tagListCommand(), tagSaveCommand(false), tagSaveCommand(true),
		workspaceDeleteCommand("delete <tag>", "Delete a tag and take it off every post", "tag", "tags", resolveTag), tagSetCommand())
	return cmd
}

func tagListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List tags", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, list, err := api.Call[tagList](cmd.Context(), client, http.MethodGet, "/tags", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			rows := make([][]string, len(list.Tags))
			for i, tag := range list.Tags {
				rows[i] = []string{tag.ID, tag.Name, tag.Color, strconv.Itoa(tag.PostCount)}
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "NAME", "COLOR", "POSTS"}, rows)
		},
	}
}

func tagSaveCommand(update bool) *cobra.Command {
	var name, color string
	cmd := &cobra.Command{Use: "create <name>", Short: "Create a tag", Args: cobra.ExactArgs(1)}
	if update {
		cmd.Use, cmd.Short = "update <tag>", "Rename or recolor a tag"
		cmd.Flags().StringVar(&name, "name", "", "new name")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cfg, client, workspaceID, err := signedInWorkspace(cmd)
		if err != nil {
			return err
		}
		method, path, tag := http.MethodPost, "/tags", contentTag{Name: args[0], Color: "blue"}
		if update {
			if !someFlagSet(cmd, "name", "color") {
				return fmt.Errorf("pass --name or --color")
			}
			current, err := findTag(cmd, client, workspaceID, args[0])
			if err != nil {
				return err
			}
			method, path, tag = http.MethodPatch, workspaceItemPath("tags", current.ID), *current
			if cmd.Flags().Changed("name") {
				tag.Name = name
			}
		}
		if color != "" {
			tag.Color = color
		}
		raw, saved, err := api.Call[contentTag](cmd.Context(), client, method, path, nil, map[string]string{"workspace_id": workspaceID, "name": tag.Name, "color": tag.Color})
		if err != nil {
			return err
		}
		return writerOf(cfg).ResultRows(raw, []string{"ID", "NAME", "COLOR"}, [][]string{{saved.ID, saved.Name, saved.Color}})
	}
	cmd.Flags().StringVar(&color, "color", "", "blue, green, pink, amber, violet, teal, red or gray")
	return cmd
}

func tagSetCommand() *cobra.Command {
	var postID string
	cmd := &cobra.Command{
		Use: "set [tag...]", Short: "Set every tag a post carries",
		Long: "Set every tag a post carries, by name or ID. Tags you leave out come off. Without any tag, all of them come off.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			tagIDs, err := resolveTags(cmd, client, workspaceID, args)
			if err != nil {
				return err
			}
			if err := setPostTags(cmd, client, workspaceID, postID, tagIDs); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]any{"id": postID, "tag_ids": tagIDs}, "%s carries %d tag(s) now.", postID, len(tagIDs))
		},
	}
	cmd.Flags().StringVar(&postID, "post-id", "", "post to tag")
	_ = cmd.MarkFlagRequired("post-id")
	return cmd
}

func setPostTags(cmd *cobra.Command, client *api.Client, workspaceID, postID string, tagIDs []string) error {
	_, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodPut, workspaceItemPath("tags/publications", postID), nil, map[string]any{"workspace_id": workspaceID, "tag_ids": tagIDs})
	return err
}

func listTags(cmd *cobra.Command, client *api.Client, workspaceID string) ([]contentTag, error) {
	_, list, err := api.Call[tagList](cmd.Context(), client, http.MethodGet, "/tags", url.Values{"workspace_id": {workspaceID}}, nil)
	if err != nil {
		return nil, err
	}
	return list.Tags, nil
}

func matchTag(tags []contentTag, selector string) (*contentTag, error) {
	i := slices.IndexFunc(tags, func(tag contentTag) bool { return tag.ID == selector })
	if i < 0 {
		i = slices.IndexFunc(tags, func(tag contentTag) bool { return strings.EqualFold(tag.Name, selector) })
	}
	if i < 0 {
		return nil, fmt.Errorf("tag %q not found; see `postmovo tag list`", selector)
	}
	return &tags[i], nil
}

func findTag(cmd *cobra.Command, client *api.Client, workspaceID, selector string) (*contentTag, error) {
	tags, err := listTags(cmd, client, workspaceID)
	if err != nil {
		return nil, err
	}
	return matchTag(tags, selector)
}

func resolveTag(cmd *cobra.Command, client *api.Client, workspaceID, selector string) (string, error) {
	tag, err := findTag(cmd, client, workspaceID, selector)
	if err != nil {
		return "", err
	}
	return tag.ID, nil
}

func resolveTags(cmd *cobra.Command, client *api.Client, workspaceID string, selectors []string) ([]string, error) {
	if len(selectors) == 0 {
		return []string{}, nil
	}
	tags, err := listTags(cmd, client, workspaceID)
	if err != nil {
		return nil, err
	}
	return matchTags(tags, selectors)
}

// matchTags finds the tags with these names or IDs. One that is named twice
// counts once.
func matchTags(tags []contentTag, selectors []string) ([]string, error) {
	ids := []string{}
	for _, selector := range selectors {
		tag, err := matchTag(tags, selector)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, tag.ID) {
			ids = append(ids, tag.ID)
		}
	}
	return ids, nil
}

type postTemplate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type templateList struct {
	Templates []postTemplate `json:"templates"`
}

func templateCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "template", Short: "Manage saved post templates"}
	cmd.AddCommand(templateListCommand(), templateViewCommand(), templateSaveCommand(false), templateSaveCommand(true),
		workspaceDeleteCommand("delete <template-id>", "Delete a template; posts made from it stay", "template", "post-templates", nil))
	return cmd
}

func templateListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List templates", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, list, err := api.Call[templateList](cmd.Context(), client, http.MethodGet, "/post-templates", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			rows := make([][]string, len(list.Templates))
			for i, template := range list.Templates {
				rows[i] = []string{template.ID, template.Title, shortText(template.Body, 60)}
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "TITLE", "TEXT"}, rows)
		},
	}
}

func findTemplate(cmd *cobra.Command, client *api.Client, workspaceID, id string) (*postTemplate, error) {
	_, list, err := api.Call[templateList](cmd.Context(), client, http.MethodGet, "/post-templates", url.Values{"workspace_id": {workspaceID}}, nil)
	if err != nil {
		return nil, err
	}
	for i := range list.Templates {
		if list.Templates[i].ID == id {
			return &list.Templates[i], nil
		}
	}
	return nil, fmt.Errorf("template %s not found", id)
}

func templateViewCommand() *cobra.Command {
	return &cobra.Command{
		Use: "view <template-id>", Short: "Print a template's text", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			template, err := findTemplate(cmd, client, workspaceID, args[0])
			if err != nil {
				return err
			}
			return writerOf(cfg).Done(template, "%s", template.Body)
		},
	}
}

func templateSaveCommand(update bool) *cobra.Command {
	var title, content, file string
	cmd := &cobra.Command{Use: "create", Short: "Save a template", Args: cobra.NoArgs}
	if update {
		cmd.Use, cmd.Short, cmd.Args = "update <template-id>", "Change a template", cobra.ExactArgs(1)
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if update && !someFlagSet(cmd, "title", "content", "file") {
			return fmt.Errorf("pass --title, --content or --file")
		}
		body, err := textOfFlags(cmd, content, file)
		if err != nil {
			return err
		}
		cfg, client, workspaceID, err := signedInWorkspace(cmd)
		if err != nil {
			return err
		}
		method, path, template := http.MethodPost, "/post-templates", postTemplate{}
		if update {
			current, err := findTemplate(cmd, client, workspaceID, args[0])
			if err != nil {
				return err
			}
			method, path, template = http.MethodPatch, workspaceItemPath("post-templates", current.ID), *current
		}
		if cmd.Flags().Changed("title") {
			template.Title = title
		}
		if someFlagSet(cmd, "content", "file") {
			template.Body = body
		}
		if strings.TrimSpace(template.Title) == "" || strings.TrimSpace(template.Body) == "" {
			return fmt.Errorf("--title and --content or --file are required")
		}
		raw, saved, err := api.Call[postTemplate](cmd.Context(), client, method, path, nil, map[string]string{"workspace_id": workspaceID, "title": template.Title, "body": template.Body})
		if err != nil {
			return err
		}
		return writerOf(cfg).Done(raw, "%s\t%s", saved.ID, saved.Title)
	}
	cmd.Flags().StringVar(&title, "title", "", "template name")
	cmd.Flags().StringVar(&content, "content", "", "template text")
	cmd.Flags().StringVar(&file, "file", "", "read the text from a file or '-' for stdin")
	cmd.MarkFlagsMutuallyExclusive("content", "file")
	return cmd
}
