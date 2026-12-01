package main

import "testing"

func TestParseApplyUpdateArgs(t *testing.T) {
	d, r, ok := parseApplyUpdateArgs([]string{"x.exe", "--apply-update", `C:\a b\app.exe`, `C:\t\r.txt`})
	if !ok || d != `C:\a b\app.exe` || r != `C:\t\r.txt` {
		t.Fatalf("%q %q %v", d, r, ok)
	}
	for _, bad := range [][]string{
		{"x.exe"}, {"x.exe", "mcp"}, {"x.exe", "--apply-update"},
		{"x.exe", "--apply-update", "a"}, {"x.exe", "--apply-update", "", "b"},
		{"x.exe", "--apply-update", "a", "b", "c"}, {"x.exe", "--otro", "a", "b"},
	} {
		if _, _, ok := parseApplyUpdateArgs(bad); ok {
			t.Fatalf("no debía aceptar %v", bad)
		}
	}
}
