package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
)

//go:embed ui
var uiFiles embed.FS

// server is the window's backend. It listens on loopback only, and every path
// starts with a random token so that other programs and web pages can't use it.
type server struct {
	ctx   context.Context
	mu    sync.Mutex
	post  int // number of the previewed post, so stale requests are refused
	items []Item
}

func startServer() (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{ctx: ctx}
	host, base := listener.Addr().String(), "/"+rand.Text()
	go http.Serve(listener, s.handler(host, base))
	return "http://" + host + base + "/", func() { cancel(); listener.Close() }, nil
}

func (s *server) handler(host, base string) http.Handler {
	ui, _ := fs.Sub(uiFiles, "ui")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(ui))
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/save", s.save)
	mux.HandleFunc("GET /picture/{post}/{n}", s.picture)
	mux.HandleFunc("GET /video/{post}/{n}", s.video)
	inner := http.StripPrefix(base, mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		inner.ServeHTTP(w, r)
	})
}

type itemInfo struct {
	Picture string `json:"picture"`
	Video   string `json:"video,omitempty"`
}

type previewReply struct {
	Error    string     `json:"error,omitempty"` // a key of the UI's texts
	Detail   string     `json:"detail,omitempty"`
	Post     int        `json:"post"`
	Items    []itemInfo `json:"items"`
	Missing  int        `json:"missing"`
	Complete bool       `json:"complete"`
}

func (s *server) preview(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	code := shortcode(in.URL)
	if code == "" {
		reply(w, previewReply{Error: "badurl"})
		return
	}
	post, err := fetchPost(s.ctx, code)
	switch {
	case errors.Is(err, errNotFound):
		reply(w, previewReply{Error: "notfound"})
		return
	case err != nil:
		reply(w, previewReply{Error: "failed", Detail: err.Error()})
		return
	case len(post.Media) == 0:
		reply(w, previewReply{Error: "novideo"})
		return
	}

	items := make([]Item, len(post.Media))
	errs := make([]error, len(post.Media))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, m := range post.Media {
		stem := code
		if len(post.Media) > 1 {
			stem = fmt.Sprintf("%s_%02d", code, i+1)
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			items[i], errs[i] = fetchItem(s.ctx, m, stem)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		reply(w, previewReply{Error: "failed", Detail: err.Error()})
		return
	}

	s.mu.Lock()
	s.post++
	s.items = items
	out := previewReply{Post: s.post, Missing: post.Missing, Complete: post.Complete}
	s.mu.Unlock()
	for i, it := range items {
		info := itemInfo{Picture: fmt.Sprintf("picture/%d/%d", out.Post, i)}
		if it.Video != "" {
			info.Video = fmt.Sprintf("video/%d/%d", out.Post, i)
		}
		out.Items = append(out.Items, info)
	}
	reply(w, out)
}

func (s *server) picked(post int) []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	if post != s.post {
		return nil
	}
	return s.items
}

func (s *server) requested(r *http.Request) (Item, bool) {
	post, _ := strconv.Atoi(r.PathValue("post"))
	n, err := strconv.Atoi(r.PathValue("n"))
	items := s.picked(post)
	if err != nil || n < 0 || n >= len(items) {
		return Item{}, false
	}
	return items[n], true
}

func (s *server) picture(w http.ResponseWriter, r *http.Request) {
	it, ok := s.requested(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", it.Type)
	w.Write(it.Data)
}

// video relays a video for playback, as Instagram's servers refuse to be
// embedded in other pages.
func (s *server) video(w http.ResponseWriter, r *http.Request) {
	it, ok := s.requested(r)
	if !ok || it.Video == "" {
		http.NotFound(w, r)
		return
	}
	res, kind, err := openMedia(r.Context(), it.Video, r.Header.Get("Range"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", kind)
	for _, name := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

func (s *server) save(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Post  int
		Items []int
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type saveReply struct {
		Error  string `json:"error,omitempty"`
		Folder string `json:"folder"`
	}
	items := s.picked(in.Post)
	dir, err := downloadsDir()
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	for _, n := range in.Items {
		if err != nil {
			break
		}
		if n < 0 || n >= len(items) {
			err = errors.New("no such item")
			break
		}
		err = items[n].save(s.ctx, dir)
	}
	if err != nil {
		reply(w, saveReply{Error: err.Error()})
		return
	}
	reply(w, saveReply{Folder: dir})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
