// Command mago is the Mago command-line tool: new, run, build, ship, doctor.
//
// new creates a project, run runs it with hot reload, build builds and
// packages it and doctor checks the computer; ship comes with the steps
// of docs/implementation-plan.md.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `Usage: mago <command>

Commands:
  new      create a project
  run      run with hot reload
  build    build and package the program
  ship     sign and publish (not implemented yet)
  doctor   check what the computer and the project need
  version  print version information
  help     show this help
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version", "-version", "--version":
		fmt.Fprintf(stdout, "mago %s %s %s/%s\n", version(), runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return 0
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "new":
		return cmdNew(args[1:], stdout, stderr)
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "build":
		return cmdBuild(args[1:], stdout, stderr)
	case "doctor":
		return cmdDoctor(args[1:], stdout, stderr)
	case "ship":
		fmt.Fprintf(stderr, "mago %s: not implemented yet\n", args[0])
		return 1
	default:
		fmt.Fprintf(stderr, "mago: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
