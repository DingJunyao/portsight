package app

import "testing"

func TestDecideMode(t *testing.T) {
	cases := []struct {
		args    []string
		want    Mode
		wantSub string
	}{
		{nil, ModeGUI, ""},
		{[]string{"gui"}, ModeGUI, ""},
		{[]string{"--version"}, ModeVersion, ""},
		{[]string{"-v"}, ModeVersion, ""},
		{[]string{"version"}, ModeVersion, ""},
		{[]string{"--help"}, ModeHelp, ""},
		{[]string{"-h"}, ModeHelp, ""},
		{[]string{"list"}, ModeCLI, "list"},
		{[]string{"list", "8080"}, ModeCLI, "list"},
		{[]string{"kill", "8080"}, ModeCLI, "kill"},
		{[]string{"info", "8080"}, ModeCLI, "info"},
		{[]string{"bogus"}, ModeUnknown, "bogus"},
	}
	for _, c := range cases {
		got, sub := DecideMode(c.args)
		if got != c.want || sub != c.wantSub {
			t.Errorf("DecideMode(%v) = (%v, %q), want (%v, %q)", c.args, got, sub, c.want, c.wantSub)
		}
	}
}
