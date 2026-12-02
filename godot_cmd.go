package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/brohd11/godot-gdsh-cli/gdshcmd"
)

const godotUsage = `Usage: gdsh godot [<godot args>...]  invoke the enclosing project's Godot (bare: run the project)
       gdsh godot --path           print the selected Godot executable, without running it
       gdsh godot list             list registered versions and executable paths, even outside a project

Godot runs in the foreground with --path <project>; Ctrl-C stops it.
A sole --path prints only the executable. Quote it in shell substitutions:
  "$(gdsh godot --path)" my-commands
Use a leading -- to bypass wrapper parsing: gdsh godot -- --help shows Godot's help.
An explicit --path <dir> passes through to Godot. Register binaries with gdsh register.
`

// godotCmd is CLI-only: the shared gdshcmd verbs manage command roots, not executables.
func godotCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--" {
		return launchGodot(args[1:], false, stdout, stderr)
	}
	if isHelp(args) {
		fmt.Fprint(stdout, godotUsage)
		return 0
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, "gdsh:", err)
		return 1
	}
	if len(args) > 0 && args[0] == "list" {
		if len(args) != 1 {
			return fail(errors.New("godot list takes no arguments"))
		}
		if err := listGodot(stdout); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) == 1 && args[0] == "--path" {
		project, err := gdshcmd.FindProject("")
		if err != nil {
			return fail(err)
		}
		godot, err := findGodot(project)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintln(stdout, godot)
		return 0
	}
	return launchGodot(args, false, stdout, stderr)
}

// listGodot lists recorded entries in registry order, without probing their executables.
func listGodot(stdout io.Writer) error {
	registry, err := registryPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(registry)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, path, ok := strings.Cut(strings.TrimRight(line, "\r"), ": ")
		if ok && strings.HasPrefix(key, "godot-") && path != "" {
			if _, err := fmt.Fprintf(stdout, "%s: %s\n", key, path); err != nil {
				return err
			}
		}
	}
	return nil
}
