// Command sandboxctl prepares and checks the ctx-sandbox Unity project for
// tools/sandbox/run.ps1. It never runs Unity.
//
//	sandboxctl derive    -sandbox DIR            damaged copies under Broken/
//	sandboxctl roundtrip -sandbox DIR -run-id ID  unity-ctx writes for Unity to check
//	sandboxctl verify    -sandbox DIR -run-id ID  run reports, GUIDs, privacy, input hashes
//	sandboxctl privacy   -sandbox DIR            privacy scan of what a run commits
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: sandboxctl derive|roundtrip|verify|privacy -sandbox DIR [-run-id ID]")
		return 2
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	sandbox := flags.String("sandbox", "ctx-sandbox", "the ctx-sandbox Unity project")
	runID := flags.String("run-id", "", "the run id run.ps1 passed to Unity")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	var err error
	switch command {
	case "derive":
		err = derive(*sandbox, stdout)
	case "roundtrip":
		err = requireRunID(*runID)
		if err == nil {
			err = roundTrip(*sandbox, *runID, stdout)
		}
	case "verify":
		err = requireRunID(*runID)
		if err == nil {
			err = verify(*sandbox, *runID, stdout)
		}
	case "privacy":
		err = privacy(*sandbox, stdout)
	default:
		_, _ = fmt.Fprintf(stderr, "sandboxctl: unknown command %q\n", command)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ERROR %s: %v\n", command, err)
		return 1
	}
	return 0
}

func requireRunID(id string) error {
	if id == "" {
		return fmt.Errorf("-run-id is required")
	}
	return nil
}
