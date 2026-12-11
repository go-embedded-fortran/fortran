package main

import (
	"strings"
	"testing"
)

func TestRunRateDiff(t *testing.T) {
	const d = "testdata/rrdiff/"
	for _, tc := range []struct {
		name     string
		args     []string
		code     int
		out, err []string
	}{
		{"transitions, none left", []string{d + "old.tsv", d + "new_ok.tsv"}, 0,
			[]string{"read 6 and 6 files\n",
				"differs -> differs", // never printed: unchanged
				"only in NEW: 1\n  fresh.f90\n", "only in OLD: 1\n  gone.f90\n",
				"refused-by-us -> differs: 1\n  b.f90\n", "refused-by-us -> identical: 1\n  a.f90\n",
				"none left identical\n"}, nil},
		{"left identical", []string{d + "old.tsv", d + "new_left.tsv"}, 1,
			[]string{"identical -> differs: 1\n  c.f90\n", "identical -> refused-by-us: 1\n  gone.f90\n",
				"left identical: 2\n  c.f90\n  gone.f90\n"}, nil},
		{"malformed", []string{d + "old.tsv", d + "malformed.tsv"}, 2, nil, []string{"malformed.tsv:2:"}},
		{"duplicate", []string{d + "dup.tsv", d + "old.tsv"}, 2, nil, []string{"dup.tsv:2: duplicate file \"a.f90\""}},
		{"missing file", []string{d + "old.tsv", d + "nosuch.tsv"}, 2, nil, []string{"nosuch.tsv"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errs, err := exec(t, append([]string{"run-rate-diff"}, tc.args...)...)
			code := 0
			if e, ok := err.(exitCode); ok {
				code = int(e)
			} else if err != nil {
				t.Fatalf("unexpected error %v", err)
			}
			if code != tc.code {
				t.Fatalf("exit %d, want %d\n%s%s", code, tc.code, out, errs)
			}
			for _, w := range tc.out {
				has := strings.Contains(out, w)
				if w == "differs -> differs" {
					has = !has
				}
				if !has {
					t.Errorf("stdout lacks %q:\n%s", w, out)
				}
			}
			for _, w := range tc.err {
				if !strings.Contains(errs, w) {
					t.Errorf("stderr lacks %q:\n%s", w, errs)
				}
			}
		})
	}
}

func TestRunRateDiffOrder(t *testing.T) {
	out, _, _ := exec(t, "run-rate-diff", "testdata/rrdiff/old.tsv", "testdata/rrdiff/new_ok.tsv")
	i, j := strings.Index(out, "only in NEW"), strings.Index(out, "refused-by-us -> differs")
	if i < 0 || j < 0 || i > j || strings.Index(out, "refused-by-us -> differs") > strings.Index(out, "refused-by-us -> identical") {
		t.Fatalf("blocks not ordered by transition name:\n%s", out)
	}
}

func TestRunRateDiffArgs(t *testing.T) {
	if _, _, err := exec(t, "run-rate-diff", "one.tsv"); err == nil {
		t.Fatal("one argument accepted")
	}
}
