package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"coldrelease/internal/recovery"
)

const usage = `Check a Linux recovery image offline using a trusted TUF kit.

Usage:
  coldrelease init   --kit DIR --state NEW_DIR
  coldrelease verify --state DIR --repo DIR [--repo DIR ...] [--minimum-sequence N]
  coldrelease status --state DIR
  coldrelease preflight --state DIR [--repo DIR ...]
  coldrelease manifest --project ID --sequence N --image FILE [--target NAME]
  coldrelease version

Set trusted system time before you verify.
Verify prints a JSON receipt on success. Install the image at the path it gives you.
Manifest prints unsigned JSON for your TUF publisher.
Preflight prints a JSON report and exits with 1 if a check fails.
`

var version = "development"

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			return 1
		}
		return 0
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	var state string
	var kit *string
	var repos []string
	var minimumSequence int64
	var project, image, target string
	var sequence int64
	if args[0] != "manifest" {
		flags.StringVar(&state, "state", "", "private recovery state directory")
	}
	switch args[0] {
	case "init":
		kit = flags.String("kit", "", "independently authenticated trust kit directory")
	case "verify", "preflight":
		flags.Func("repo", "local TUF repository directory (repeat in fallback order)", func(value string) error {
			if value == "" {
				return errors.New("provide a repository directory")
			}
			repos = append(repos, value)
			return nil
		})
		if args[0] == "verify" {
			flags.Int64Var(&minimumSequence, "minimum-sequence", 0, "additional release floor from the incident lead")
		}
	case "status":
	case "manifest":
		flags.StringVar(&project, "project", "", "project ID from the trust kit policy")
		flags.Int64Var(&sequence, "sequence", 0, "positive release sequence")
		flags.StringVar(&image, "image", "", "path to the finished recovery image")
		flags.StringVar(&target, "target", "", "target filename in TUF (defaults to the image basename)")
	default:
		fmt.Fprintf(stderr, "Unknown command %q\n%s", args[0], usage)
		return 2
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 ||
		(args[0] != "manifest" && state == "") ||
		(kit != nil && *kit == "") ||
		(args[0] == "verify" && len(repos) == 0) ||
		(args[0] == "manifest" && (project == "" || image == "" || sequence == 0)) {
		fmt.Fprint(stderr, usage)
		return 2
	}

	var result any
	var err error
	exitCode := 0
	switch args[0] {
	case "init":
		err = recovery.Init(*kit, state)
		result = map[string]string{"state": state}
	case "verify":
		result, err = recovery.VerifyMirrors(state, repos, minimumSequence, func(repo string, err error) {
			fmt.Fprintf(stderr, "coldrelease: repository %q rejected: %v. Trying next repository.\n", repo, err)
		})
	case "status":
		result, err = recovery.Inspect(state)
	case "preflight":
		var report recovery.PreflightReport
		report, err = recovery.Preflight(state, repos)
		result = report
		if !report.ChecksPassed {
			exitCode = 1
		}
	case "manifest":
		result, err = recovery.DescribeImage(project, sequence, image, target)
	}
	if err == nil {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(result)
	}
	if err != nil {
		fmt.Fprintf(stderr, "coldrelease: %v\n", err)
		return 1
	}
	return exitCode
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
