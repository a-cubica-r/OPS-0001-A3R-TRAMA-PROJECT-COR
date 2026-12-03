package urlnorm

import (
	"errors"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
		code string
		key  string
	}{
		{
			name: "https",
			raw:  "https://github.com/x/y",
			want: "github.com/x/y",
		},
		{
			name: "https with final .git",
			raw:  "https://github.com/x/y.git",
			want: "github.com/x/y",
		},
		{
			name: "https with trailing slash",
			raw:  "https://github.com/x/y/",
			want: "github.com/x/y",
		},
		{
			name: "https lowercases the host only",
			raw:  "https://GitHub.COM/X/Y",
			want: "github.com/X/Y",
		},
		{
			name: "uppercase scheme",
			raw:  "HTTPS://GitHub.com/x/y",
			want: "github.com/x/y",
		},
		{
			name: "https with port",
			raw:  "https://github.com:8443/x/y",
			want: "github.com:8443/x/y",
		},
		{
			name: "https with default port",
			raw:  "https://github.com:443/x/y",
			want: "github.com/x/y",
		},
		{
			name: "ssh with default port",
			raw:  "ssh://git@github.com:22/x/y",
			want: "github.com/x/y",
		},
		{
			name: "ssh with other port",
			raw:  "ssh://git@github.com:2222/x/y",
			want: "github.com:2222/x/y",
		},
		{
			name: "ssh with git user",
			raw:  "ssh://git@github.com/x/y",
			want: "github.com/x/y",
		},
		{
			name: "ssh with .git",
			raw:  "ssh://git@GitHub.com/x/y.git",
			want: "github.com/x/y",
		},
		{
			name: "ssh without user",
			raw:  "ssh://github.com/x/y",
			want: "github.com/x/y",
		},
		{
			name: "ssh with another user",
			raw:  "ssh://deploy@github.com/x/y",
			want: "github.com/x/y",
		},
		{
			name: "scp",
			raw:  "git@github.com:x/y",
			want: "github.com/x/y",
		},
		{
			name: "scp with .git",
			raw:  "git@github.com:x/y.git",
			want: "github.com/x/y",
		},
		{
			name: "scp with trailing slash",
			raw:  "git@GitHub.com:x/y/",
			want: "github.com/x/y",
		},
		{
			name: "scp with leading slash",
			raw:  "git@github.com:/x/y",
			want: "github.com/x/y",
		},
		{
			name: "empty",
			raw:  "",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "internal space",
			raw:  "https://github.com/x y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "trailing space",
			raw:  "https://github.com/x/y ",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https without path",
			raw:  "https://github.com",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https with only slash",
			raw:  "https://github.com/",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https dot segment",
			raw:  "https://github.com/a/../b",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https single dot segment",
			raw:  "https://github.com/a/./b",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https empty segment",
			raw:  "https://github.com/a//b",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https encoded dot segment",
			raw:  "https://github.com/%2E%2E/x",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https encoded slash dot segment",
			raw:  "https://github.com/a%2F..%2Fb",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https NUL in path",
			raw:  "https://github.com/a/b%00",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https control in path",
			raw:  "https://github.com/a%1Fb",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https DEL in path",
			raw:  "https://github.com/a%7Fb",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https NUL in host",
			raw:  "https://ho%00st/a",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "ssh dot segment",
			raw:  "ssh://git@github.com/a/../b",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp dot segment",
			raw:  "git@github.com:../x",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp empty segment",
			raw:  "git@github.com:a//b",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "encoded space",
			raw:  "https://github.com/x%20y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "http",
			raw:  "http://github.com/x/y",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "ftp",
			raw:  "ftp://github.com/x/y",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "file without policy",
			raw:  "file:///tmp/x",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "ext transport",
			raw:  "ext::evil",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "ext transport with arguments",
			raw:  "ext::sh -c evil",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "https with user",
			raw:  "https://user@github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https with user and password",
			raw:  "https://user:pass@github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https with empty password",
			raw:  "https://user:@github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "ssh with password",
			raw:  "ssh://user:pass@github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "query string",
			raw:  "https://github.com/x/y?ref=main",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "fragment",
			raw:  "https://github.com/x/y#main",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "no scheme",
			raw:  "github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "https without host",
			raw:  "https:///x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp without path",
			raw:  "git@github.com:",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp without colon",
			raw:  "git@github.com/x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp without host",
			raw:  "git@:x/y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp with slash in host",
			raw:  "git@host/x:y",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
		{
			name: "scp with empty path after clean",
			raw:  "git@host:/",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.raw)

			if tc.code != "" {
				requireFailure(t, err, tc.code, tc.key)
				return
			}
			if err != nil {
				t.Fatalf("Normalize(%q) = %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("Normalize(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestNormalizeFormsAreComparable(t *testing.T) {
	forms := []string{
		"https://github.com/x/y",
		"https://github.com/x/y.git",
		"https://github.com/x/y/",
		"https://github.com:443/x/y",
		"ssh://git@github.com/x/y",
		"ssh://git@github.com:22/x/y",
		"git@github.com:x/y",
		"git@github.com:x/y.git",
	}

	const want = "github.com/x/y"
	for _, raw := range forms {
		got, err := Normalize(raw)
		if err != nil {
			t.Fatalf("Normalize(%q) = %v", raw, err)
		}
		if got != want {
			t.Errorf("Normalize(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeWithFilePolicy(t *testing.T) {
	policy := Policy{AllowFile: true}
	forms := []string{
		"file:///tmp/x",
		"file:///tmp/x.git",
		"file:///tmp/x/",
	}

	const want = "file:/tmp/x"
	for _, raw := range forms {
		got, err := NormalizeWith(raw, policy)
		if err != nil {
			t.Fatalf("NormalizeWith(%q) = %v", raw, err)
		}
		if got != want {
			t.Errorf("NormalizeWith(%q) = %q, want %q", raw, got, want)
		}
		if err := Validate(raw, policy); err != nil {
			t.Errorf("Validate(%q) = %v", raw, err)
		}
	}

	if _, err := NormalizeWith("file:///tmp/x", Policy{}); !failure.Is(err, failure.CodeURLScheme) {
		t.Errorf("NormalizeWith without policy = %v, want E_URL_SCHEME", err)
	}
	if _, err := NormalizeWith("file:///tmp/a%20b", policy); !failure.Is(err, failure.CodeURLInvalid) {
		t.Errorf("NormalizeWith with a space = %v, want E_URL_INVALID", err)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		policy Policy
		code   string
		key    string
	}{
		{
			name: "https",
			raw:  "https://github.com/x/y",
		},
		{
			name: "scp",
			raw:  "git@github.com:x/y",
		},
		{
			name: "http",
			raw:  "http://github.com/x/y",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name: "file without policy",
			raw:  "file:///tmp/x",
			code: failure.CodeURLScheme,
			key:  "error.url.scheme",
		},
		{
			name:   "file with policy",
			raw:    "file:///tmp/x",
			policy: Policy{AllowFile: true},
		},
		{
			name:   "file with credentials and policy",
			raw:    "file://user:pass@host/x",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file without path and policy",
			raw:    "file://",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with space and policy",
			raw:    "file:///tmp/a b",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with encoded space and policy",
			raw:    "file:///tmp/a%20b",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with query and policy",
			raw:    "file:///tmp/x?y",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with fragment and policy",
			raw:    "file:///tmp/x#f",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with dot segment and policy",
			raw:    "file:///tmp/../x",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with empty segment and policy",
			raw:    "file:///tmp//x",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name:   "file with NUL and policy",
			raw:    "file:///tmp/x%00",
			policy: Policy{AllowFile: true},
			code:   failure.CodeURLInvalid,
			key:    "error.url.invalid",
		},
		{
			name: "empty",
			raw:  "",
			code: failure.CodeURLInvalid,
			key:  "error.url.invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.raw, tc.policy)

			if tc.code != "" {
				requireFailure(t, err, tc.code, tc.key)
				return
			}
			if err != nil {
				t.Errorf("Validate(%q) = %v", tc.raw, err)
			}
		})
	}
}
