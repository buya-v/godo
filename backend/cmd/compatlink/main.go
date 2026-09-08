// Command compatlink validates that implementation tasks and pull requests
// reference capability IDs from the compatibility ledger.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/compatlink"
)

const usage = `usage: compatlink <command> [flags]

commands:
  list                 print every capability ID in the ledger
  check [file ...]     validate capability references in files ("-" = stdin)

flags:
  --ledger <path>      path to MATRIX.md (default: docs/compatibility/MATRIX.md
                       relative to the repository root)
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "compatlink:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("missing command")
	}

	command := args[0]
	rest := args[1:]

	ledger := ""
	var files []string
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "--ledger" && i+1 < len(rest):
			ledger = rest[i+1]
			i++
		case strings.HasPrefix(arg, "--ledger="):
			ledger = strings.TrimPrefix(arg, "--ledger=")
		default:
			files = append(files, arg)
		}
	}

	ledgerPath, err := resolveLedger(ledger)
	if err != nil {
		return err
	}

	switch command {
	case "list":
		return list(stdout, ledgerPath)
	case "check":
		return check(stdout, ledgerPath, files)
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", command)
	}
}

func resolveLedger(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "docs", "compatibility", "MATRIX.md")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("could not locate docs/compatibility/MATRIX.md; pass --ledger")
}

func list(stdout io.Writer, ledgerPath string) error {
	ids, err := compatlink.ExtractIDs(ledgerPath)
	if err != nil {
		return err
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		fmt.Fprintln(stdout, id)
	}
	return nil
}

func check(stdout io.Writer, ledgerPath string, files []string) error {
	ids, err := compatlink.ExtractIDs(ledgerPath)
	if err != nil {
		return err
	}

	sources := files
	if len(sources) == 0 {
		sources = []string{"-"}
	}

	failed := false
	for _, source := range sources {
		var body []byte
		if source == "-" {
			body, err = io.ReadAll(os.Stdin)
		} else {
			body, err = os.ReadFile(source)
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", source, err)
		}

		refs, invalid, missing := compatlink.Check(string(body), ids)
		switch {
		case missing:
			fmt.Fprintf(stdout, "%s: FAIL (no capability ID reference)\n", source)
			failed = true
		case len(invalid) > 0:
			fmt.Fprintf(stdout, "%s: FAIL (unknown capability IDs: %s)\n", source, strings.Join(invalid, ", "))
			failed = true
		default:
			fmt.Fprintf(stdout, "%s: ok (%s)\n", source, strings.Join(refs, ", "))
		}
	}

	if failed {
		return fmt.Errorf("one or more sources are missing or reference unknown capability IDs")
	}
	return nil
}
