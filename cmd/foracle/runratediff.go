package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// readRunRate reads a file written by `foracle run-rate --out`: one line per
// file, "path<TAB>class<TAB>note". A malformed line, an unknown class or a
// repeated path is an error naming file:line, never skipped.
func readRunRate(name string) (map[string]string, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	classes := map[string]bool{"identical": true, "both-failed": true, "differs": true, "refused-by-us": true, "gfortran-failed": true, "skipped": true}
	first := map[string]int{}
	m := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSuffix(sc.Text(), "\r")
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 || parts[0] == "" {
			return nil, fmt.Errorf("%s:%d: want path<TAB>class<TAB>note, got %q", name, n, line)
		}
		if !classes[parts[1]] {
			return nil, fmt.Errorf("%s:%d: unknown class %q", name, n, parts[1])
		}
		if p, dup := first[parts[0]]; dup {
			return nil, fmt.Errorf("%s:%d: duplicate file %q (first at line %d)", name, n, parts[0], p)
		}
		first[parts[0]] = n
		m[parts[0]] = parts[1]
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return m, nil
}

// diffRunRate writes the report and returns the files that left identical.
func diffRunRate(w io.Writer, oldM, newM map[string]string) []string {
	fmt.Fprintf(w, "read %d and %d files\n", len(oldM), len(newM))
	groups := map[string][]string{}
	var left []string
	for f, oc := range oldM {
		nc, ok := newM[f]
		if !ok {
			if oc == "identical" {
				groups["identical -> absent"] = append(groups["identical -> absent"], f)
				left = append(left, f)
			} else {
				groups["only in OLD"] = append(groups["only in OLD"], f)
			}
			continue
		}
		if oc == nc {
			continue
		}
		k := oc + " -> " + nc
		groups[k] = append(groups[k], f)
		if oc == "identical" {
			left = append(left, f)
		}
	}
	for f := range newM {
		if _, ok := oldM[f]; !ok {
			groups["only in NEW"] = append(groups["only in NEW"], f)
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fs := groups[k]
		sort.Strings(fs)
		fmt.Fprintf(w, "%s: %d\n", k, len(fs))
		for _, f := range fs {
			fmt.Fprintf(w, "  %s\n", f)
		}
	}
	sort.Strings(left)
	if len(left) == 0 {
		fmt.Fprintln(w, "none left identical")
	} else {
		fmt.Fprintf(w, "left identical: %d\n", len(left))
		for _, f := range left {
			fmt.Fprintf(w, "  %s\n", f)
		}
	}
	return left
}

// readSide reads one side and refuses an empty one: a side that read nothing
// is not a result.
func readSide(name string) (map[string]string, error) {
	m, err := readRunRate(name)
	if err == nil && len(m) == 0 {
		return nil, fmt.Errorf("%s: no file read: an empty side is not a result", name)
	}
	return m, err
}

func runRateDiffCmd() *cobra.Command {
	c := &cobra.Command{
		Use: "run-rate-diff OLD.tsv NEW.tsv",
		// The command prints its own message; the exit status is carried by
		// exitCode, which cobra would otherwise echo as "Error: exit status N".
		SilenceErrors: true,
		Short:         "compare two run-rate --out files by file name: one block per class transition; exit 1 if a file left identical, 2 on a read or parse error",
		Long: `Compares two files written by "run-rate --out". Files are keyed by path, not
by position. Prints "read N and M files", then one block per (old class ->
new class) transition with the sorted files, ordered by transition name, then
the files present on one side only ("only in OLD", "only in NEW"), then
"left identical: K" with the files, or "none left identical". A file identical
in OLD and absent from NEW counts as left identical ("identical -> absent").

Exit status: 0 if no file left identical, 1 if some did (the regression
signal, so a script can gate on it), 2 on a usage error or a read or parse
error: wrong argument count, an unknown flag, an empty file (a side that read nothing is not a
result), a malformed line, an unknown class or a repeated path (named
file:line).`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(2)(cmd, args); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "foracle run-rate-diff:", err)
				return exitCode(2)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			oldM, err := readSide(args[0])
			if err == nil {
				var newM map[string]string
				if newM, err = readSide(args[1]); err == nil {
					if left := diffRunRate(cmd.OutOrStdout(), oldM, newM); len(left) > 0 {
						return exitCode(1)
					}
					return nil
				}
			}
			if err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "foracle run-rate-diff:", err)
				return exitCode(2)
			}
			return nil
		},
	}
	// A flag error is a usage error: with SilenceErrors cobra would print
	// nothing and exit 1, the "left identical" signal.
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		fmt.Fprintln(cmd.ErrOrStderr(), "foracle run-rate-diff:", err)
		return exitCode(2)
	})
	return c
}
