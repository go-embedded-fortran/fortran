package eval

import (
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// TestArrayComponents runs testdata/dacomp/*.f90, array components of derived
// type (dacomps.go), and compares the output with the .want beside it,
// gfortran 15.2.0's at -O0 for the same source (da2 also runs clean under
// -fcheck=all): da1, components of constant bounds — elements assigned and
// read, a lower bound of 0, size, lbound, ubound and shape, print of the whole
// component, the copy of an object that holds them, the component assigned
// from a temporary, a structure constructor, an element passed to intent(in)
// and intent(inout) dummies; da2, allocatable components — allocated,
// allocate with and without a lower bound, deallocate, the deep copy of the
// object, reallocation on assignment (another extent: the bounds of the value)
// and assignment in place (one extent: the bounds kept), an element assigned
// from another, intent(out) deallocating the component, structure
// constructors from a constructor and from another component.
func TestArrayComponents(t *testing.T) {
	for _, name := range []string{"da1", "da2", "da3"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile("testdata/dacomp/" + name + ".f90")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile("testdata/dacomp/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			got, err := runExact(t, string(src))
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// runCaught is runExact with a crash reported as a failure of the test that
// met it: a guard deleted must fail an assertion, not the binary.
func runCaught(t *testing.T, src string) (out string, err error) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("crashed: %v", p)
			err = errors.New("crashed")
		}
	}()
	return runExact(t, src)
}

// TestArrayComponentNeighbours runs what the array-component paths look at
// and hand back: ALLOCATE, DEALLOCATE and ALLOCATED of a plain array and of an
// array component of an intrinsic type, and the component of an element of an
// array of derived type.
func TestArrayComponentNeighbours(t *testing.T) {
	const src = "program p\n  implicit none\n  type :: h\n    integer, allocatable :: k(:)\n  end type h\n" +
		"  type :: pt\n    integer :: x\n  end type pt\n  type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n" +
		"  type(h) :: v\n  type(g) :: w(2)\n  integer, allocatable :: r(:)\n" +
		"  allocate (r(2))\n  allocate (v%k(3))\n  print *, allocated(r), allocated(v%k), size(v%k)\n" +
		"  deallocate (r, v%k)\n  print *, allocated(r), allocated(v%k)\n" +
		"  allocate (w(2)%a(1))\n  w(2)%a(1)%x = 5\n  print *, allocated(w(1)%a), allocated(w(2)%a), w(2)%a(1)%x\nend program p\n"
	got, err := runCaught(t, src)
	if err != nil {
		t.Fatal(err)
	}
	const want = " T T           3\n F F\n F T           5\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestArrayComponentGuards drives the refusals the analyser makes first: a
// component of rank 1 that is neither allocatable nor of constant bounds, and
// an element of an array of derived type with two subscripts or a keyword.
func TestArrayComponentGuards(t *testing.T) {
	f, err := syntax.Parse("g.f90", []byte("end\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &compiler{file: f, cur: &procCode{}}
	for name, dm := range map[string]sema.Dim{
		"deferred":     {Deferred: true, HiKnown: true},
		"assumed size": {Assumed: true, HiKnown: true},
		"unknown":      {LoKnown: true},
	} {
		sc := &sema.Component{Name: "a", Rank: 1, Dims: []sema.Dim{dm}}
		if err := c.daComp(&syntax.TypeDef{}, sc, &dcomp{}); err == nil || !strings.Contains(err.Error(), "needs constant bounds or allocatable") {
			t.Errorf("%s: %v", name, err)
		}
	}
	x := &ex{k: kDA, slot: -1}
	one := syntax.Arg{Value: &syntax.IntLit{Text: "1"}}
	for name, args := range map[string][]syntax.Arg{
		"two subscripts": {one, one},
		"a keyword":      {{Keyword: "i", Value: one.Value}},
		"no value":       {{}},
	} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s: crashed instead of refusing: %v", name, p)
				}
			}()
			if _, err := c.daElementOf(&syntax.Index{Args: args}, x, "w"); err == nil || !strings.Contains(err.Error(), "takes one subscript") {
				t.Errorf("%s: %v", name, err)
			}
		}()
	}
}

// TestDAExtent holds the extent of lo:hi at its edges: empty, the largest
// accepted, one past it, and bounds whose difference overflows an int64.
func TestDAExtent(t *testing.T) {
	const lim = MaxArrayElems / 16
	for _, c := range []struct {
		lo, hi int64
		n      int
		ok     bool
	}{
		{3, 2, 0, true}, {1, 1, 1, true}, {1, lim, lim, true}, {0, lim, 0, false},
		{math.MinInt64, math.MaxInt64, 0, false}, {-1, math.MaxInt64, 0, false},
	} {
		if n, ok := daExtent(c.lo, c.hi); n != c.n || ok != c.ok {
			t.Errorf("daExtent(%d, %d) = %d, %v; want %d, %v", c.lo, c.hi, n, ok, c.n, c.ok)
		}
	}
}

// TestArrayComponentRefusals pins what is not supported, at compile time, and
// what is an error at run time: each with its own message.
func TestArrayComponentRefusals(t *testing.T) {
	const decl = "type :: pt\n    integer :: x\n  end type pt\n  "
	for name, c := range map[string]struct{ src, want string }{
		"rank 2":             {decl + "type :: g\n    type(pt) :: m(2, 2)\n  end type g\n  type(g) :: v\n  v%m(1, 1)%x = 1", "only rank 1 is supported yet"},
		"section":            {decl + "type :: g\n    type(pt) :: a(3)\n  end type g\n  type(g) :: v\n  v%a(1)%x = 1\n  print *, v%a(1:2)", "sections of arrays of derived type are not supported yet"},
		"allocate a fixed":   {decl + "type :: g\n    type(pt) :: a(3)\n  end type g\n  type(g) :: v\n  allocate (v%a(2))", "is not allocatable"},
		"allocate no bounds": {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  allocate (v%a)", "has rank 1"},
		"stride in bounds":   {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  allocate (v%a(1:4:2))", "bad bounds"},
		"too large":          {decl + "type :: g\n    type(pt) :: a(2000000000)\n  end type g\n  type(g) :: v\n  v%a(1)%x = 1", "is too large"},
		"scalar to whole":    {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: v\n  v%a = pt(1)", "this assignment to the array component a is not supported yet"},
		"implied-do":         {decl + "type(pt) :: w(2)\n  integer :: i\n  w = [(pt(i), i = 1, 2)]", "an implied-do in an array constructor of derived type"},
		"cons of a refused":  {decl + "type :: q\n    type(pt), pointer :: a(:)\n  end type q\n  print *, [q(null())]", "pointer component a"},
		"dealloc an element": {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  allocate (v%a(2))\n  deallocate (v%a(1))", "without bounds"},
		"allocated of fixed": {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: v\n  print *, allocated(v%a)", "not allocatable"},
		// a part of the reference eval refuses, which the analyser accepts
		"refused lower":        {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  complex(8) :: c\n  c = 1\n  allocate (v%a(int(abs(tan(c))):2))", "tan of a complex argument"},
		"refused upper":        {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  complex(8) :: c\n  c = 1\n  allocate (v%a(int(abs(tan(c)))))", "tan of a complex argument"},
		"refused subscript":    {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: v\n  complex(8) :: c\n  c = 1\n  v%a(int(abs(tan(c))))%x = 1", "tan of a complex argument"},
		"refused object":       {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: w(2)\n  complex(8) :: c\n  c = 1\n  print *, allocated(w(int(abs(tan(c))))%a)", "tan of a complex argument"},
		"of an array":          {decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: w(2)\n  allocate (w%a(2))", "an array component of an array of derived type"},
		"of an array, element": {decl + "type :: g\n    type(pt) :: p(2)\n  end type g\n  type(g) :: w(2)\n  w(1)%p(1)%x = 1\n  print *, w%p", "of an array of derived type is not supported yet"},
		"scalar to array":      {decl + "type(pt) :: w(2)\n  w = pt(1)", "this assignment to an array of derived type is not supported yet"},
		"scalar for component": {decl + "type :: g\n    type(pt) :: p(2)\n  end type g\n  type(g) :: v\n  v = g(pt(1))", "component p is an array of type pt"},
		"refused element obj":  {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: w(2)\n  complex(8) :: c\n  c = 1\n  w(int(abs(tan(c))))%a(1) = pt(1)", "tan of a complex argument"},
		"print with alloc":     {decl + "type :: g\n    integer, allocatable :: k(:)\n  end type g\n  type(g) :: w(2)\n  print *, w", "needs defined input/output"},
		"refused item":         {decl + "type(pt) :: w(1)\n  complex(8) :: c\n  c = 1\n  w = [pt(int(abs(tan(c))))]", "tan of a complex argument"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runCaught(t, "program p\n  implicit none\n  "+c.src+"\nend program p\n")
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("refused for another reason: %v", err)
			}
		})
	}
	const adecl = decl + "type :: g\n    type(pt), allocatable :: a(:)\n  end type g\n  type(g) :: v\n  "
	for name, c := range map[string]struct{ src, want string }{
		"read unallocated":  {adecl + "print *, v%a(1)%x", "the allocatable component a is not allocated"},
		"deallocate twice":  {adecl + "allocate (v%a(1))\n  deallocate (v%a)\n  deallocate (v%a)", "the allocatable component a is not allocated"},
		"allocate twice":    {adecl + "allocate (v%a(1))\n  allocate (v%a(2))", "the allocatable component a is already allocated"},
		"subscript past":    {adecl + "allocate (v%a(0:1))\n  v%a(2)%x = 1", "subscript 1 of a is 2, outside 0:1"},
		"extent past bound": {adecl + "integer(8) :: n\n  n = 4000000000_8\n  allocate (v%a(n))", "array extent 1:4000000000 of a is out of range"},
		"not conformable":   {decl + "type :: g\n    type(pt) :: a(3)\n  end type g\n  type(g) :: v\n  type(pt) :: w(2)\n  w(1) = pt(1)\n  w(2) = pt(2)\n  v%a = w", "not conformable"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runCaught(t, "program p\n  implicit none\n  "+c.src+"\nend program p\n")
			if err == nil {
				t.Fatal("ran without the error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("failed for another reason: %v", err)
			}
		})
	}
}
