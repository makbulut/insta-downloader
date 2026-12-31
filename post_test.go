package main

import (
	"net/url"
	"reflect"
	"testing"
)

func TestShortcode(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.instagram.com/p/Df1nuaWgLHi/?img_index=10": "Df1nuaWgLHi",
		" instagram.com/reels/DX6eJz2sDsN/ ":                    "DX6eJz2sDsN",
		"https://www.instagram.com/nasa/reel/DhUFHRIBttP":       "DhUFHRIBttP",
		"https://www.instagram.com/nasa/":                       "",
		"https://evil.example/instagram.com/p/abc/":             "",
	} {
		if got := shortcode(in); got != want {
			t.Errorf("shortcode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMixedCarousel(t *testing.T) {
	const page = `{"data":[{"code":"other","image_versions2":{"candidates":[{"url":"no"}]}},
	{"code":"X","media_type":8,"carousel_media":[
	 {"media_type":1,"image_versions2":{"candidates":[{"width":1,"height":1,"url":"small"},{"width":9,"height":9,"url":"A"}]}},
	 {"media_type":2,"image_versions2":{"candidates":[{"url":"B"}]},"video_versions":[{"width":7,"height":12,"url":"V"}]},
	 {"media_type":2,"image_versions2":{"candidates":[{"url":"C"}]}}]}]}`
	// The same document, alone and as one line of a streamed response.
	posts := findPosts(parsePayload("for (;;);" + page)[0], "X")
	if len(posts) != 1 {
		t.Fatalf("found %d posts", len(posts))
	}
	media, missing := postMedia(posts[0])
	if want := []Media{{"A", ""}, {"B", "V"}}; !reflect.DeepEqual(media, want) || missing != 1 {
		t.Errorf("got %v, %d missing", media, missing)
	}
	if got := parsePayload("{\"a\":1}\n{\"b\":2}"); len(got) != 2 {
		t.Errorf("streamed payload: %v", got)
	}
}

func TestCarouselStub(t *testing.T) {
	stub := parsePayload(`{"code":"X","media_type":8,"image_versions2":{"candidates":[{"url":"A"}]}}`)[0]
	if media, missing := postMedia(stub.(object)); media != nil || missing != 0 {
		t.Errorf("stub gave %v, %d", media, missing)
	}
}

func TestMediaHosts(t *testing.T) {
	for in, ok := range map[string]bool{
		"https://scontent.cdninstagram.com/a.jpg": true,
		"https://x.fna.fbcdn.net/a.mp4":           true,
		"http://scontent.cdninstagram.com/a.jpg":  false,
		"https://evilcdninstagram.com/a.jpg":      false,
		"https://127.0.0.1/a.jpg":                 false,
	} {
		u, _ := url.Parse(in)
		if (checkMediaURL(u) == nil) != ok {
			t.Errorf("checkMediaURL(%s): want ok=%v", in, ok)
		}
	}
}
