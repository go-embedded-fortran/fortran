# fortran — Fortran for go-notebook cells, in pure Go

`github.com/go-embedded-fortran/fortran` is meant to become a Fortran
implementation written in Go (`CGO_ENABLED=0`), embedded in Go programs and run
in the browser through WebAssembly: it will back the ` ```fortran ` cells of
[go-notebook](https://github.com/go-notebook), as
[go-embedded-c/c](https://github.com/go-embedded-c/c) backs its C cells.

[Landing](https://go-embedded-fortran.github.io/) ·
[Documentation](https://go-embedded-fortran.github.io/docs/) ·
[Brand](https://github.com/go-embedded-fortran/brand) ·
[Organisation](https://github.com/go-embedded-fortran)

The plan is [go-scikit/roadmap `bib/fortran.md`](https://github.com/go-scikit/roadmap/blob/main/bib/fortran.md).
Every stage is checked against a reference, never against expectations written
by hand.

## Status

| milestone | contents | state |
|---|---|---|
| M0 oracle harness | `internal/oracle`, `cmd/foracle`, pinned gfortran 15.2.0, golden file, corpus runner, reference column of the gate | **done** |
| M1 front end, part 1 | lexer (free and fixed form, continuation, `include`), parser for the gate's kernels; **the §4.2 gate**, report published | in progress (syntax done) |
| M2 front end, part 2 | semantics to a typed tree, the v1 subset, cell splitter and session module | in progress: package `sema` (scopes, symbols, implicit typing, kinds, constants, expression typing, `use`, derived types: PR 1), the cell splitter, session module and go-notebook-facing analysis (PR 4), generic resolution, argument association, explicit-interface requirements and `intent` at calls (PR 2), shape conformance (PR 3), and `eval` consumes the typed tree; the playground side of the gate and the remaining semantics (see "Not yet") are open |
| M3 back end | as the gate decides: A = closure compiler over the typed tree, B = lowering to go-embedded-c's IR | planned |
| M4 runtime | I/O (ported from flang-rt), intrinsics on go-ndarray and go-fft | in progress: package `rt` (formatted and list-directed input and output, units, internal files; "The I/O runtime" below), and `eval`'s print and write run on it; the elemental intrinsics and the rest of the runtime are open |
| M5 notebook bridge | values table, `file:line` errors, cells on desktop and playground | in progress: `eval.Session` runs cells one after the other ("Running cells" below); go-notebook's `fcells` package links it; variables do not cross to other languages yet |
| M6 conformance | FCVS, gfortran.dg run tests, reference LAPACK built by our front end; performance table | planned |

There is no Fortran evaluator here yet: nothing in this repository executes
Fortran except the oracle's gfortran. The `syntax` package parses it (M1 part
1); the §4.2 gate (evaluator prototype and measurements) is the next pull
request.

## The I/O runtime (M4, part 1)

Package `rt` is the Fortran runtime's formatted and list-directed input and
output (bib/fortran.md §5 row 1), in pure Go, ported from LLVM flang-rt
(llvmorg-23.1.4, Apache-2.0 WITH LLVM-exception, see NOTICE and the headers of
the ported files) and made to print what **gfortran 15.2.0** prints, because
that is what a notebook's `print *` shows. `eval`'s `print` and `write` run on
it (units `*`, 6 and 0; a format is a character literal or `*`), and contender B
will call the same functions as host functions.

```go
tab := rt.NewTable(stdout, stderr, stdin, fsys) // units 6, 0, 5; fsys is read-only
u := tab.Get(6)
err := u.Write(rt.Spec{Format: "(F8.3,1X,ES12.4)", HasFormat: true},
    []rt.Val{rt.Real8(3.14159), rt.Real8(1e-5)}) // nil, or *rt.Error{Stat, Msg}
r := rt.NewInternalRead("  12 3.5 abc")            // read from a character variable
err = r.Read(rt.Spec{}, items)                     // list-directed; items updated in place
```

| | |
|---|---|
| edit descriptors | `I B O Z F E D EN ES G L A`; `EX` is implemented (flang-rt's) but off, because gfortran 15.2 refuses it (`rt.EnableEX`) |
| control | `X T TL TR / : kP S SP SS BN BZ RN RU RD RZ RC RP DC DP`, quoted strings and `nH`, repeat counts, nested groups, `*( )`, format reversion |
| list-directed | output as gfortran (field widths 12/20 for integers, `G16.9E2` and `G25.17E3` for reals, `(re,im)` right-justified, no separator between adjacent character values); input with `r*c`, null values, `/`, quoted strings, complex pairs |
| units | in-memory table (5, 6, 0), read-only files on an `fs.FS`, in-memory scratch files with rewind/backspace, internal files (scalar and array), `IOSTAT` values as libgfortran's (`-1`, `-2`, `5006`, `5010`, `5011`), non-advancing output |
| bounds | format length, nesting depth, repeat count, field width, digits, items per statement, record length and file size are refusals (`MaxFormatLen` … `DefaultRecLen`), asserted under a memory limit; `FuzzFormat` and `FuzzInput` (corpus in `rt/testdata/fuzz`) |

Float to decimal is correctly rounded: `TestDecimalAgainstBig` compares the
digits for the classic hard cases and 3000 random doubles, at 11 digit counts,
with `math/big`; `TestRoundingModesBracket` checks RU, RD, RZ and RC against the
exact expansion.

### Differential against gfortran 15.2.0

`rt/diff_test.go` and `rt/diffin_test.go` generate programs (formats × values,
including ±0, denormals, infinities, NaN, field overflow, huge widths, errors
with `iostat`), compile and run them with the pinned gfortran, and compare the
text byte for byte with rt's (reads go through internal files and print exact bit
patterns). Last run, 71 135 cases: **71 096 identical, 39 differing in
documented classes, 0 unexplained**.

| area | cases | identical | kept differences |
|---|---|---|---|
| REAL(8) and REAL(4), every real edit descriptor, widths, digits, kP, S, rounding modes, DC | 63 674 | 63 648 | 26: `EN` with many digits (REAL(4) with d ≥ 6 at a carry boundary, d ≥ 16): gfortran rounds to d+1 digits and pads with zeros |
| INTEGER, LOGICAL, CHARACTER, B/O/Z, mismatches | 4 063 | 4 063 | |
| control edit descriptors, reversion, T/TL/TR, format errors | 86 | 86 | |
| list-directed output (REAL, COMPLEX, mixed lists, 40-item lines) | 632 | 632 | |
| formatted and list-directed input | 2 576 | 2 563 | 13: BZ with an exponent letter or a lone sign (6), `;` without `DC` (1), a cut-short complex (6) |
| repeat counts `r*c` | 104 | 104 | |

The differences gfortran has from the standard (and from flang-rt) that rt
copies are listed in the package documentation (`go doc ./rt`): `F0.d` prints
`.50`, `E0.d` an E+000 exponent, `G8.1` of 0.95 is `1.`, `I5.8` is refused, `A`
and `L` accept integers, a repeat count cannot cross kinds on input, and so on.
`testdata/programs/formatted_output.f90` is reproduced on rt
(`TestGoldenFormattedOutput`); of the 14 golden programs, `eval` runs all 14 and
they are byte-identical to their goldens (stdout, stderr, exit status);
`TestGoldenPrograms` counts the runs and the refusals.

### Performance

A statement on a warm unit allocates nothing (0 allocations for `F`, `ES` and
list-directed writes, asserted by `TestAllocations`; formats are compiled once
and cached). Throughput against gfortran's own I/O is
`RT_PERF=1 go test ./rt -run TestPerfVsGfortran -v` (n writes into an internal
file, interleaved rounds, single core, gfortran -O2); it refuses to measure at a
one-minute load of 8 or more. **Not measured: load** (the machine was at 38 to 51
when this was written); no figure is claimed.

## The parser

`github.com/go-embedded-fortran/fortran/syntax` is a pure-Go (`CGO_ENABLED=0`)
lexer and recursive-descent parser producing a typed AST with byte offsets that
resolve to `file:line:col`. The package documentation cites the clauses of
F2018 (J3/18-007r1) that were read for it: 6.3.1 to 6.3.3 (source form, free
and fixed), 6.4 (`INCLUDE`), and 10.1.1 (operator precedence). The AST design
follows LFortran's `AST.asdl` (BSD-3, a design reference); its GLR grammar is not
ported.

```go
f, err := syntax.Parse("prog.f90", src, &syntax.Options{FS: includeFS})
// err is a syntax.ErrorList: "prog.f90:12:7: expected ')', found ','"
for _, u := range f.Units { ... }
fmt.Print(syntax.Print(f))   // canonical free-form source; parses back to the same AST
```

- **Source form** by extension (`.f .for .f77 .ftn` fixed, the rest free, as
  gfortran) or `Options.Form`. Free form: `&` continuation in both contexts,
  comments, `;`. Fixed form: columns 1-5 label, column 6 continuation, columns
  7-72, `C`, `*`, `!` comments, tabs, blanks insignificant (`DO 10 I = 1.10` is an
  assignment), FORMAT kept as text (Hollerith included).
- **`INCLUDE`** resolves through `Options.FS` only: with a nil FS every include
  is refused, the host file system is never read by default, absolute and `..`
  paths are refused, and an include of a file already being included is refused
  (F2018 6.4).
- **Names and keywords** are case-insensitive and normalised to lower case; the
  original spelling is kept in `Ident.Orig` for errors. There are no reserved
  words (`if = 1` is an assignment).
- **Literals**: kinds (`1.0d0`, `1.0_dp`, `1_8`), BOZ, strings with doubled
  quotes in both delimiters, `4_"text"`; operators `.eq.` and `==`, defined
  operators `.foo.`, `(/ ... /)` and `[...]`.
- **Constructs**: program, module, submodule (header), subroutine, function
  (prefixes, `result`, `bind`), interface blocks (generic, operator, abstract),
  `contains`, derived types with type-bound procedures, enumerations,
  declarations with attributes, kinds and initialisers, `implicit`, `use` with
  `only` and renames, `parameter`, `data`, `common`, `equivalence`, `namelist`,
  `entry`, `bind`; `if` (block, logical, arithmetic), `do` (counted, `while`,
  `concurrent`, labelled with shared terminal statement), `select case`, `select
  type`, `select rank`, `where`, `forall`, `associate`, `block`, `goto`
  (plain, computed, assigned), `assign`, `call`, `return`, `stop`, `error stop`,
  `print`/`read`/`write` and the other I/O statements, `allocate`, `deallocate`,
  `nullify`, array sections `a(1:n:2, :)`, implied do loops, pointer assignment.
- **Errors** are `file:line:col: message`, the parser recovers at the next
  statement and never panics. Bounds assert a refusal with an error: source
  bytes (also summed over includes, 16 MiB), nesting depth of constructs and of
  expressions (200), include depth (8), continuation lines of a statement (255,
  the standard's limit, F2018 6.3.2.6 and 6.3.3.5), tokens of a statement
  (262 144) and reported errors (50); `Options.Limits` changes them.
- **Tests**: a printer round trip (print, parse, same AST dump) on every file
  of `testdata/programs` and `testdata/gate` (19 files, all parse) and on a
  construct tour; golden AST dumps (`syntax/testdata/golden`, regenerate with
  `SYNTAX_UPDATE_GOLDEN=1`); three fuzz targets (`FuzzParseFree`,
  `FuzzParseFixed`, `FuzzLex`) whose corpus is committed in
  `syntax/testdata/fuzz` (seeded from the testdata and lexer edge cases; the
  fuzzers also check that a clean parse prints to source that parses to the same
  AST); bomb tests (deep nesting, huge sources, continuation and include
  bombs, a million errors) that assert a refusal under a soft memory limit, run
  in CI with `GOMEMLIMIT=256MiB` and `ulimit -v`.

### Parse rate on the corpora

`foracle parse-rate --dir D [--out report.tsv]` parses every `.f90 .f95 .f03 .f08
.f .for` file below D (a file's own directory is its include path) and runs
`gfortran -fsyntax-only` on the same file, giving the three classes of
bib §8: both accept, fail-only-ours (gfortran accepts, we refuse: a defect or a
documented gap), fail-gfortran-only and fail-both (many `gfortran.dg` files exist
to be refused, or fail semantic checks that a parser does not make). The
numbers below were taken on the pinned revisions with gfortran 15.2.0; the
per-file lines are the `--out` report, which CI uploads in the `corpora-oracle`
artefact, and `syntax/corpus_test.go` asserts the floors (`FORACLE_CORPORA`).

| corpus | files | we parse | gfortran accepts | both accept | fail-only-ours | fail-gfortran-only | fail-both |
|---|---|---|---|---|---|---|---|
| FCVS (`fcvs21_f95`) | 180 | 180 (100 %) | 179 | 179 | 0 | 1 | 0 |
| gcc `gfortran.fortran-torture` | 314 | 313 (99.7 %) | 313 | 312 | 1 | 1 | 0 |
| gcc `gfortran.dg` | 8 306 | 7 496 (90.2 %) | 6 096 | 5 973 | 123 | 1 523 | 687 |

Of the files gfortran accepts, the parser accepts 100 % of FCVS, 99.7 % of the
torture suite and 98.0 % of `gfortran.dg`. The 123 `gfortran.dg` files that
gfortran accepts and we refuse are, by first error: derived-type parameters (30,
excluded from v1, bib §1.1), DEC `parameter x = v` without parentheses and other
extensions (28), preprocessor remnants of `.F90` files (19, `#` lines are
skipped, not interpreted), `contains` followed by `module procedure` (17,
submodules are v1-excluded), coarray statements (7, v1-excluded), files with
more than 255 continuation lines (5, where gfortran is lenient and we apply the
standard's limit on purpose), Hollerith outside `FORMAT`, UTF-16/32 encodings,
and a few single files. LFortran's `integration_tests` were not parsed here
(CI runs them).

### Throughput against `gfortran -fsyntax-only`

`foracle parse-bench --dir D --gf-cache report.tsv` times `syntax.Parse` and
`gfortran -fsyntax-only` on the largest files both accept: one core, rounds
interleaved (our parse, then gfortran, for each file in each round), medians,
the process start of gfortran measured on an empty file and reported next to
the ratio, refused above 1-minute load 8. `go test -bench . ./syntax` gives MB/s
and allocations with `FORACLE_CORPORA` set.

**Not measured yet.** The development machine is shared and its 1-minute load
stayed between 10 and 100 during this work, above the fleet's limit of 8, so
`parse-bench` refused to run (as designed) and no throughput figure is
published rather than a loaded one. The gap to record is expected to be large
in our favour for the wrong reason (gfortran's time is mostly process start and
its middle end, which `-fsyntax-only` does not skip), so the table reports the
empty-file start time next to the ratio. A first unloaded run replaces this
paragraph. Allocation counts are exact under load: parsing the 19 testdata files
is 4 470 allocations (380 KB) per pass, and parsing the largest FCVS files
(86 to 118 KB of fixed form) 5 000 to 7 600 allocations (260 to 400 KB). For scale only, not a measurement: the 8 306 `gfortran.dg` files
parse in 0.6 s of wall time in `TestCorporaParseFloor` (reading, parsing and
resolving includes, several cores, load 10).

## The oracle

The reference is **gfortran 15.2.0** run natively (GCC `releases/gcc-15.2.0`): it
is the compiler LFortran's and llvm-test-suite's reference outputs are made
with. It is GPL and is only ever run as a program, never linked or ported (see
`NOTICE`). "Correct" means the same exit status and the same stdout and stderr
bytes, except where the output is processor-dependent (bib §8).

```
go install github.com/go-embedded-fortran/fortran/cmd/foracle@latest
export FORACLE_HOME=$HOME/foracle-home
foracle toolchain          # installs gfortran 15.2.0 into $FORACLE_HOME, no root
foracle version
foracle run prog.f90       # compile with the oracle, run, relay stdout/stderr/status
```

**How gfortran is obtained.** The bib does not settle it; the choice is the
conda-forge package `gfortran==15.2.0`, installed by a pinned **micromamba**
(one static binary per platform, release `2.10.0-0`, sha256 checked in
`internal/provision/provision.go`) into `$FORACLE_HOME/env`. Homebrew's gcc is
16.x, `apt` needs root, pkgx has no pinned build and building GCC takes an hour
per lane. macOS arm64 and Linux amd64 are supported; macOS needs the Xcode
command line tools (the driver links through the SDK). The packages are
verified by micromamba against the channel's checksums, and `foracle` itself
checks `gfortran --version` and refuses anything but 15.2.0
(`FORACLE_GFORTRAN` points at an existing gfortran instead; the same check
applies). Tests that need the toolchain skip cleanly without it
(`FORACLE_REQUIRE=1` turns the skip into a failure; CI sets it).

**flang 23.1.4** (the LLVM of the C oracle) is optional and Linux only:
`foracle toolchain --flang`, then `--flang` on `run` and `corpus`. The macOS
release has no flang. This path is written but not exercised by CI yet.

Programs are compiled with `-O0 -w -fno-backtrace` (goldens are always `-O0`;
`--opt` changes it elsewhere), the source form chosen by the extension as
gfortran does (`.f90` free, `.f` fixed). Runs are bounded: a wall-clock
timeout (10 s), a cap on stdout and stderr (1 MiB, the process is killed past
it), a fixed environment and an address-space limit (1 GiB, `RLIMIT_AS` applied
by a re-executed helper). The memory limit is enforced on Linux; **macOS accepts
`RLIMIT_AS` but does not enforce it**, so there it is a request, and
`Result.MemoryLimited` says which. There is no limit on Windows, where no oracle
is provisioned.

| command | what it does |
|---|---|
| `foracle golden` | regenerates `testdata/programs.golden` from the 14 programs in `testdata/programs/` |
| `foracle corpus --dir D` | compiles and runs every `.f90 .f95 .f03 .f08` (free form) and `.f .for` (fixed form) file below D; one line per file: path, outcome, exit status, detail |
| `foracle bench` | the reference column of the §4.2 gate: the four kernels of `testdata/gate/` (five programs: K3 as loops and as `matmul`) with gfortran `-O2`, 7 rounds, median and spread; refuses above 1-minute load 8 |
| `foracle gate [--smoke] [--wait-load D]` | the whole §4.2 gate: the contenders on the kernels, checksum bounds, the decision rule (see "The gate"); refuses above 1-minute load 8, or with `--wait-load` waits up to D and reruns a round the load spoiled |
| `foracle parse-rate --dir D` | parses every Fortran file below D with the `syntax` package and compares with `gfortran -fsyntax-only` (see "The parser") |
| `foracle parse-bench --dir D` | parse throughput against `gfortran -fsyntax-only` on the largest files both accept; refused above load 8 |
| `foracle sema-rate --dir D` | parses and analyses every file with `syntax` and `sema` and compares with `gfortran -fsyntax-only` (see "Semantic analysis") |
| `foracle run-rate --dir D` | runs every `dg-do run` file with `eval` and with gfortran and compares stdout, stderr and exit status (see "The execution differential") |
| `foracle run-rate-diff OLD.tsv NEW.tsv` | compares two `run-rate --out` files by file name: one block per class transition, files on one side only, then `left identical: K` or `none left identical`; a file identical in OLD and absent from NEW counts as left identical; exit 1 if a file left identical, 2 on a usage, read or parse error or an empty file |
| `foracle toolchain --home H [--flang]` | installs the pinned toolchain |
| `foracle version` | prints the pinned versions and whether the toolchain was found |

### The gate (bib §4.2)

`foracle gate` decides between (A) a pure-Go evaluator and (B) compiling to
wasm32. The decision rule is fixed in bib §4.2 and is implemented once, in
`internal/gate/rule.go`, with its thresholds (5, 2, 1.2) pinned by a test; the
tests of the rule are table-driven with the edge cases at exactly 5, 2 and 1.2.

| contender | what it is |
|---|---|
| **A** | package `eval` (**prototype**, the seed of M3-A): the `syntax` AST and its typed tree (`sema.Info`: every type, kind, rank, constant value and resolved name comes from the analyser, `eval` keeps only storage slots) compiled once into closures over typed slots (integer and real slots, no boxing in arithmetic); `real(8)` arrays of rank 1 and 2, column-major, bounds-checked; whole-array expressions and `matmul` are handed to go-ndarray v0.40.3. It accepts the gate kernels' language and, since M3-A part 1, the scalar kinds and control flow listed under "Not yet", and refuses the rest with a positioned error. |
| **B-near**, **B-upper** | the C transliterations in `testdata/gate/c/` (line for line, same checksums, same formulas) compiled by clang 23.1.4 to `wasm32-wasip1` at `-O0` and `-O2`, run on wazero v1.12.0 (the version go-embedded-c pins). The array kernels (`matmul`, `a = b*c + d`) call the Go library through a host import, so the operands are copied out of linear memory and the result back inside the timed region, as bib §4.2 says; the copy cost alone is reported next to it. |
| **gfortran** | 15.2.0 `-O2`, native: the reference. |
| **direct** | go-ndarray called straight from Go, no evaluator, no copy: the baseline of A's array kernels. |

The toolchain of B is go-embedded-c's oracle, which keeps its provisioning in
`internal` packages: this repository does not copy it, it asks the `coracle`
binary for it (`go install github.com/go-embedded-c/c/cmd/coracle@v0.2.1`,
then `CORACLE_HOME=<dir> coracle toolchain`) and only uses the layout it installs.

Every contender times its kernel with a clock around the kernel itself, one
core (`GOMAXPROCS=1`), in interleaved rounds (every kernel, every contender, in
each round; 7 rounds, median and spread). **A checksum out of its bound is a
failure, not a time.** The bound is stated in `internal/gate/kernel.go`: the
exact checksum is computed with `math/big` (`internal/gate/ref.go`; K3's by
the exact identity `sum(ab) = sum_k colsum_k(a) rowsum_k(b)` in rational
arithmetic), and a contender is within `1.01 * m * 2^-53 * exact`, `m` being
the number of rounding steps on the longest chain of the kernel (nonnegative
data, so the bound holds for any summation order, FMA or vectorisation: no
contender has to reproduce another's bits). A wrong C kernel is refused by a
test.

**Arrays and go-ndarray.** go-ndarray v0.40.3 is
row-major and cannot adopt a buffer (go-ndarray/ndarray#76, `Wrap`, open).
Contender A allocates every array through go-ndarray in the reversed shape (the
Fortran `a(n1,n2)` is the row-major `(n2,n1)` array) and indexes the array's own
storage (`ndarray.Data` returns it, not a copy), so **no copy is forced when an
array crosses to go-ndarray**, neither for `a = b*c + d` (written by `AddInto`)
nor for `matmul` (`c' = b' a'` on the reversed arrays). The one copy is the
result of `MatMul`, which go-ndarray allocates itself, into `c`'s storage:
n² elements, counted and printed (`A copied N elements`). Under B every array
crosses by copy, both ways.

**Home.** Only the desktop home is implemented: the playground (headless
Chromium, timed inside the page) needs a browser lane that does not exist yet.
The rule needs both homes to pick A, so **with the desktop alone it can only
answer B or "A first"**; the output says so. The browser lane is
[#5](https://github.com/go-embedded-fortran/fortran/issues/5).

`foracle gate --smoke` runs tiny sizes for correctness only, prints no time and
no verdict, and is what CI runs (`gate-smoke`, linux and macOS): a shared runner
is never at a load the gate accepts.

On a shared host, `foracle gate --wait-load 8h` waits for the load instead of
refusing: it polls every 30 s, keeps a round only if the load is at or below 8
before and after it, discards and reruns a round that ends above it (at most 3
times the rounds asked for), and gives up after the stated total wait. The
report prints the load samples bounding the kept rounds, the rounds discarded
and the time spent waiting.

**Figures (2026-11-15, v0.21.0, `foracle gate --wait-load 14h`, built from a
clean checkout of the tag, 5e97af5).** Desktop darwin/arm64, one core, 7
interleaved rounds; every kept round is bounded by 1-minute load samples between
7.1 and 8.0 (`7.6 8.0 7.3 7.1 7.6 7.7 7.6 7.3 7.2 7.6 7.4`); 3 rounds were
discarded for load after 3 h 12 min of waiting. Seconds, median and spread
(max-min):

| kernel | A | B-near | B-upper | gfortran -O2 | direct go-ndarray |
|---|---|---|---|---|---|
| K1 | 0.1535 +0.0059 | 1.4778 +0.0283 | 0.7068 +0.0254 | 0.0605 +0.0019 | - |
| K2 | 0.1850 +0.0059 | 3.2997 +0.0509 | 1.7110 +0.0637 | 0.0372 +0.0099 | - |
| K3L | 0.1157 +0.0033 | 2.1937 +0.2551 | 1.0939 +0.0576 | 0.0193 +0.0010 | - |
| K3M | 0.0070 +0.0032 | 0.0084 +0.0027 | 0.0084 +0.0042 | 0.0058 +0.0017 | 0.0079 +0.0030 |
| K4 | 0.0750 +0.0287 | 0.3017 +0.0534 | 0.2798 +0.0481 | 0.0367 +0.0119 | 0.0907 +0.0166 |

Time over gfortran on the loop kernels: K1 A 2.54, B-near 24.42, B-upper 11.68;
K2 4.97, 88.71, 46.00; K3L 5.99, 113.62, 56.66. Inputs to the rule:
g(rA) = 4.23, g(rB0) = 62.67, **g(rA)/g(rB0) = 0.067**; K4 A / direct = 0.827,
K3-matmul A / direct = 0.880.

**Verdict: A first** (between; re-gate after go-embedded-c M3). The desktop
ratio is at most 2 and both array kernels are within 1.2 of direct go-ndarray,
but the playground home is not measured (#5), so the rule cannot pick A outright.

Against the first run (2026-11-14, v0.10.0: A at 8.33 / 93.31 / 108.06 times
gfortran on K1 / K2 / K3L), the loop work of v0.18.0 to v0.21.0 (affine
subscripts, strip kernels, ordered reductions, kernels for enclosing-frame
loops) puts A 4 to 10 times ahead of B-upper on every loop kernel. The gap to
gfortran (2.5x to 6x) remains an open defect:
[#17](https://github.com/go-embedded-fortran/fortran/issues/17).

### Golden programs

`testdata/programs/*.f90` are 14 original programs: list-directed and formatted
output, integer and real kinds, arrays and sections, column-major order,
modules, derived types (with type-bound procedures and allocatable
components), recursion, strings and internal I/O, `stop`, `stop 'message'`,
`error stop` and stderr. They avoid anything that differs between platforms
(libm functions, addresses): CI regenerates the file on linux/amd64 and
darwin/arm64 and requires no difference. `testdata/programs.golden` records
exit status, stdout and stderr, and the signal if there was one; its decoder
is bounded and fuzzed (`internal/golden`, corpus committed).

### Corpora

None is committed (the gcc testsuite is GPL; FCVS has its own terms; see
`NOTICE`). CI fetches them by commit and runs the oracle over them in a job
that reports and does not gate: many `gfortran.dg` files are written to be
refused or need other files.

| corpus | revision | directory |
|---|---|---|
| gcc `gfortran.dg` | gcc 15.2.0, `5115c7e447fc` | `gcc/testsuite/gfortran.dg` |
| gcc `gfortran.fortran-torture` | gcc 15.2.0, `5115c7e447fc` | `gcc/testsuite/gfortran.fortran-torture` |
| llvm-test-suite FCVS | `19b349c5aa39` | `Fortran/UnitTests/fcvs21_f95` |
| LFortran `integration_tests` | `4f2cd049c87f` | `integration_tests` |

Counts per corpus are not given here: the first CI run of the corpora job
produces them (artefact `corpora-oracle`) and nothing was measured before.

### The execution differential (M6)

`foracle run-rate --dir D` takes every file below D that contains `dg-do run`
(the gfortran.dg tests meant to be run), builds it with gfortran and runs it,
runs it with `eval` in one session with implicit typing, and compares stdout,
stderr and exit status. Both sides are bounded (`--timeout` each; `eval`'s
memory 1 GiB, output 1 MiB). Each file gets one class, and every class is
printed, zero included; a run that read nothing is refused, not reported as
zero failures:

| class | meaning |
|---|---|
| identical | stdout, stderr and exit status equal, and the status is 0 |
| both-failed | the same, with a status that is not 0: the test stopped itself on both sides, so gfortran, the reference, failed it too (usually for want of the `dg-options` this differential does not pass) |
| differs | `eval` ran it, or failed while running, and they are not |
| refused-by-us | `eval`'s analyser or compiler refused it: nothing ran (`eval.Error.Refused`) |
| gfortran-failed | gfortran did not build it, or did not run it within bounds |
| skipped | fixed form (`eval.Session` reads free form), `dg-shouldfail`, or `dg-do run` marked `xfail *-*-*` (expected to fail on every target) |

**First run** (2026-11-15, this branch, gfortran.dg of gcc 15.2.0, local, 60 s
per side): 3151 files, **identical 192**, differs 22, refused-by-us 2186,
gfortran-failed 434, skipped 317. The most frequent refusals: `contains` in a
main program without a `program` statement (170), `open` (94), the `target`
attribute (75), the `pointer` attribute (76), `use iso_c_binding` (45), array
named constants (40). `--notes N` lists them; `--out` writes one line per file.

Writing it found that `eval` never ran an implicitly typed variable: the
analyser typed it, and the compiler refused it as not declared. It now gets its
storage like a declared one.

**Second run** (same day, with a main program without `program` statement
accepted with its `contains` part): identical **201**, differs 23,
refused-by-us 2176, gfortran-failed 434, skipped 317. Compared file by file
with the first run, 9 files went from refused to identical, 1 from refused to
differs, and none left identical. The 23 that differ are programs `eval` runs
and gets wrong (most stop on their own self-check): they are listed, with the
first differing line of each side as the report now gives it, in
[#40](https://github.com/go-embedded-fortran/fortran/issues/40).

**Identical used to count tests that failed on both sides.** Until this run,
equal outputs with a nonzero exit status counted as identical: a gfortran.dg
test that stops itself on a failed check (`STOP n`) on BOTH sides. The
reference failed it too, usually because the differential does not pass the
test's `dg-options` (`save_1` needs `-fno-automatic`). Such a file is now
`both-failed`. On main at a53d3d9 (scalar pointers): 3151 files, **identical
182**, both-failed 23, differs 23, refused-by-us 2172, gfortran-failed 434,
skipped 317. So the identical counts above (192, 201) and in the pull requests
up to v0.29.0 include tests that both sides failed.

**The differs closed** (2026-11-20, #50 and #51): 3151 files, **identical
197**, both-failed 22, **differs 3**, refused-by-us 2176, gfortran-failed 433,
skipped 320. Each fix was checked against gfortran: `Gw.0` output, `intent(out)`
derived-type dummies reinitialised, character continuations without a leading
`&`, `REAL`/`DBLE`/`INT` of a BOZ constant as its bit pattern, `VALUE` dummies
not copied back, explicit-shape dummy arrays with their declared bounds (which
may name dummies declared after them), and constructor bounds of allocatable
components. Types with `final` procedures or generic assignment, operator or
dtio bindings, and assumed-length `character(*)` function results, ran with
wrong results and are refused instead. The 3 left are not `eval` defects:
`string_length_2` takes a substring out of bounds, and `short_circuiting_2`/`_3`
assert opposite evaluation orders of one `.and.` (see #40).

**Array named constants** (2026-11-21): 3151 files, **identical 224**,
both-failed 22, differs 3, **refused-by-us 2149**, gfortran-failed 433, skipped
320. Array named constants (`integer, parameter :: a(3) = [...]`, a
`reshape`, a scalar broadcast) and initialised arrays of a main program or a
cell now run; an initialised array of a procedure is still refused, since it
would be saved between calls. Compared file by file with the previous run, 27
files went from refused to identical and none left identical. One of them,
`merge_1`, first differed: `MERGE` evaluated only the value the mask selected,
and gfortran evaluates both (PR fortran/107874), which `eval` now does.

**Optional arguments** (2026-11-21): 3151 files, **identical 227**,
both-failed 22, differs 3, **refused-by-us 2146**, gfortran-failed 433, skipped
320. Scalar integer, real, logical and character dummies may be `optional`, and
`present` tells (F2018 15.5.2.12): an absent one passed on to another optional
dummy stays absent, and a disassociated pointer passed to one makes it absent.
Optional arrays and derived-type dummies are still refused, and so is an
optional dummy passed to an optional argument of an intrinsic (`size(a, dim)`
read an absent `dim` as 0). Compared file by file with the previous run, 3 files
went from refused to identical and none left identical; most files that used
`optional` meet another refusal further on.

**Modules of a cell, copy-out** (2026-11-21): 3151 files, **identical 243**,
both-failed 23, differs 3, **refused-by-us 2129**, gfortran-failed 433, skipped
320. The loose statements of a cell (a main program without `PROGRAM`) now call
the procedures of a module the same cell defines (#44): the cell's modules are
analysed before its own statements. That fix ran two files with wrong results,
which are fixed too: an actual argument that is a scalar component (`x%b`) or an
array element (`a(i)`) now gets the dummy's final value back, through the place
fixed when the call starts; and a parenthesised derived-type actual `(e)` is a
copy, so the `intent(out)` of another dummy associated with `e` no longer resets
it. Compared file by file with the previous run, 16 files went from refused to
identical and none left identical.

**External procedures of a cell** (2026-11-22): 3151 files, **identical 257**,
both-failed 23, differs 3, **refused-by-us 2115**, gfortran-failed 433, skipped
320. A `PROGRAM` now calls the external subroutines and functions written in the
same cell, before it or after it. The analyser puts them in the cell's module,
which a `PROGRAM` does not use, so a call of one resolved to nothing and was
refused as "only call cpu_time(t) is supported". Compared file by file with the
previous run, 14 files went from refused to identical and none left identical.

**MVBITS** (2026-11-22): 3151 files, **identical 261**, both-failed 23,
differs 3, **refused-by-us 2111**, gfortran-failed 433, skipped 320. `call
mvbits(from, frompos, len, to, topos)` runs on integers of every kind, with
positional or keyword arguments (F2018 16.9.137). A scalar `to` may be a
variable, an element or a component, and it is read and written at one place.
In the elemental form, `to` is an array or a section, scalar arguments apply to
every element, and all new elements are computed from the old `to` before any
is stored, so `from` may be `to`. Bits that do not fit in `to` stop the program
instead of being cut, and so do arrays of different shapes. A named constant,
or a part of one, is refused as `to`. Compared file by file with the previous
run, `mvbits_1`, `mvbits_2`, `mvbits_3` and `mvbits_5` went from refused to
identical and none left identical.

**Character arrays** (2026-11-22): 3151 files, **identical 267**, both-failed
23, differs 4, **refused-by-us 2104**, gfortran-failed 433, skipped 320. A
character array of a constant length and constant bounds is now a variable:
whole, element and section assignment (each value cut or blank-padded to the
length), constructors with or without a type-spec (a type-spec length may be
computed at run time; without one, values of different lengths stop the
program), list-directed output, `size`, `shape`, `lbound`, `ubound`, `len` and
`reshape`. A character array is charged its characters against the memory
limit. A character dummy shorter than its actual now writes back only its own
characters and keeps the actual's tail, where it used to blank the tail.
Dummy, allocatable and pointer character arrays, vector subscripts and the
elemental character intrinsics are still refused. Compared file by file with
the previous run, 6 files went from refused to identical and none left
identical; `init_flag_6` went from refused to differs because it needs
`-finit-character=32`, which the oracle does not pass.

**Complex scalars** (2026-11-22): 3151 files, **identical 271**, both-failed
23, differs 4, **refused-by-us 2100**, gfortran-failed 433, skipped 320.
`complex(4)` and `complex(8)` scalars are variables, dummy arguments (copied
out), function results, host- and module-associated variables and named
constants. The arithmetic is gfortran's at `-O0`: the general product and
Smith's division (`gcc/tree-complex.cc`; every value is taken as varying
because gfortran keeps signed zeros), each operation rounded to its kind, so a
`complex(4)` sum is single precision before it is stored in a `complex(8)`;
`z**n` is expanded inline for a constant `n` of -1 to 2 (so `(Inf,0)**1` is
`(Inf,0)`, not `(Inf,NaN)`) and otherwise uses libgfortran's binary method.
`cmplx` and `dcmplx` (with `kind=`, and with BOZ arguments taken as the bits
of a real), `real`, `dble`, `aimag`, `int`, `conjg`, `==`, `/=`, list-directed
and formatted output, internal READ and `Session.Get` are supported. The
output of the test programs matches gfortran 15.2.0 byte for byte, except
where the math library differs. `abs` is within 1 ulp of the exact value,
checked against `math/big`. `exp` and `log` come from Go's `math/cmplx`, which
is one ulp from glibc on the tested values; they are held to 2 ulp of values
exact to 30 digits. For `sqrt` of a `complex(4)`, glibc's `csqrtf` is the one
that is one ulp from the correctly rounded value, not ours. Complex arrays,
complex components, `complex(16)` and the other intrinsics of a complex
argument are still refused. Compared file by file with the previous run, 4
files went from refused to identical and none left identical. Before this
change, 70 files stopped first on a complex type; now 32 do (29 on complex
arrays, 3 on complex components).

**Complex arrays** (2026-11-23): 3151 files, **identical 277**, both-failed
23, differs 4, **refused-by-us 2094**, gfortran-failed 433, skipped 320.
`complex(4)` and `complex(8)` arrays of rank 1 to 7 are variables of constant
bounds, named constants, module and host-associated variables, dummy
arguments of explicit, assumed or assumed-size shape (sharing the actual's
elements), and function results. Elements (copied back when passed to a scalar
dummy argument), sections, constructors and assignment from complex, real and
integer arrays and scalars work. So do every elemental operator, and `==`
and `/=` as logical arrays. `real`, `aimag`, `conjg`, `abs`, `cmplx` and
`dble` apply element by element; `size`, `shape`, `lbound`, `ubound`,
`reshape`, `transpose` and `dot_product` (gfortran's inline loop, `conjg(a)*b`
summed in order) are supported, as is list-directed and formatted output.
Each elemental operation is the scalar one above, so it has the same rounding
and error bound. The output of the test programs matches gfortran 15.2.0 byte
for byte. One exception: gfortran prints the folded `dot_product` of two
zero-sized complex vectors as the integer `0`, where F2018 16.9.71 makes it a
complex zero, which is what we print. This change also fixes an internal error
on `main`: a `real(8)` array of rank 1 or 2 with bounds 1, given a constructor
(`r = [1d0, 2d0]`) or a complex element, read a function that did not exist.
`matmul`, `sum` and the other reductions of complex arrays are still refused,
as are allocatable, pointer and optional complex arrays, complex components and
a rank-2 actual argument passed to an assumed-size rank-1 dummy (true of every
array type). Compared file by file with v0.38.0, 6 files went from refused to
identical and none left identical.

**Array components of derived type** (2026-11-28): 3151 files, **identical
284**, both-failed 23, differs 4, **refused-by-us 2087**, gfortran-failed 433,
skipped 320. A rank-1 component whose elements are objects of a derived type
(`type(pt) :: p(3)`, `type(node), allocatable :: items(:)`) works. Its
elements can be read and assigned. They are live references, so
`b%p(i)%x = 1` and passing `b%p(i)` to an `intent(inout)` dummy change the
object. The whole component can be assigned. An allocatable component is
reallocated with the bounds of the value when it is not allocated or has
another extent, and is assigned in place otherwise, as F2018 10.2.1.3 says.
`allocate` (with or without a lower bound), `deallocate`, `allocated`, `size`,
`lbound`, `ubound` and `shape` are supported. The object holding one is deep
copied, structure constructors and list-directed output work, and an
`intent(out)` dummy deallocates the component. Array constructors of derived
type (`[pt(1), pt(2)]`, with arrays as items) are supported too. A
`class(t)` component is taken as its declared type, as `class(t)` dummies are.
Storage is charged to the memory bound like an array of derived type, and an
allocatable component gives it back when deallocated or reallocated. The test
programs match gfortran 15.2.0 byte for byte. Components of rank 2 or more,
sections of arrays of derived type, and implied-do constructors of derived
type are still refused. Before this change, 38 files stopped first on array
components; now none do. Compared file by file with v0.39.0, 7 files went
from refused to identical and none left identical. Of the other 31, most now
stop on allocatable derived-type variables (8 files) or on other `allocate`
forms (4).

## Semantic analysis (M2, part 1)

`github.com/go-embedded-fortran/fortran/sema` turns a parsed file into the
**typed tree**: the syntax tree annotated by `sema.Info` (the design of
`go/types`): `Info.Types` maps every expression to its type, kind, rank and
constant value, `Info.Uses` maps a name to its symbol, `Info.Scopes` maps a
program unit to its scope. Both back ends of bib §4.2 walk the one tree and ask
`Info`. LFortran's ASR is the design reference (BSD-3); no code was ported, so
`NOTICE` is unchanged. Clauses read: F2018 7.4 (types, kinds), 7.5 (derived
types), 8.2 to 8.7 (declarations, attributes, implicit typing), 10.1 and
10.2.1 (expressions, intrinsic assignment), 10.1.12 (constant expressions),
11.1.7 (DO variables), 14.2.2 and 19.3 to 19.5 (use and host association).

```go
f, _ := syntax.Parse("a.f90", src, nil)
info, errs := sema.Analyze(f, &sema.Options{ImplicitNone: true})
// errs: "a.f90:3:5: Symbol 'x' at (1) has no IMPLICIT type"
```

Done in this part: scopes and symbols; implicit typing and `implicit none`
(`Options.ImplicitNone` is the notebook default of bib §7); intrinsic types and
kinds validated against gfortran's kinds; folding of named constants (integer,
real, complex, logical, character; kind 16 is typed but not folded; overflow,
division by zero and a bound on folded character length are errors); typing of
expressions with the promotion rules of Table 10.2; array element, section and
substring versus function reference; intrinsic function result types (a table,
not all of F2018 16.9: a function absent from it types as `Unknown`, which no
check refuses); derived types with components, `extends`, type-bound
procedure names and forward pointer components; use association with `only`,
renames and `private`/`public`; `iso_fortran_env` and `iso_c_binding`
constants; statement functions; statement checks (conditions, DO variables,
`intent(in)`, named constants, ranks of assignment, array constructors).

Diagnostics are `file:line:col: message`. The analyser never panics (a panic
is recovered into an error and the fuzzer treats it as a failure); its bounds
(`Limits`: symbols, folded character length, nesting, errors) are refusals,
asserted by bomb tests.

### Calls (M2, part 2)

Clauses read (J3/18-007r1): 15.4.2.2 (explicit interface), 15.4.3.4.1
(generic interfaces), 15.4.3.4.2 and 10.1.6 (defined operations), 10.2.1.4
(defined assignment), 15.4.3.4.5 (restrictions on generic declarations,
C1511, C1512, C1514), 15.5.2 (argument association: keyword, optional and
positional; type, kind and rank agreement; pointer and allocatable actuals;
assumed-shape, explicit-shape and assumed-size dummies; element sequences),
15.5.2.5 (a pointer dummy with `intent(in)` takes a target), 15.5.2.11
(sequence association: an actual too small for an explicit-shape dummy),
15.5.5.2 (generic resolution) and 15.8.1 (elemental references). `sema/call.go`.

- **Generic resolution.** A reference through a generic name selects the one
  specific whose argument list is consistent with the actuals, looking through
  the generics of the same name in enclosing scopes and merging those of one name
  from two modules; none is an error ("There is no specific function for the
  generic"), the intrinsic of the same name stays accessible. The typed tree
  names the specific: `TV.Sym` of the reference, and `Info.Calls` for a `call`.
- **Ambiguity.** Every pair of specifics of a generic is checked against
  C1514 (1), (2) and (4) and, for `operator(..)` and `assignment(=)`, C1511 and
  C1512; a pair that is not distinguishable is refused with
  "Ambiguous interfaces". The pair is judged only when both specifics belong to
  the scope of the generic (gfortran only warns on a pair that includes a
  use-associated specific, and refuses a reference).
- **Argument association.** Count, keywords, missing and duplicate arguments;
  per argument: type and kind, rank, `pointer`/`allocatable` actuals,
  procedure versus data object; `intent(out)`/`intent(inout)` actuals must be
  definable (a constant, an expression, an `intent(in)` dummy is refused);
  elemental references take array actuals of one rank.
- **Explicit-interface requirements.** A reference through an implicit
  interface is refused when it uses a keyword, or when the callee, defined in
  the same file, has an assumed-shape, assumed-rank, allocatable, pointer,
  target, value, optional, volatile or polymorphic dummy, an array, pointer or
  allocatable result, is elemental or has `bind`.
- **Function versus subroutine.** `call f` on a function and `s(..)` in an
  expression on a subroutine are refused.
- **Defined operations and assignment.** Operands of derived type, or of
  intrinsic types the intrinsic operator does not accept, are resolved through
  the `operator(op)` generic; no match is the error gfortran gives. An
  assignment the intrinsic does not accept needs an `assignment(=)` specific.

Bounds are refusals: `Limits.MaxSpecifics` (512 per generic; the ambiguity
check is quadratic in it) and `Limits.MaxActuals` (4 096 per reference), both
asserted by bomb tests. Leniency as before: an unknown type (`class(*)`,
`type(*)`, an opaque module) is never the reason for a refusal.

### Shapes (M2, part 3)

Clauses read (J3/18-007r1): 3.51 and 10.1.5 (conformable operands), 10.2.1.2
(shapes of intrinsic assignment, 10.2.1.3 reallocation of an allocatable left
side), 9.5.3 (sections and vector subscripts), 7.8 (array constructors and
implied DO), 8.5.8 (array specs, implied-shape named constants), 10.2.3
(WHERE), 15.5.2.11 (sequence association), 16.9 (shape results of `shape`,
`size`, `lbound`, `ubound`, `reshape`, `matmul`, `transpose`, `spread`,
`pack`, `cshift`, `eoshift`, `merge`, `maxloc`, `minloc`, `sum` and the other
reductions with `dim` and `mask`, `dot_product`, elemental intrinsics).
`sema/shape.go`.

`TV.Shape` is the extent of each dimension of an expression: a number when it
is a compile-time constant, -1 when it is not (assumed-shape, deferred,
automatic, a variable bound). `TV.Dims` keeps the declared bounds of a whole
array, which a section needs for its defaults. Shapes come from declarations
(variables, components, named constants, function results), sections (the
extent of `lo:hi:stride`, vector subscripts), array constructors (element
counts, implied DO with constant controls), the intrinsics above and the
elemental operations. An unknown extent is never the reason for a refusal.

- Operands of an operation, the two sides of an array assignment (a whole
  array or section that is neither allocatable nor a pointer), an
  initialisation, the arguments of an elemental procedure or intrinsic, a WHERE
  mask and the assignments of its body must have conforming extents.
- `reshape` needs enough source elements without `pad` and no negative
  extent; the rank of its result is the extent of `shape`, its extents the
  values of `shape` when it is a constant array (a literal or a named
  constant). `matmul` needs conforming inner extents and ranks 1 or 2 (not both
  1); `transpose` needs rank 2; `dot_product` needs rank 1 and equal extents;
  `spread` needs `dim` in range; a reduction with `mask` needs a conforming
  mask.
- `size` folds to a constant when the shape is known, and `size`, `lbound`,
  `ubound` and `shape` of an array with explicit bounds are constant
  expressions (F2018 10.1.12).
- A constant subscript outside the bounds is not refused: gfortran only warns.
- Bounds: extents and products are capped at 2^40 (a larger one is an unknown
  extent, so nothing wraps; `TestBombShapeOverflow`).

### Differential against gfortran 15.2.0

`foracle sema-rate --dir D` parses and analyses every file and compares with
`gfortran -fsyntax-only` (which also makes the semantic checks).
`sema/testdata/gf-*.tsv` are gfortran's verdicts, committed so that
`sema/corpus_test.go` asserts the counts with the corpora but without the
compiler; a drop of both-accept or a rise of either other class fails it.

| corpus | files | both accept | refused only by us | accepted only by us | both refuse |
|---|---|---|---|---|---|
| FCVS | 180 | 179 | 0 | 1 | 0 |
| gcc `gfortran.fortran-torture` | 314 | 313 | 1 (parser) | 0 | 0 |
| gcc `gfortran.dg` | 8 306 | 5 753 | 291 (125 parser, 166 analyser) | 1 202 | 1 060 |
| `gfortran.dg`, `dg-do run` files | 3 151 | 2 675 | 155 | 95 | 226 |

Part 2 (argument association, generic resolution, defined operations) moved
`gfortran.dg` from 5 742 / 302 / 1 292 to 5 750 / 294 / 1 230 (both accept up,
refused only by us down, accepted only by us down): it refuses 62 more of the
files gfortran refuses and, through fixes found on the way (a `use` of an
operator was silently dropped, generics of one name from two modules were not
merged, a renamed entity stayed visible under its old name, the result kind of
`bit_size`, `cmplx`, `char`, `trim` and `bessel_jn`), accepts 8 more that
gfortran accepts. Three files stay refused only by us because gfortran skips
the argument checks on a `!GCC$ ATTRIBUTES NO_ARG_CHECK` directive, which the
lexer drops with the other comments.

Part 3 (shapes) moved it on to 5 753 / 291 / 1 202: 28 more of the files gfortran
refuses are refused (shape of operands, assignments, initialisations, `reshape`,
`matmul`, `dot_product`, `spread`, reductions with `dim` and `mask`, `where`,
too few elements for an explicit-shape dummy) and three that gfortran accepts
are accepted again. From the main branch before part 2 the three parts together
give 5 742 / 302 / 1 292 -> 5 753 / 291 / 1 202.

The 1 202 files accepted only by us are the `gfortran.dg` tests written to be
refused for reasons not checked yet (type-bound procedure rules, input/output
tag checks, polymorphism, `-std` conformance). The refused-only-by-us
files are defects or gaps of ours; the most frequent first errors of the 169
analyser refusals are names with no implicit type (31), kind expressions that
need an intrinsic we do not fold (28), derived types used before a definition
the analyser does not order yet (24), named-constant initialisers that are not
recognised as constant (16), type-bound members (14) and entities not found in
a module (10); the list is `foracle sema-rate --errors N`.
`sema/oracle_test.go` checks 16 negative programs (type mismatch, undeclared
under `implicit none`, rank mismatch, `intent(in)` assignment, named constant,
DO variable, ...) and 5 positive ones against gfortran itself, and the 33
negative and 12 positive programs of part 2 (`sema/call_test.go`: ambiguous
generics, no specific, argument type, kind, rank, count and keyword,
`intent(out)` actuals, function versus subroutine, explicit-interface
requirements, defined operators and assignment, elemental ranks).

`BenchmarkAnalyze` (the 12 programs of `testdata/programs`, one core): 3 733
allocations and 550 KB per pass, exact (part 1: 2 104 and 497 KB; part 2: 2 389
and 598 KB; part 3 adds a shape slice to array expressions); time **not
measured: load** (1-min load 14 when it ran, above the bound of 8), and the comparison with
`gfortran -fsyntax-only` was not run for the same reason.

### The cell splitter and the session module (bib §7)

`sema.Session` analyses the cells of a notebook in order, with the shape of
go-notebook's `analysis.Sequential` (`Begin`, `AnalyzeNext(state, index, src)`;
go-notebook was read, not edited: `analysis/lang.go` at commit `0cb6796`). `syntax.Options.Cell`
is the grammar of a cell: statements outside any program unit are main-program
material that needs no `END` and ends at EOF or at the next unit, so one cell
mixes declarations, statements and program units. A cell is then split:

- top-level declarations and top-level subroutines and functions go into the
  session module `__cell<N>`;
- top-level executable statements are wrapped in the subroutine
  `__cell<N>_run`, a procedure of that module (no call is generated: running
  it is M3);
- every earlier session module and every module an earlier cell defined is an
  implicit `use` of `__cell<N>`;
- names are lower case (the lexer normalises; `Crosses` and the lists are lower
  case); redefinition shadows (a use-associated name is replaced by the local
  declaration; earlier cells keep their binding); implicit typing is off unless
  `SessionOptions.ImplicitTyping`;
- a cell with errors returns the state it was given, so a broken cell leaves
  nothing behind (tested).

`CellInfo` carries what go-notebook's graph needs: `Defines` (variables and
named constants: the names that cross, `Crosses`), `Procedures`, `Types` and
`Modules` (they stay Fortran's), `Uses` (earlier cells' names this cell reads,
including the derived types its declarations name and the modules its `use`
statements name, not only the names in expressions),
`Errors`, and what the back ends need: the transformed `File` and its `Info`.
`sema.GoType` is the values table of bib §7 (`integer(k)` to `int8..int64`,
`real` to `float32|float64`, `complex(4|8)` to `complex64|complex128`,
`logical` to `bool`, `character` to `string`, arrays to `*ndarray.Array`,
derived types opaque; `integer(16)`, `real(10)` and `real(16)` have none). The
adapter that fills `analysis.Cell` belongs to the language registration in
go-notebook and is not written. `FuzzSession` is in the CI fuzz matrix.

### Running cells (M5)

`eval.Session` is `sema.Session` plus the evaluator: `Run(ctx, src, out, stderr)`
analyses, compiles and runs one cell. What a cell defines stays for the cells
after it: its variables keep their values (they are variables of the session
module `__cell<N>`, whose frame lives as long as the session), its modules,
types, subroutines and functions are in scope, and a redefinition shadows
(`sema.Session`'s rule). A `program` unit in a cell runs after the cell's loose
statements.

- Output is per cell: standard output to `out`, standard error and the text of
  `STOP` to `stderr`; a record left open (`advance='no'`) ends with the cell.
  `STOP` and `ERROR STOP` end the cell, not the session (`Stats.Exit`).
- A cell the analyser or the compiler refuses is an `*Error` with a
  `cellN.f90:line:col` position and leaves the session as it was. A cell that
  fails while it runs keeps what it had done.
- Untrusted input: every DO iteration and procedure call is one step against
  `SessionOptions.MaxSteps` (default 2^32; negative is none) and the context is
  looked at every 2^16 steps, so an infinite loop or an exponential recursion
  ends with `step limit reached` or the context's error (`errors.Is(err,
  context.DeadlineExceeded)`); the count, not a timer, is what holds in
  WebAssembly. `MaxArrayElems`, `MaxStringLen` and `MaxCallDepth` apply per run.
  `MaxCallDepth` is 2^15 natively. Under `js` and `wasip1` it is a weight: a call
  weighs the deepest nesting of the statements of its unit (at least 1), and the
  weights of the nested calls are bounded by 1500, because the host's call stack
  is shallow (Chromium's default overflows at 2000-2500 nested calls of a plain
  function, 600-900 at 7 levels of nesting, 150-199 at 29) and an overflow there
  is a RangeError that kills the whole instance. `SessionOptions.MaxAlloc` is a
  counted budget of the storage the session holds (zero is no bound): every
  variable, array, derived-type object and character component is charged before
  it is allocated, so a program that would hold more fails with `memory limit
  exceeded` and allocates nothing for it, many small objects counting as much as
  one big array. It is credited by `deallocate`, by the return of a procedure
  (its locals) and by the reassignment of an allocatable array to a new shape; a
  temporary of a statement (array, section, constructor, `//`, `repeat`,
  `adjustl`) is reserved until the next statement and summed with the others of
  its statement; storage is charged to the frame that holds the variable (a
  module's, for a module variable, even when a procedure fills it), and a credit
  larger than the charge is an internal error, never clamped. `SessionOptions.
  MaxOutput` bounds what an output statement builds to the values that could be
  printed within the cap. A module's storage is held for the session. It is the session's own count, not the process's heap:
  no collection, no stop-the-world.
  Pointers stay inside the budget:
  - A target ALLOCATEd through a pointer is the session heap's, and only
    `deallocate` credits it. `nullify`, re-pointing, or ALLOCATE again through
    the same pointer leaves the old target charged for the rest of the session
    even when nothing reaches it any more: a bounded over-count, on the safe
    side.
  - Pointer assignment charges nothing.
  - A pointer that outlives the frame of its target (a module's, a caller's or
    a host's pointer, or a function's pointer result, to a procedure's local)
    keeps the target: an array's charge moves to the heap when its frame
    returns, and a scalar moves into an 8-byte box of its own, so the pointer
    never keeps the frame and its arrays. A pointer local to the target's frame
    keeps nothing, so a procedure that points at its own arrays costs nothing
    after it returns.
  - A second `deallocate` of a target, through another pointer, says "already
    deallocated".
  The budget costs 0.45 ns on a 2.85 ns scalar DO iteration (Apple M4 Max,
  `BenchmarkDoLoop`). A Go panic inside the evaluator is returned as an error,
  not raised.
- `Session.Get(name)` reads a scalar variable of the session as a Go value (the
  type of `sema.GoType`). Arrays and derived types are not read yet; nothing
  crosses to other languages yet (go-notebook's Fortran cells are `Isolated`).
- Host and module association of arrays and of the DO variable now works (a
  session's variables are a module's, and its procedures are module procedures).
  An array declared with an initialisation, which used to be dropped silently,
  is refused until it is implemented.

## Not yet

- Semantics not done, of bib §1.1: shapes of pointer assignment, of `forall` and of
  type-bound results, type-bound generics and `pass` (a type-bound reference is not
  resolved), the `!GCC$ ATTRIBUTES NO_ARG_CHECK` directive, `select type` dispatch,
  derived-type I/O, submodules, `entry` result typing, `common`/`equivalence`
  storage rules, `data` value conversion, the go-notebook adapter and the
  "value from Go into a cell" direction of bib §7. `eval` consumes the typed tree (see
  "The gate"): a program the analyser refuses is refused by `eval.Compile`, and
  `eval` no longer parses literals, folds constants or reads type specs.
- No complete evaluator: package `eval` grows from the gate's prototype into the
  v1 language in parts (M3-A, bib §10 row M3). Part 1 (v0.11.0) added the kinds
  (integer(1|2|4|8), logical, real(4), real(8); real(4) is rounded to single
  precision after each operation, integer(1|2) arithmetic wraps and a store
  into an integer wraps to its kind), relational and logical operators, IF
  constructs and logical IF, `do while`, unbounded `do`, `exit` and `cycle`
  (named or not), `select case` on integers and logicals, `stop` and `error
  stop` (text and exit status as libgfortran prints them, `RunIO` returns them),
  output of constants of every intrinsic type, implied-do output lists, `write`
  to unit `error_unit` and `use iso_fortran_env`. Part 2 (v0.12.0) added
  procedures: internal subroutines and functions (host association of scalar
  variables through the frame's static link) and external ones of the same
  file, with scalar integer, real and logical dummy arguments (copy-in,
  copy-out for a variable actual that is not `intent(in)`; keyword arguments),
  `result(r)`, `recursive` (bounded by `MaxCallDepth`, 2^15 nested calls natively, a weight of 1500 in WebAssembly: a
  deeper call is a run-time error), `return`, and the bit functions (iand,
  ior, ieor, not, ishft, popcnt, poppar, leadz, trailz, btest, ibset, ibclr).
  Part 3 (v0.13.0) added modules of the file (variables with initial values and
  named constants live in a frame for the whole run; module procedures,
  `use`, `only`, renames, `private`/`public`, generic interfaces as the
  analyser resolves them) and character scalars (constant-length variables and
  dummies, `character(*)` dummies, results, `//`, comparisons with blank
  padding, trim, len, len_trim, adjustl, adjustr, index, ichar, achar, char).
  Part 4 (v0.14.0) added arrays of the general kind: integer, logical and
  real(4|8) arrays of rank 1 to 7 with any lower bounds (column-major,
  bounds-checked), allocatable arrays (`allocate(a(0:4))`, `deallocate`,
  `allocated`, reallocation on assignment), elements and sections with
  strides, array constructors with implied-do, whole-array and elemental
  expressions (operators, and any scalar intrinsic through a placeholder),
  `where` (no `elsewhere`), assumed-shape dummies (a view of the actual) and
  array results, and the intrinsics size, shape, lbound, ubound, sum, product,
  maxval, minval, maxloc, minloc, any, all, count, reshape (pad, order),
  transpose, matmul, dot_product, pack, spread, cshift and eoshift (rank 1).
  The real(8) arrays of rank 1 and 2 declared with bounds 1 that the gate
  kernels use keep their go-ndarray storage and are not mixed with the general
  arrays in one expression. Part 5 (v0.15.0) added substrings (read and
  assigned), character variables whose length is an expression of the dummy
  arguments (`character(len(x)) :: y`), `character(len=:), allocatable`
  (reallocated on assignment), merge, scan, verify, and internal files: WRITE
  to and READ from a character variable, list-directed or formatted, scalar
  integer, real, logical and character items, with `iostat=` (the iostat
  values are the runtime's, libgfortran's). Part 6 (v0.16.0) added derived
  types: scalar objects and rank-1 fixed-size arrays of them, scalar integer,
  real, logical and character components, array components (fixed shape or
  allocatable), components of derived type, default initialisation, structure
  constructors (keywords, omitted components), component references
  (`a%b%c`, `pts%x`, `pts(i)%x`, `a%items(1:n)`), deep-copy intrinsic
  assignment, type-bound procedures (`call a%push(1)`, `a%size()`; resolved by
  `eval`, the analyser does not resolve them) with `class(t)` dummies treated
  as their declared type, `move_alloc`, and derived-type output (refused, as
  gfortran does, when the type has an allocatable component). With it `eval`
  runs all 14 golden programs. Still refused: type extension, `select type` and
  dynamic dispatch, pointer components, derived-type named constants and
  allocatable derived-type variables, arrays of derived type of rank above 1 or
  with sections, character arrays, READ from a unit, complex
  variables, vector subscripts, `elsewhere`, a dim= or mask= argument of a
  reduction, optional arguments, an initialised local variable of a procedure
  (it is saved between calls), host- and module-associated arrays, internal
  files and `read`.
  Resource bounds:
  an array of more than `MaxArrayElems` (2^28) elements, a character result of
  more than `MaxStringLen` (2^26) characters and an output list of more than
  `MaxArrayElems` values are refused at run time before anything is allocated.
  The gate's playground home
  (headless browser) is not implemented, and its figures were not published
  (see "The gate").
- Not parsed yet, of bib §1.1: submodule procedure bodies (`module procedure
  x ... end procedure`; the `submodule` header parses), derived-type
  parameters (refused by design), coarray and team statements (`codimension`
  is refused with a message; `sync`, `critical`, `event`, `lock`, `form team`,
  `fail image` are not recognised), `do concurrent` locality specifiers
  (`local`, `shared`, `reduce`), Hollerith constants outside `FORMAT`, Cray
  pointers and DEC extensions, `#` preprocessor directives (such lines are
  skipped, never interpreted). The text of `FORMAT` statements and of format
  strings is kept as text: its parser is M4. A statement function parses as an
  assignment; telling them apart needs scopes (M2).
- The flang path is not exercised in CI, and the Linux memory limit is tested
  only in CI (the development machine is macOS).
- Reading soypat/go-fortran in depth (bib §10, M0) is not done.
- The org's landing page, documentation and brand exist (see the links at the
  top); they state what this README states, at v0.16.0, and this README stays
  the source of truth.

Licence: BSD 3-Clause (see `LICENSE`, and `NOTICE` for what is only run).
