package github

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

func TestImageSource(t *testing.T) {
	tests := []struct {
		name string
		host string
		src  string
		want forge.ImageSource
	}{
		{name: "attachment", host: "github.com", src: "https://github.com/user-attachments/assets/0d1e-42", want: fetch("https://github.com/user-attachments/assets/0d1e-42")},
		{name: "older repo asset", host: "github.com", src: "https://github.com/acme/shop/assets/12/0d1e-42", want: fetch("https://github.com/acme/shop/assets/12/0d1e-42")},
		{name: "host case is ignored", host: "github.com", src: "https://GitHub.com/user-attachments/assets/1", want: fetch("https://github.com/user-attachments/assets/1")},
		{name: "root-relative path on the forge", host: "github.com", src: "/acme/shop/assets/12/a.png", want: fetch("https://github.com/acme/shop/assets/12/a.png")},
		{name: "legacy user images", host: "github.com", src: "https://user-images.githubusercontent.com/7/a.png", want: fetch("https://user-images.githubusercontent.com/7/a.png")},
		{name: "signed private image keeps its token", host: "github.com", src: "https://private-user-images.githubusercontent.com/7/a.png?jwt=abc", want: fetch("https://private-user-images.githubusercontent.com/7/a.png?jwt=abc")},
		{name: "repository file", host: "github.com", src: "https://raw.githubusercontent.com/acme/shop/main/docs/a.png", want: fetch("https://raw.githubusercontent.com/acme/shop/main/docs/a.png")},
		{name: "camo proxies third parties", host: "github.com", src: "https://camo.githubusercontent.com/abc/def", want: external("https://camo.githubusercontent.com/abc/def")},
		{name: "third-party pixel", host: "github.com", src: "https://tracker.example.com/pixel.gif?u=alice", want: external("https://tracker.example.com/pixel.gif?u=alice")},
		{name: "look-alike host", host: "github.com", src: "https://github.com.example.com/a.png", want: external("https://github.com.example.com/a.png")},
		{name: "plain http on the forge opens in the browser", host: "github.com", src: "http://github.com/a.png", want: forge.ImageSource{Kind: forge.ImageBrowser, URL: "http://github.com/a.png"}},
		{name: "GHE attachment", host: "github.example.com", src: "https://github.example.com/user-attachments/assets/9", want: fetch("https://github.example.com/user-attachments/assets/9")},
		{name: "github.com asset hosts are not GHE's", host: "github.example.com", src: "https://user-images.githubusercontent.com/7/a.png", want: external("https://user-images.githubusercontent.com/7/a.png")},
		{name: "data URL", host: "github.com", src: "data:image/png;base64,AAAA", want: forge.ImageSource{}},
		{name: "file URL", host: "github.com", src: "file:///etc/passwd", want: forge.ImageSource{}},
		{name: "javascript URL", host: "github.com", src: "javascript:alert(1)", want: forge.ImageSource{}},
		{name: "plain relative path", host: "github.com", src: "docs/a.png", want: forge.ImageSource{}},
		{name: "protocol-relative URL", host: "github.com", src: "//tracker.example.com/a.png", want: forge.ImageSource{}},
		{name: "credentials", host: "github.com", src: "https://alice:secret@github.com/a.png", want: forge.ImageSource{}},
		{name: "gh placeholder braces", host: "github.com", src: "https://github.com/{owner}/a.png", want: forge.ImageSource{}},
		{name: "empty", host: "github.com", src: "", want: forge.ImageSource{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewProvider(tt.host, nil).ImageSource(forge.Ref{Repo: "acme/shop", Number: 1}, tt.src); got != tt.want {
				t.Errorf("ImageSource(%q) = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}

func fetch(link string) forge.ImageSource {
	return forge.ImageSource{Kind: forge.ImageFetch, URL: link}
}

func external(link string) forge.ImageSource {
	return forge.ImageSource{Kind: forge.ImageExternal, URL: link}
}

type downloadRunner struct {
	fixtureRunner
	endpoints []string
	limits    []int64
}

func (r *downloadRunner) Download(_ context.Context, endpoint string, limit int64) ([]byte, error) {
	r.endpoints = append(r.endpoints, endpoint)
	r.limits = append(r.limits, limit)

	return []byte("png"), nil
}

func TestFetchImageDownloadsOnlyAllowedURLs(t *testing.T) {
	runner := &downloadRunner{}
	provider := NewProvider("github.com", runner)
	ctx := context.Background()

	data, err := provider.FetchImage(ctx, forge.Ref{}, "https://github.com/user-attachments/assets/1", 10)

	if err != nil || string(data) != "png" {
		t.Fatalf("FetchImage() = %q, %v", data, err)
	}

	for _, link := range []string{"https://tracker.example.com/a.png", "https://GitHub.com/user-attachments/assets/1", "data:image/png;base64,AAAA", "/acme/shop/a.png"} {
		if _, err := provider.FetchImage(ctx, forge.Ref{}, link, 10); !errors.Is(err, images.ErrNotAllowed) {
			t.Errorf("FetchImage(%q) error = %v, want ErrNotAllowed", link, err)
		}
	}

	if !reflect.DeepEqual(runner.endpoints, []string{"https://github.com/user-attachments/assets/1"}) || runner.limits[0] != 10 {
		t.Errorf("downloads = %q limits %v, want only the attachment", runner.endpoints, runner.limits)
	}
}

func TestDownloadSendsArgvAndKeepsBytes(t *testing.T) {
	runner, record := fakeRunner(t, "image")

	data, err := runner.Download(context.Background(), "https://github.example.com/user-attachments/assets/1", images.MaxBytes)

	if err != nil || string(data) != "\x89PNG\r\n\x1a\nimage-bytes" {
		t.Fatalf("Download() = %q, %v", data, err)
	}

	want := []string{"api", "--hostname", "github.example.com", "--method", "GET", "https://github.example.com/user-attachments/assets/1"}

	if record.name != "gh" || !reflect.DeepEqual(record.args, want) {
		t.Errorf("command = %s %q, want gh %q", record.name, record.args, want)
	}
}

func TestDownloadFailures(t *testing.T) {
	runner, _ := fakeRunner(t, "image")

	if _, err := runner.Download(context.Background(), "https://github.com/a", 4); !errors.Is(err, images.ErrTooLarge) {
		t.Errorf("over the limit: error = %v, want ErrTooLarge", err)
	}

	runner, _ = fakeRunner(t, "not-found")

	if _, err := runner.Download(context.Background(), "https://github.com/a", images.MaxBytes); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("not found: error = %v, want the gh message", err)
	}

	runner, _ = fakeRunner(t, "bad-credentials")

	if _, err := runner.Download(context.Background(), "https://github.com/a", images.MaxBytes); !errors.Is(err, forge.ErrUnauthorized) {
		t.Errorf("bad credentials: error = %v, want ErrUnauthorized", err)
	}
}
