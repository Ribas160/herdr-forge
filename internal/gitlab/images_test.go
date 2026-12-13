package gitlab

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const uploadSecret = "0123456789abcdef0123456789abcdef"

var uploadRef = forge.Ref{Repo: "acme/shop", Number: 7}

func TestImageSource(t *testing.T) {
	upload := "https://gitlab.example.com/acme/shop/uploads/" + uploadSecret + "/screen.png"
	tests := []struct {
		name string
		src  string
		want forge.ImageSource
	}{
		{name: "project-relative upload", src: "/uploads/" + uploadSecret + "/screen.png", want: fetch(upload)},
		{name: "absolute upload", src: upload, want: fetch(upload)},
		{name: "upload of another project", src: "https://gitlab.example.com/acme/sub/cart/uploads/" + uploadSecret + "/a.jpg", want: fetch("https://gitlab.example.com/acme/sub/cart/uploads/" + uploadSecret + "/a.jpg")},
		{name: "upload by project id", src: "/-/project/42/uploads/" + uploadSecret + "/a.png", want: fetch("https://gitlab.example.com/-/project/42/uploads/" + uploadSecret + "/a.png")},
		{name: "repository file opens in the browser", src: "https://gitlab.example.com/acme/shop/-/raw/main/a.png", want: browser("https://gitlab.example.com/acme/shop/-/raw/main/a.png")},
		{name: "upload with a query opens in the browser", src: upload + "?x=1", want: browser(upload + "?x=1")},
		{name: "not a secret", src: "/uploads/zzz/a.png", want: browser("https://gitlab.example.com/acme/shop/uploads/zzz/a.png")},
		{name: "third-party pixel", src: "https://tracker.example.com/p.gif", want: forge.ImageSource{Kind: forge.ImageExternal, URL: "https://tracker.example.com/p.gif"}},
		{name: "data URL", src: "data:image/gif;base64,R0lG", want: forge.ImageSource{}},
		{name: "file URL", src: "file:///etc/passwd", want: forge.ImageSource{}},
		{name: "relative path", src: "a.png", want: forge.ImageSource{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewProvider("gitlab.example.com", nil).ImageSource(uploadRef, tt.src); got != tt.want {
				t.Errorf("ImageSource(%q) = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}

func fetch(link string) forge.ImageSource {
	return forge.ImageSource{Kind: forge.ImageFetch, URL: link}
}

func browser(link string) forge.ImageSource {
	return forge.ImageSource{Kind: forge.ImageBrowser, URL: link}
}

func TestUploadEndpoint(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{path: "/acme/shop/uploads/" + uploadSecret + "/screen.png", want: "projects/acme%2Fshop/uploads/" + uploadSecret + "/screen.png"},
		{path: "/acme/shop/uploads/" + uploadSecret + "/a b:id.png", want: "projects/acme%2Fshop/uploads/" + uploadSecret + "/a%20b%3Aid.png"},
		{path: "/-/project/42/uploads/" + uploadSecret + "/a.png", want: "projects/42/uploads/" + uploadSecret + "/a.png"},
		{path: "/acme/../uploads/" + uploadSecret + "/a.png", want: ""},
		{path: "/acme/shop/-/uploads/" + uploadSecret + "/a.png", want: ""},
		{path: "/acme/shop/uploads/" + uploadSecret + "/dir/a.png", want: ""},
		{path: "/uploads/" + uploadSecret + "/a.png", want: ""},
	}

	for _, tt := range tests {
		if got := uploadEndpoint(tt.path); got != tt.want {
			t.Errorf("uploadEndpoint(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

type downloadRunner struct {
	fixtureRunner
	endpoints []string
}

func (r *downloadRunner) Download(_ context.Context, endpoint string, _ int64) ([]byte, error) {
	r.endpoints = append(r.endpoints, endpoint)

	return []byte("png"), nil
}

func TestFetchImageUsesTheUploadsAPIOnly(t *testing.T) {
	runner := &downloadRunner{}
	provider := NewProvider("gitlab.example.com", runner)
	ctx := context.Background()

	if _, err := provider.FetchImage(ctx, uploadRef, "https://gitlab.example.com/acme/shop/uploads/"+uploadSecret+"/a.png", 10); err != nil {
		t.Fatalf("FetchImage() error = %v", err)
	}

	for _, link := range []string{"https://tracker.example.com/a.png", "https://gitlab.example.com/acme/shop/-/raw/main/a.png", "/uploads/" + uploadSecret + "/a.png"} {
		if _, err := provider.FetchImage(ctx, uploadRef, link, 10); !errors.Is(err, images.ErrNotAllowed) {
			t.Errorf("FetchImage(%q) error = %v, want ErrNotAllowed", link, err)
		}
	}

	if !reflect.DeepEqual(runner.endpoints, []string{"projects/acme%2Fshop/uploads/" + uploadSecret + "/a.png"}) {
		t.Errorf("downloads = %q", runner.endpoints)
	}
}

func TestDownloadSendsArgvAndKeepsBytes(t *testing.T) {
	runner, record := fakeRunner(t, "image")

	data, err := runner.Download(context.Background(), "projects/acme%2Fshop/uploads/"+uploadSecret+"/a.png", images.MaxBytes)

	if err != nil || string(data) != "\x89PNG\r\n\x1a\nimage-bytes" {
		t.Fatalf("Download() = %q, %v", data, err)
	}

	want := []string{"api", "--hostname", "gitlab.example.com", "--method", "GET", "projects/acme%2Fshop/uploads/" + uploadSecret + "/a.png"}

	if record.name != "glab" || !reflect.DeepEqual(record.args, want) {
		t.Errorf("command = %s %q, want glab %q", record.name, record.args, want)
	}
}

func TestDownloadFailures(t *testing.T) {
	runner, _ := fakeRunner(t, "image")

	if _, err := runner.Download(context.Background(), "projects/1/uploads/x/a.png", 4); !errors.Is(err, images.ErrTooLarge) {
		t.Errorf("over the limit: error = %v, want ErrTooLarge", err)
	}

	runner, _ = fakeRunner(t, "not-found")

	if _, err := runner.Download(context.Background(), "projects/1/uploads/x/a.png", images.MaxBytes); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("not found: error = %v, want the glab message", err)
	}
}

func TestRawFileEndpoint(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	tests := []struct {
		path string
		want string
	}{
		{path: "/acme/shop/-/raw/" + sha + "/public/img/a b.png", want: "projects/acme%2Fshop/repository/files/public%2Fimg%2Fa%20b.png/raw?ref=" + sha},
		{path: "/acme/shop/-/raw/" + sha + "/x:id.png", want: "projects/acme%2Fshop/repository/files/x%3Aid.png/raw?ref=" + sha},
		{path: "/acme/other/-/raw/" + sha + "/a.png", want: ""},
		{path: "/acme/shop/-/raw/main/a.png", want: ""},
		{path: "/acme/shop/-/blob/" + sha + "/a.png", want: ""},
	}

	for _, tt := range tests {
		if got := rawFileEndpoint(uploadRef, tt.path); got != tt.want {
			t.Errorf("rawFileEndpoint(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestFetchImageReadsTheMRProjectsFiles(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	runner := &downloadRunner{}
	provider := NewProvider("gitlab.example.com", runner)
	link := "https://gitlab.example.com/acme/shop/-/raw/" + sha + "/public/img/banner.png"

	if source := provider.ImageSource(uploadRef, link); source.Kind != forge.ImageFetch {
		t.Errorf("ImageSource() = %+v, want ImageFetch", source)
	}

	if _, err := provider.FetchImage(context.Background(), uploadRef, link, 10); err != nil {
		t.Fatalf("FetchImage() error = %v", err)
	}

	want := []string{"projects/acme%2Fshop/repository/files/public%2Fimg%2Fbanner.png/raw?ref=" + sha}

	if !reflect.DeepEqual(runner.endpoints, want) {
		t.Errorf("endpoints = %q, want %q", runner.endpoints, want)
	}

	other := forge.Ref{Repo: "acme/billing", Number: 1}

	if _, err := provider.FetchImage(context.Background(), other, link, 10); !errors.Is(err, images.ErrNotAllowed) {
		t.Errorf("another project's MR: error = %v, want ErrNotAllowed", err)
	}
}
