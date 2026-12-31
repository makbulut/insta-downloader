package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxPicture = 64 << 20

var pictureExt = map[string]string{
	"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/heic": "heic"}

var client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return checkMediaURL(r.URL)
	},
}

// Item is a previewed picture or video, ready to be saved.
type Item struct {
	Name  string
	Type  string // content type of Data
	Data  []byte // the picture, or the video's cover
	Video string
}

func checkMediaURL(u *url.URL) error {
	host := u.Hostname()
	if u.Scheme != "https" || !(strings.HasSuffix(host, ".cdninstagram.com") || strings.HasSuffix(host, ".fbcdn.net")) {
		return errors.New("unexpected media address")
	}
	return nil
}

// openMedia requests a picture or video, optionally only a byte range of it.
func openMedia(ctx context.Context, address, byteRange string) (*http.Response, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	if err := checkMediaURL(req.URL); err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode != http.StatusOK && !(byteRange != "" && res.StatusCode == http.StatusPartialContent) {
		res.Body.Close()
		return nil, "", fmt.Errorf("Instagram answered %s", res.Status)
	}
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	return res, kind, nil
}

func fetchItem(ctx context.Context, m Media, stem string) (Item, error) {
	res, kind, err := openMedia(ctx, m.Picture, "")
	if err != nil {
		return Item{}, err
	}
	defer res.Body.Close()
	ext := pictureExt[kind]
	if ext == "" {
		return Item{}, errors.New("Instagram did not return an image")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPicture+1))
	if err != nil {
		return Item{}, err
	}
	if len(data) > maxPicture {
		return Item{}, errors.New("image is too large")
	}
	if m.Video != "" {
		ext = "mp4"
	}
	return Item{Name: stem + "." + ext, Type: kind, Data: data, Video: m.Video}, nil
}

// save writes the item under its final name only once it is complete.
func (it Item) save(ctx context.Context, dir string) (err error) {
	part, err := os.CreateTemp(dir, ".insta-*.part")
	if err != nil {
		return err
	}
	defer func() {
		part.Close()
		if err != nil {
			os.Remove(part.Name())
		}
	}()
	if it.Video == "" {
		_, err = part.Write(it.Data)
	} else {
		err = copyVideo(ctx, part, it.Video)
	}
	if err != nil {
		return err
	}
	if err = part.Close(); err != nil {
		return err
	}
	if err = os.Chmod(part.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(part.Name(), filepath.Join(dir, it.Name))
}

func copyVideo(ctx context.Context, w io.Writer, address string) error {
	res, kind, err := openMedia(ctx, address, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if kind != "video/mp4" {
		return errors.New("Instagram did not return a video")
	}
	_, err = io.Copy(w, res.Body) // fails if the connection is cut short
	return err
}
