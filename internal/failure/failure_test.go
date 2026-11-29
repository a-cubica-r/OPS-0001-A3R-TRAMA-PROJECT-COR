package failure

import (
	"errors"
	"fmt"
	"testing"
)

func TestNew(t *testing.T) {
	params := map[string]string{"action": ":foo"}
	err := New(CodeCLIUnknownAction, "error.cli.unknown_action", params)

	if err.Code != CodeCLIUnknownAction {
		t.Errorf("Code = %q, want %q", err.Code, CodeCLIUnknownAction)
	}
	if err.Key != "error.cli.unknown_action" {
		t.Errorf("Key = %q, want %q", err.Key, "error.cli.unknown_action")
	}
	if err.Params["action"] != ":foo" {
		t.Errorf("Params[action] = %q, want %q", err.Params["action"], ":foo")
	}
	if got := err.Error(); got != CodeCLIUnknownAction {
		t.Errorf("Error() = %q, want the code %q", got, CodeCLIUnknownAction)
	}
}

func TestErrorFallsBackToKey(t *testing.T) {
	err := &Error{Key: "error.cli.unknown_subject"}
	if got := err.Error(); got != err.Key {
		t.Errorf("Error() = %q, want the key %q", got, err.Key)
	}
}

func TestIs(t *testing.T) {
	action := New(CodeCLIUnknownAction, "error.cli.unknown_action", nil)
	subject := New(CodeCLIUnknownSubject, "error.cli.unknown_subject", nil)

	cases := []struct {
		name string
		err  error
		code string
		want bool
	}{
		{"direct", action, CodeCLIUnknownAction, true},
		{"wrapped", fmt.Errorf("run: %w", action), CodeCLIUnknownAction, true},
		{"double wrapped", fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", action)), CodeCLIUnknownAction, true},
		{"wrapped other code", fmt.Errorf("run: %w", subject), CodeCLIUnknownAction, false},
		{"other code", action, CodeCLIUnknownSubject, false},
		{"plain error", errors.New("boom"), CodeCLIUnknownAction, false},
		{"nil error", nil, CodeCLIUnknownAction, false},
		{"typed nil", (*Error)(nil), CodeCLIUnknownAction, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Is(tc.err, tc.code); got != tc.want {
				t.Errorf("Is(%v, %q) = %t, want %t", tc.err, tc.code, got, tc.want)
			}
		})
	}
}
