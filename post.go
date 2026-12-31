package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	urlRE  = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.|m\.)?instagram\.com/(?:[\w.]+/)?(?:p|reels?|tv)/([\w-]+)`)
	codeRE = regexp.MustCompile(`^[\w-]+$`)
)

// Media is one picture or video of a post. For a video, Picture is its cover.
type Media struct {
	Picture string `json:"picture"`
	Video   string `json:"video,omitempty"`
}

// Post is what could be found out about a post.
type Post struct {
	Media    []Media `json:"media"`
	Missing  int     `json:"missing"`  // videos whose address Instagram withheld
	Complete bool    `json:"complete"` // false: only the first picture or cover
}

type object = map[string]any

func shortcode(url string) string {
	if m := urlRE.FindStringSubmatch(strings.TrimSpace(url)); m != nil {
		return m[1]
	}
	return ""
}

// parsePayload decodes a response body: one JSON document, or one per line.
func parsePayload(text string) []any {
	text = strings.TrimPrefix(strings.TrimSpace(text), "for (;;);")
	var root any
	if json.Unmarshal([]byte(text), &root) == nil {
		return []any{root}
	}
	var roots []any
	for line := range strings.SplitSeq(text, "\n") {
		var root any
		if json.Unmarshal([]byte(line), &root) == nil {
			roots = append(roots, root)
		}
	}
	return roots
}

// findPosts returns every object in the JSON that describes the post.
func findPosts(node any, code string) []object {
	var found []object
	switch node := node.(type) {
	case object:
		if node["code"] == code || node["shortcode"] == code {
			found = append(found, node)
		}
		for _, child := range node {
			found = append(found, findPosts(child, code)...)
		}
	case []any:
		for _, child := range node {
			found = append(found, findPosts(child, code)...)
		}
	}
	return found
}

func largest(versions any) string {
	list, _ := versions.([]any)
	best, url := -1.0, ""
	for _, v := range list {
		v, _ := v.(object)
		w, _ := v["width"].(float64)
		h, _ := v["height"].(float64)
		if u, _ := v["url"].(string); u != "" && w*h > best {
			best, url = w*h, u
		}
	}
	return url
}

func postMedia(post object) (media []Media, missing int) {
	items, _ := post["carousel_media"].([]any)
	if len(items) == 0 {
		children, _ := post["edge_sidecar_to_children"].(object)
		edges, _ := children["edges"].([]any)
		for _, e := range edges {
			e, _ := e.(object)
			items = append(items, e["node"])
		}
	}
	if len(items) == 0 {
		if post["media_type"] == 8.0 || post["__typename"] == "GraphSidecar" {
			return nil, 0 // carousel stub without its pictures
		}
		items = []any{post}
	}
	for _, item := range items {
		item, _ := item.(object)
		images, _ := item["image_versions2"].(object)
		m := Media{Picture: largest(images["candidates"])}
		if m.Picture == "" {
			m.Picture, _ = item["display_url"].(string)
		}
		if m.Picture == "" {
			continue
		}
		if item["media_type"] == 2.0 || item["is_video"] == true || item["video_versions"] != nil {
			if m.Video = largest(item["video_versions"]); m.Video == "" {
				m.Video, _ = item["video_url"].(string)
			}
			if m.Video == "" {
				missing++
				continue
			}
		}
		media = append(media, m)
	}
	return media, missing
}
