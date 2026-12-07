package gobble

import (
	"errors"
	"strings"
	"testing"
)

// GS22 (R10): no error text built after a show_code holds its URL or code:
// E-refused and E-nocode never quote a step, and E-failed withholds gobble's
// message when it holds either, trimmed and only when not empty (0074 D29).
func TestDeviceErrorTextsHoldNoURLOrCode(t *testing.T) {
	const url, code = "https://example.invalid/device", "ABCD-1234"
	for name, err := range map[string]error{
		"a failed message quoting the code": failedError("denied", "the code "+code+" was refused", url, code),
		"a failed message quoting the URL":  failedError("denied", "open "+url+" again", url, code),
		"a padded withheld value":           failedError("denied", "the code "+code+" was refused", "  "+code+"  "),
		"a refusal":                         refusedError("showed a second device code"),
		"no code":                           noCodeError([]byte("stderr text\n"), errors.New("exit status 3"), false),
	} {
		if s := err.Error(); strings.Contains(s, url) || strings.Contains(s, code) {
			t.Errorf("[GS22,GK3] %s: the text holds the URL or the code: %q", name, s)
		}
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"a message that holds neither is kept", failedError("denied", "The sign-in was refused.", url, code), "denied: The sign-in was refused."},
		{"a withheld message is the kind alone", failedError("denied", "the code "+code+" was refused", code), "denied"},
		{"an empty kind is failed", failedError("", "", code), "failed"},
		{"a blank withheld value withholds nothing", failedError("auth", "nope", "   ", ""), "auth: nope"},
		{"E-refused", refusedError("showed a second device code"), "gobble's device sign-in showed a second device code"},
		{"E-nocode, exit 0", noCodeError([]byte("ignored\n"), nil, true), "gobble's sign-in ended before it showed a device code"},
		{"E-nocode, stderr", noCodeError([]byte("a\nlast line\n"), errors.New("exit status 3"), false), "gobble's sign-in ended before it showed a device code: last line"},
		{"E-nocode, no stderr", noCodeError(nil, errors.New("exit status 3"), false), "gobble's sign-in ended before it showed a device code: exit status 3"},
	} {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("[GS22,GK3] %s: text = %q, want %q", tc.name, got, tc.want)
		}
	}
}
