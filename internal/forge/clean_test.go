package forge

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Named string types are enum values the UI maps to labels; they never reach the screen raw.
var plainString = reflect.TypeFor[string]()

const hostileText = "x\x1bP+q544e\x1b\\\x1b_Gi=1;AAAA\x1b\\\x1b]8;;https://evil.example.com\x1b\\y\x1b]8;;\x1b\\\u009b2J\x07\r\x7f"

type hostileProvider struct {
	err error
}

func (p hostileProvider) Terms() Terms {
	return Terms{}
}

func (p hostileProvider) Me(context.Context) (User, error) {
	return hostile[User](), p.err
}

func (p hostileProvider) List(context.Context, Query) (Page, error) {
	return hostile[Page](), p.err
}

func (p hostileProvider) Detail(context.Context, Ref) (Detail, error) {
	return hostile[Detail](), p.err
}

func (p hostileProvider) Changes(context.Context, Ref) (Changes, error) {
	return hostile[Changes](), p.err
}

func (p hostileProvider) LineURL(ChangedFile, int, int) string {
	return hostileText
}

func (p hostileProvider) SearchRepos(context.Context, string) ([]string, error) {
	return hostile[[]string](), p.err
}

func (p hostileProvider) SearchUsers(context.Context, string) ([]User, error) {
	return hostile[[]User](), p.err
}

func (p hostileProvider) ParseURL(string) (Ref, bool) {
	return hostile[Ref](), true
}

func (p hostileProvider) ListURL(Query) string {
	return ""
}

func (p hostileProvider) ImageSource(Ref, string) ImageSource {
	return hostile[ImageSource]()
}

func (p hostileProvider) FetchImage(context.Context, Ref, string, int64) ([]byte, error) {
	return []byte(hostileText), p.err
}

func hostile[T any]() T {
	var value T
	fillStrings(reflect.ValueOf(&value).Elem())

	return value
}

func fillStrings(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if v.Type() == plainString {
			v.SetString(hostileText)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				fillStrings(v.Field(i))
			}
		}
	case reflect.Slice:
		items := reflect.MakeSlice(v.Type(), 1, 1)
		fillStrings(items.Index(0))
		v.Set(items)
	case reflect.Pointer:
		target := reflect.New(v.Type().Elem())
		fillStrings(target.Elem())
		v.Set(target)
	}
}

func uncleanStrings(v reflect.Value, path string) (checked int, unclean []string) {
	switch v.Kind() {
	case reflect.String:
		if v.Type() != plainString {
			return 0, nil
		}

		if v.String() != CleanText(hostileText) {
			return 1, []string{path}
		}

		return 1, nil
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				count, paths := uncleanStrings(v.Field(i), path+"."+v.Type().Field(i).Name)
				checked += count
				unclean = append(unclean, paths...)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			count, paths := uncleanStrings(v.Index(i), fmt.Sprintf("%s[%d]", path, i))
			checked += count
			unclean = append(unclean, paths...)
		}
	case reflect.Pointer:
		if !v.IsNil() {
			return uncleanStrings(v.Elem(), path)
		}
	}

	return checked, unclean
}

func requireClean(t *testing.T, name string, value any, minStrings int) {
	t.Helper()
	checked, unclean := uncleanStrings(reflect.ValueOf(value), name)

	if len(unclean) > 0 {
		t.Errorf("provider text not cleaned: %v", unclean)
	}

	if checked < minStrings {
		t.Errorf("%s: checked %d strings, want at least %d", name, checked, minStrings)
	}
}

func TestCleanText(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "plain unicode is kept", text: "fix: café ✓ 修正", want: "fix: café ✓ 修正"},
		{name: "newlines are kept", text: "a\nb", want: "a\nb"},
		{name: "tabs become spaces", text: "\tcode", want: "    code"},
		{name: "carriage return is dropped", text: "a\r\nb", want: "a\nb"},
		{name: "DCS loses its introducer and terminator", text: "a\x1bP+q544e\x1b\\b", want: "aP+q544e\\b"},
		{name: "APC loses its escapes", text: "\x1b_Gi=1;AAAA\x1b\\", want: "_Gi=1;AAAA\\"},
		{name: "OSC 8 hyperlink loses its escapes", text: "\x1b]8;;https://evil.example.com\x1b\\y\x1b]8;;\x1b\\", want: "]8;;https://evil.example.com\\y]8;;\\"},
		{name: "CSI and BEL are dropped", text: "\x1b[2Jred\x07", want: "[2Jred"},
		{name: "C1 controls are dropped", text: "\u009b2J\u009dx\u0085", want: "2Jx"},
		{name: "DEL is dropped", text: "a\x7fb", want: "ab"},
		{name: "invalid UTF-8 becomes the replacement character", text: "\x9b2J", want: "�2J"},
		{name: "Kitty image placeholders are dropped", text: "a\U0010EEEE\u0305\u030db", want: "a\u0305\u030db"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CleanText(tt.text); got != tt.want {
				t.Errorf("CleanText(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestCleanProviderCleansEveryString(t *testing.T) {
	provider := Clean(hostileProvider{})
	ctx := context.Background()

	user, _ := provider.Me(ctx)
	requireClean(t, "Me", user, 2)

	page, _ := provider.List(ctx, Query{})
	requireClean(t, "List", page, 7)

	detail, _ := provider.Detail(ctx, Ref{})
	requireClean(t, "Detail", detail, 20)

	changes, _ := provider.Changes(ctx, Ref{})
	requireClean(t, "Changes", changes, 7)
	requireClean(t, "LineURL", provider.LineURL(ChangedFile{}, 0, 0), 1)

	repos, _ := provider.SearchRepos(ctx, "")
	requireClean(t, "SearchRepos", repos, 1)

	users, _ := provider.SearchUsers(ctx, "")
	requireClean(t, "SearchUsers", users, 2)

	ref, ok := provider.ParseURL("")
	requireClean(t, "ParseURL", ref, 1)

	if !ok {
		t.Error("ParseURL lost the ok flag")
	}

	requireClean(t, "ImageSource", provider.ImageSource(Ref{}, ""), 1)
}

func TestCleanProviderKeepsImageBytesAndCleansFetchErrors(t *testing.T) {
	data, err := Clean(hostileProvider{err: errors.New(hostileText)}).FetchImage(context.Background(), Ref{}, "", 1)

	if string(data) != hostileText {
		t.Errorf("image bytes changed: %q", data)
	}

	if strings.ContainsAny(err.Error(), "\x1b\x07\u009b") {
		t.Errorf("fetch error not cleaned: %q", err.Error())
	}
}

func TestCleanProviderCleansErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		target error
	}{
		{name: "wrapped sentinel", err: fmt.Errorf("%w: %s", ErrUnauthorized, hostileText), target: ErrUnauthorized},
		{name: "plain error", err: errors.New(hostileText)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Clean(hostileProvider{err: tt.err}).Me(context.Background())

			if strings.ContainsAny(err.Error(), "\x1b\x07\u009b") {
				t.Errorf("error text not cleaned: %q", err.Error())
			}

			if tt.target != nil && !errors.Is(err, tt.target) {
				t.Errorf("errors.Is(%v, %v) = false", err, tt.target)
			}
		})
	}
}

func TestCleanProviderCleansPartialMessages(t *testing.T) {
	inner := PartialError{Messages: []string{hostileText, "ok"}}
	_, err := Clean(hostileProvider{err: fmt.Errorf("list: %w", inner)}).List(context.Background(), Query{})

	var partial PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("partial error lost: %v", err)
	}

	want := []string{CleanText(hostileText), "ok"}

	if !reflect.DeepEqual(partial.Messages, want) {
		t.Errorf("partial messages = %q, want %q", partial.Messages, want)
	}
}

func TestCleanProviderKeepsCleanErrorsAndNil(t *testing.T) {
	provider := Clean(hostileProvider{err: ErrTimeout})

	if _, err := provider.Me(context.Background()); err != ErrTimeout {
		t.Errorf("clean error replaced: %v", err)
	}

	if _, err := Clean(hostileProvider{}).Me(context.Background()); err != nil {
		t.Errorf("nil error became %v", err)
	}

	if Clean(nil) != nil {
		t.Error("Clean(nil) is not nil")
	}

	if Clean(provider) != provider {
		t.Error("Clean wrapped an already clean provider")
	}
}
