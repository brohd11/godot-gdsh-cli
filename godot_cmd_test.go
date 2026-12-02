package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGodotPath(t *testing.T) {
	dir, home := project(t, `"4.4", "C#"`)
	sub := filepath.Join(dir, "sub", "deeper")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	if out, errOut, code := gdsh(t, "godot", "--path"); code != 1 || out != "" || !strings.Contains(errOut, "no Godot 4.4 registered") {
		t.Fatalf("missing registration: %d %q %q", code, out, errOut)
	}
	registry := filepath.Join(home, registryFile)
	for _, entry := range []struct{ key, path string }{
		{"godot-4.4.1", "/plain"},
		{"godot-4.4.1-mono", "/Godot Mono/Godot"},
		{"godot-4.5.0-mono", "/wrong-version"},
	} {
		if err := upsert(registry, entry.key, entry.path); err != nil {
			t.Fatal(err)
		}
	}
	// Nonexistent paths still print successfully: querying never starts the executable.
	if out, errOut, code := gdsh(t, "godot", "--path"); code != 0 || out != "/Godot Mono/Godot\n" || errOut != "" {
		t.Errorf("registered selection: %d %q %q", code, out, errOut)
	}
	t.Setenv("GODOT", "/Environment Godot/Godot")
	if out, errOut, code := gdsh(t, "godot", "--path"); code != 0 || out != "/Environment Godot/Godot\n" || errOut != "" {
		t.Errorf("environment override: %d %q %q", code, out, errOut)
	}
	t.Chdir(t.TempDir())
	if out, errOut, code := gdsh(t, "godot", "--path"); code != 1 || out != "" || !strings.Contains(errOut, "no project.godot") {
		t.Errorf("outside a project: %d %q %q", code, out, errOut)
	}
}

func TestGodotList(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GDSH_HOME", home)
	t.Setenv("GODOT", "/not-a-registration")
	t.Chdir(t.TempDir())
	registry := filepath.Join(home, registryFile)
	if out, errOut, code := gdsh(t, "godot", "list"); code != 0 || out != "" || errOut != "" {
		t.Fatalf("missing registry: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(registry); !os.IsNotExist(err) {
		t.Fatalf("listing created a registry: %v", err)
	}
	for _, data := range []string{"", "godot-4.5.0-mono: /missing Godot/Godot\r\ngodot-4.4.1: C:\\Godot\\Godot.exe\r\n"} {
		if err := os.WriteFile(registry, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, errOut, code := gdsh(t, "godot", "list"); code != 0 || out != strings.ReplaceAll(data, "\r\n", "\n") || errOut != "" {
			t.Errorf("list: %d %q %q", code, out, errOut)
		}
		if got, err := os.ReadFile(registry); err != nil || string(got) != data {
			t.Fatalf("listing changed the registry: %q %v", got, err)
		}
	}
	if out, errOut, code := gdsh(t, "godot", "list", "extra"); code != 1 || out != "" || !strings.Contains(errOut, "takes no arguments") {
		t.Errorf("list arguments: %d %q %q", code, out, errOut)
	}
	// A directory in place of the registry is a portable read error, unlike chmod under root.
	if err := os.Remove(registry); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(registry, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code := gdsh(t, "godot", "list"); code != 1 || out != "" || !strings.Contains(errOut, registryFile) {
		t.Errorf("unreadable registry: %d %q %q", code, out, errOut)
	}
}

func TestGodotHelp(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, flag := range []string{"-h", "--help"} {
		if out, errOut, code := gdsh(t, "godot", flag); code != 0 || errOut != "" || !strings.Contains(out, "gdsh godot list") || !strings.Contains(out, `"$(gdsh godot --path)"`) {
			t.Errorf("%s: %d %q %q", flag, code, out, errOut)
		}
	}
	if out, _, code := gdsh(t, "--help"); code != 0 || !strings.Contains(out, "gdsh godot [") || !strings.Contains(out, "gdsh godot --path") || !strings.Contains(out, "gdsh godot list") {
		t.Errorf("top-level help: %d %q", code, out)
	}
}

func TestGodotLaunch(t *testing.T) {
	dir, _ := project(t, `"4.4"`)
	if out, errOut, code := gdsh(t, "godot"); code != 1 || out != "" || !strings.Contains(errOut, "gdsh register") {
		t.Errorf("missing registration: %d %q %q", code, out, errOut)
	}
	launcher := fakeLauncher(t)
	// Exercise an executable path containing spaces as well as arguments containing spaces.
	spaced := filepath.Join(filepath.Dir(launcher), "Godot With Spaces")
	if err := os.Rename(launcher, spaced); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GODOT", spaced)
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_ARGS", argsFile)
	t.Setenv("FAKE_EXIT", "4")
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{name: "bare"},
		{name: "arguments", args: []string{"--headless", "my commands", "--", "two words"}, want: []string{"--headless", "my commands", "--", "two words"}},
		{name: "engine help", args: []string{"--", "--help"}, want: []string{"--help"}},
		{name: "escaped query", args: []string{"--", "--path"}, want: []string{"--path"}},
		{name: "escaped list", args: []string{"--", "list"}, want: []string{"list"}},
		{name: "explicit path", args: []string{"--path", "other project"}, want: []string{"--path", "other project"}},
		{name: "bare escape", args: []string{"--"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errOut, code := gdsh(t, append([]string{"godot"}, tc.args...)...)
			if code != 4 || out != "game output\n" || errOut != "" {
				t.Fatalf("launch: %d %q %q", code, out, errOut)
			}
			want := strings.Join(append([]string{"--path", dir}, tc.want...), "\n") + "\n"
			if data, err := os.ReadFile(argsFile); err != nil || string(data) != want {
				t.Errorf("arguments: %q %v, want %q", data, err, want)
			}
		})
	}
	t.Chdir(t.TempDir())
	if out, errOut, code := gdsh(t, "godot"); code != 1 || out != "" || !strings.Contains(errOut, "no project.godot") {
		t.Errorf("outside a project: %d %q %q", code, out, errOut)
	}
}
