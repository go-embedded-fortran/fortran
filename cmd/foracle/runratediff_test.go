package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
			[]string{"identical -> differs: 1\n  c.f90\n", "skipped -> refused-by-us: 1\n  gone.f90\n",
				"left identical: 1\n  c.f90\n"}, nil},
		{"identical -> absent", []string{d + "old.tsv", d + "new_absent.tsv"}, 1,
			[]string{"identical -> absent: 1\n  c.f90\n", "left identical: 1\n  c.f90\n"}, nil},
		{"empty NEW", []string{d + "old.tsv", d + "empty.tsv"}, 2, nil, []string{"empty.tsv: no file read"}},
		{"empty OLD", []string{d + "empty.tsv", d + "old.tsv"}, 2, nil, []string{"empty.tsv: no file read"}},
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
			if strings.Contains(errs, "Error:") {
				t.Errorf("stderr carries cobra's echo of the exit status:\n%s", errs)
			}
			for _, w := range tc.err {
				if !strings.Contains(errs, w) {
					t.Errorf("stderr lacks %q:\n%s", w, errs)
				}
			}
		})
	}
}

func TestReadRunRateErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"unknown class", "a.f90\tbogus\tx\n", "t.tsv:1: unknown class \"bogus\""},
		{"empty path", "\tidentical\tx\n", "t.tsv:1: want path"},
		{"two fields", "a.f90\tidentical\n", "t.tsv:1: want path"},
		{"line 2", "a.f90\tidentical\tx\n\n", "t.tsv:2: want path"},
		{"line too long", "a.f90\tidentical\t" + strings.Repeat("x", 17<<20) + "\n", "t.tsv: bufio.Scanner: token too long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "t.tsv")
			if err := os.WriteFile(f, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := readRunRate(f)
			if err == nil || !strings.Contains(strings.ReplaceAll(err.Error(), filepath.Dir(f)+"/", ""), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	m, err := readRunRate("testdata/rrdiff/nosuch.tsv")
	if m != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%v %v", m, err)
	}
	f := filepath.Join(t.TempDir(), "t.tsv")
	if err := os.WriteFile(f, []byte("a.f90\tdiffers\tnote\twith tab\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err := readRunRate(f); err != nil || m["a.f90"] != "differs" {
		t.Fatalf("%v %v", m, err)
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
	for _, args := range [][]string{{"run-rate-diff", "testdata/rrdiff/old.tsv", "testdata/rrdiff/new_ok.tsv", "testdata/rrdiff/new_ok.tsv"}, {"run-rate-diff", "one.tsv"}, {"run-rate-diff"}, {"run-rate-diff", "--bogus", "testdata/rrdiff/old.tsv", "testdata/rrdiff/new_ok.tsv"}} {
		_, errs, err := exec(t, args...)
		if e, ok := err.(exitCode); !ok || e != 2 {
			t.Fatalf("%v: err = %v, want exit 2", args, err)
		}
		if !strings.Contains(errs, "foracle run-rate-diff:") {
			t.Errorf("%v: stderr lacks the message: %q", args, errs)
		}
		if strings.Contains(errs, "Error:") {
			t.Errorf("%v: stderr carries cobra's echo of the exit status: %q", args, errs)
		}
	}
}
