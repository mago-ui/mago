package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{args: nil, code: 2, stderr: "Usage:"},
		{args: []string{"version"}, code: 0, stdout: "mago "},
		{args: []string{"help"}, code: 0, stdout: "Usage:"},
		{args: []string{"build"}, code: 1, stderr: "not implemented"},
		{args: []string{"new"}, code: 2, stderr: "Usage: mago new"},
		{args: []string{"bogus"}, code: 2, stderr: `unknown command "bogus"`},
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		code := run(tt.args, &out, &errOut)
		if code != tt.code {
			t.Errorf("run(%q) = %d, want %d", tt.args, code, tt.code)
		}
		if !strings.Contains(out.String(), tt.stdout) {
			t.Errorf("run(%q) stdout = %q, want it to contain %q", tt.args, out.String(), tt.stdout)
		}
		if !strings.Contains(errOut.String(), tt.stderr) {
			t.Errorf("run(%q) stderr = %q, want it to contain %q", tt.args, errOut.String(), tt.stderr)
		}
	}
}
