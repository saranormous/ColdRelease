// coldrelease-inventory is an offline reporting tool, separate from the verifier.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"coldrelease/internal/inventory"
)

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("coldrelease-inventory", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: coldrelease-inventory --config FILE [--format json|workbook-csv]")
		fmt.Fprintln(stderr, "Read local crypto reports and drill receipts. Write JSON or CSV to stdout.")
	}
	config := flags.String("config", "", "inventory configuration JSON")
	format := flags.String("format", "json", "output format")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *config == "" || (*format != "json" && *format != "workbook-csv") {
		flags.Usage()
		return 2
	}
	report, err := inventory.Load(*config)
	if err == nil {
		switch *format {
		case "json":
			encoder := json.NewEncoder(stdout)
			encoder.SetIndent("", "  ")
			err = encoder.Encode(report)
		case "workbook-csv":
			err = inventory.WriteWorkbookCSV(stdout, report)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "coldrelease-inventory: %v\n", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
