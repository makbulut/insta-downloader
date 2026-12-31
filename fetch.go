package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

const (
	fetchFlag    = "--fetch"
	fetchDirEnv  = "INSTA_DOWNLOADER_FETCH_DIR"
	embedAfter   = 20 * time.Second
	giveUpAfter  = 35 * time.Second
	fetchTimeout = 50 * time.Second
)

// Instagram only serves originals to a real browser, so a hidden, logged-out
// browser opens the post and this script passes the page's own JSON to us.
//
//go:embed hook.js
var hookJS string

var errNotFound = errors.New("notfound")

// fetchPost runs the hidden browser in a process of its own, which keeps its
// message loop, crashes and cookies apart from the main window.
func fetchPost(ctx context.Context, code string) (*Post, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "insta-downloader-")
	if err != nil {
		return nil, err
	}
	defer func() { go removeDir(dir) }()
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, fetchFlag, code)
	cmd.Env = append(os.Environ(), fetchDirEnv+"="+dir)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var post Post
	if err := json.Unmarshal(out, &post); err != nil {
		return nil, err
	}
	if len(post.Media) == 0 && post.Missing == 0 {
		return nil, errNotFound
	}
	return &post, nil
}

// removeDir retries, as the browser may hold its files a moment after exit.
func removeDir(dir string) {
	for range 20 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// runFetch is the child process: it prints the Post as JSON and exits.
func runFetch(code string) {
	var (
		mu      sync.Mutex
		partial Post
		nav     = make(chan string, 1)
	)
	finish := func(p Post) { // callers hold mu, so only one result is printed
		json.NewEncoder(os.Stdout).Encode(p)
		os.Exit(0)
	}
	time.AfterFunc(embedAfter, func() {
		mu.Lock()
		defer mu.Unlock()
		if partial.Missing > 0 {
			finish(partial)
		}
		nav <- "https://www.instagram.com/p/" + code + "/embed/captioned/"
	})
	time.AfterFunc(giveUpAfter, func() {
		mu.Lock()
		defer mu.Unlock()
		finish(partial)
	})
	runHidden("https://www.instagram.com/p/"+code+"/", hookJS, nav, func(message string) {
		mu.Lock()
		defer mu.Unlock()
		for _, root := range parsePayload(message) {
			if o, ok := root.(object); ok {
				if url, _ := o["embedImage"].(string); url != "" {
					finish(Post{Media: []Media{{Picture: url}}})
				}
			}
			for _, p := range findPosts(root, code) {
				media, missing := postMedia(p)
				if len(media) > 0 && missing == 0 {
					finish(Post{Media: media, Complete: true})
				}
				if missing > 0 && (partial.Missing == 0 || len(media) > len(partial.Media)) {
					partial = Post{Media: media, Missing: missing, Complete: true}
				}
			}
		}
	})
	os.Exit(1)
}
