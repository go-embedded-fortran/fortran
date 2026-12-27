package eval

import (
	"os"
	"strings"
	"testing"

	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// TestAllocatableDerived runs testdata/dalloc/*.f90, allocatable variables of
// derived type (dalloc.go), and compares the output with the .want beside it,
// gfortran 15.2.0's at -O0 for the same source (each also runs clean, with the
// same output, under -fcheck=all): dv1, scalars — allocated, allocate,
// deallocate, assignment that allocates, the deep copy of an allocatable
// component, a CLASS(t) variable, a function with an allocatable result, an
// object passed to an intent(inout) dummy, a module variable reached from a
// contained procedure, a type-spec naming the declared type; dv2, rank-1
// arrays — bounds, reallocation on assignment and assignment in place, a
// constructor, a scalar assigned to every element, an array allocated empty;
// dv3, SOURCE= and MOLD=, scalar and array, MOVE_ALLOC between variables and
// from a component; dv4, structure constructors given unallocated and
// allocated allocatables, of intrinsic and of derived type (F2018 7.5.10 p7);
// dv5, the same given entities that are not allocatable.
func TestAllocatableDerived(t *testing.T) {
	runGolden(t, "testdata/dalloc/", "dv1", "dv2", "dv3", "dv4", "dv5")
}

// TestDummyArrays runs testdata/dummy/*.f90 as TestAllocatableDerived does:
// dd1, dummy arrays of derived type (dadummy.go) — assumed-shape,
// explicit-shape and assumed-size, declared lower bounds constant and not,
// intent(out), actuals that are variables, allocatables, components,
// constructors and (x); ds1, the bounds of dummy arrays of an intrinsic type
// (dummyshape.go).
func TestDummyArrays(t *testing.T) {
	runGolden(t, "testdata/dummy/", "dd1", "ds1")
}

// TestDerivedArraysRankN runs testdata/darr/*.f90 as TestDummyArrays does:
// dn1, local arrays of derived type of rank 2 and 3 (dnarray.go) — bounds,
// elements, array element order, a%c, assignment, a dimension of no elements.
func TestDerivedArraysRankN(t *testing.T) {
	runGolden(t, "testdata/darr/", "dn1")
}

// runGolden runs dir+name+".f90" for each name and compares its output with
// dir+name+".want".
func runGolden(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(dir + name + ".f90")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(dir + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			got, err := runCaught(t, string(src))
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestAllocatableDerivedGuards drives the refusals the analyser makes first:
// an intrinsic assignment of another type, or of an array to a scalar, bounds
// given to a scalar or two subscripts to an array in ALLOCATE, a variable of
// another program unit, and MOVE_ALLOC of an allocatable to itself, which
// leaves it allocated.
func TestAllocatableDerivedGuards(t *testing.T) {
	f, err := syntax.Parse("g.f90", []byte("end\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	proc := &procCode{}
	c := &compiler{file: f, cur: proc}
	dt, other := &dtype{name: "pt", idx: map[string]int{}}, &dtype{name: "q", idx: map[string]int{}}
	const what = "allocatable variable a"
	for name, g := range map[string]struct {
		l   aloc
		rhs *ex
	}{
		"another type":    {aloc{dt: dt, what: what}, &ex{k: kD, dt: other}},
		"array to scalar": {aloc{dt: dt, what: what}, &ex{k: kDA, dt: dt}},
		"not derived":     {aloc{dt: dt, rank: 1, what: what}, &ex{k: kInt}},
	} {
		if _, err := g.l.assign(c, &syntax.Ident{}, g.rhs); err == nil || !strings.Contains(err.Error(), "this assignment to the allocatable variable a is not supported yet") {
			t.Errorf("%s: %v", name, err)
		}
	}
	id, ss := &syntax.Ident{Name: "a"}, &sema.Symbol{Name: "a"}
	c.info = &sema.Info{Uses: map[*syntax.Ident]*sema.Symbol{id: ss}}
	c.syms = map[*sema.Symbol]*sym{ss: {k: kD, alloc: true, dt: dt, owner: proc}}
	o := &syntax.Index{X: id, Args: []syntax.Arg{{Value: &syntax.IntLit{Text: "2"}}}}
	if _, ok, err := c.allocateD(&syntax.Allocate{}, o, nil, false); !ok || err == nil || !strings.Contains(err.Error(), "a is a scalar") {
		t.Errorf("bounds on a scalar: %v, %v", ok, err)
	}
	c.syms[ss] = &sym{k: kDA, alloc: true, rank: 1, dt: dt, owner: proc}
	one := syntax.Arg{Value: &syntax.IntLit{Text: "1"}}
	o2 := &syntax.Index{X: id, Args: []syntax.Arg{one, one}}
	if _, ok, err := c.allocateD(&syntax.Allocate{}, o2, nil, false); !ok || err == nil || !strings.Contains(err.Error(), "a has rank 1") {
		t.Errorf("two subscripts: %v, %v", ok, err)
	}
	c.syms[ss] = &sym{k: kD, alloc: true, dt: dt, owner: &procCode{}}
	if _, _, ok, err := c.dalloc(id); ok || err == nil || !strings.Contains(err.Error(), "another program unit") {
		t.Errorf("another unit: %v, %v", ok, err)
	}
	obj := &dobj{t: dt}
	v := &cv{d: obj}
	self := aloc{at: func(*frame) (*cv, *frame) { return v, nil }, dt: dt}
	self.moveTo(self)(&frame{})
	if v.d != obj {
		t.Errorf("move_alloc(a, a) let a go")
	}
	// the analyser refuses an actual array of another type for a dummy array
	// of derived type ("Type mismatch in argument")
	if _, err := c.bindDA(&syntax.Ident{}, &ex{k: kDA, dt: other}, &sym{k: kDA, dt: dt}); err == nil || !strings.Contains(err.Error(), "the actual argument is not of type pt") {
		t.Errorf("dummy array of another type: %v", err)
	}
}

// TestAllocatableDerivedRefusals pins what is not supported, at compile time,
// and what is an error at run time: each with its own message.
func TestAllocatableDerivedRefusals(t *testing.T) {
	const decl = "type :: pt\n    integer :: x\n  end type pt\n  "
	for name, c := range map[string]struct{ src, want string }{
		"pointer":           {decl + "type(pt), pointer :: p\n  print *, associated(p)", "derived-type pointers are not supported yet"},
		"rank 2":            {decl + "type(pt), allocatable :: a(:, :)\n  allocate (a(2, 2))", "of rank 2 is not supported yet"},
		"other type-spec":   {decl + "type :: q\n    integer :: y\n  end type q\n  class(pt), allocatable :: a\n  allocate (q :: a)", "a dynamic type"},
		"stat":              {decl + "type(pt), allocatable :: a\n  integer :: s\n  allocate (a, stat=s)", "stat= in allocate is not supported yet"},
		"source of another": {decl + "type :: q\n    integer :: y\n  end type q\n  type(pt), allocatable :: a\n  allocate (a, source=q(1))", "the source of a is not a value of type pt"},
		"array source":      {decl + "type(pt), allocatable :: a\n  type(pt) :: w(2)\n  allocate (a, source=w)", "the source of a is not a value of type pt"},
		"intrinsic source":  {decl + "integer, allocatable :: k\n  allocate (k, source=1)", "source= of a value that is not of derived type"},
		"spec on intrinsic": {decl + "type(pt) :: s\n  integer, allocatable :: k(:)\n  allocate (k(2), mold=s)", "only for allocatables of derived type"},
		"source and mold":   {decl + "type(pt), allocatable :: a\n  allocate (a, source=pt(1), mold=pt(2))", "given together"},
		"no bounds":         {decl + "type(pt), allocatable :: a(:)\n  allocate (a)", "has rank 1"},
		"dealloc element":   {decl + "type(pt), allocatable :: a(:)\n  allocate (a(2))\n  deallocate (a(1))", "without bounds"},
		"move to other":     {decl + "type :: q\n    integer :: y\n  end type q\n  type(pt), allocatable :: a\n  type(q), allocatable :: b\n  call move_alloc(a, b)", "two allocatables of one type and rank"},
		"move rank":         {decl + "type(pt), allocatable :: a, b(:)\n  call move_alloc(a, b)", "two allocatables of one type and rank"},
		"refused source":    {decl + "type(pt), allocatable :: a\n  complex(8) :: c\n  c = 1\n  allocate (a, source=pt(int(abs(tan(c)))))", "tan of a complex argument"},
		"allocated element": {decl + "type(pt), allocatable :: a(:)\n  print *, allocated(a(1))", "allocated takes the whole of a, not an element"},
		"move from fixed":   {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: v\n  type(pt), allocatable :: b(:)\n  call move_alloc(v%a, b)", "is not allocatable"},
		"move to fixed":     {decl + "type :: g\n    type(pt) :: a(2)\n  end type g\n  type(g) :: v\n  type(pt), allocatable :: b(:)\n  call move_alloc(b, v%a)", "is not allocatable"},
		"alloc dummy":       {decl + "type(pt), allocatable :: x\n  call s(x)\ncontains\n  subroutine s(a)\n    type(pt), allocatable :: a\n  end subroutine s", "dummy argument a: only scalar dummy arguments"},
		"array result":      {decl + "print *, size(f())\ncontains\n  function f() result(r)\n    type(pt), allocatable :: r(:)\n    allocate (r(1))\n  end function f", "an allocatable array result of derived type"},
		"dummy refused hi":  {decl + "type(pt) :: w(2)\n  call s((1d0, 0d0), w)\ncontains\n  subroutine s(c, a)\n    complex(8) :: c\n    type(pt) :: a(int(abs(tan(c))))\n  end subroutine s", "tan of a complex argument"},
		"dummy refused lo":  {decl + "type(pt) :: w(2)\n  call s((1d0, 0d0), w)\ncontains\n  subroutine s(c, a)\n    complex(8) :: c\n    type(pt) :: a(int(abs(tan(c))):2)\n  end subroutine s", "tan of a complex argument"},
		"dummy dim stmt":    {decl + "type(pt) :: w(2)\n  call s(2, w)\ncontains\n  subroutine s(n, a)\n    integer :: n\n    type(pt) :: a\n    dimension a(n)\n  end subroutine s", "bounds that are not constant need to be in its type declaration"},
		"real dim stmt":     {"real :: w(2)\n  call s(2, w)\ncontains\n  subroutine s(n, a)\n    integer :: n\n    real :: a\n    dimension a(n:)\n  end subroutine s", "bounds that are not constant need to be in its type declaration"},
		"real refused hi":   {"real :: w(2)\n  call s((1d0, 0d0), w)\ncontains\n  subroutine s(c, a)\n    complex(8) :: c\n    real :: a(int(abs(tan(c))))\n  end subroutine s", "tan of a complex argument"},
		"real refused lo":   {"real :: w(2)\n  call s((1d0, 0d0), w)\ncontains\n  subroutine s(c, a)\n    complex(8) :: c\n    real :: a(int(abs(tan(c))):2)\n  end subroutine s", "tan of a complex argument"},
		"dummy dim stmt lo": {decl + "type(pt) :: w(2)\n  call s(2, w)\ncontains\n  subroutine s(n, a)\n    integer :: n\n    type(pt) :: a\n    dimension a(n:)\n  end subroutine s", "bounds that are not constant need to be in its type declaration"},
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
	for name, c := range map[string]struct{ src, want string }{
		"read scalar":       {decl + "type(pt), allocatable :: a\n  print *, a%x", "the allocatable variable a is not allocated"},
		"read array":        {decl + "type(pt), allocatable :: a(:)\n  print *, size(a)", "the allocatable variable a is not allocated"},
		"allocate twice":    {decl + "type(pt), allocatable :: a\n  allocate (a)\n  allocate (a)", "the allocatable variable a is already allocated"},
		"allocate array 2x": {decl + "type(pt), allocatable :: a(:)\n  allocate (a(1))\n  allocate (a(2))", "the allocatable variable a is already allocated"},
		"deallocate twice":  {decl + "type(pt), allocatable :: a(:)\n  allocate (a(1))\n  deallocate (a)\n  deallocate (a)", "the allocatable variable a is not allocated"},
		"dealloc scalar":    {decl + "type(pt), allocatable :: a\n  deallocate (a)", "the allocatable variable a is not allocated"},
		"extent past bound": {decl + "type(pt), allocatable :: a(:)\n  integer(8) :: n\n  n = 4000000000_8\n  allocate (a(n))", "array extent 1:4000000000 of a is out of range"},
		"source extent":     {decl + "type(pt), allocatable :: a(:)\n  type(pt) :: w(2)\n  allocate (a(3), source=w)", "the source of extent 2 does not conform to the allocatable variable a of extent 3"},
		"scalar no shape":   {decl + "type(pt), allocatable :: a(:)\n  a = pt(1)", "a scalar gives it no shape"},
		"result unalloc":    {decl + "print *, f()\ncontains\n  function f() result(r)\n    type(pt), allocatable :: r\n  end function f", "the result of f is not allocated"},
		"subscript past":    {decl + "type(pt), allocatable :: a(:)\n  allocate (a(0:1))\n  a(2)%x = 1", "subscript 1 of a is 2, outside 0:1"},
		"dummy too long":    {decl + "type(pt) :: w(2)\n  call s(3, w)\ncontains\n  subroutine s(n, a)\n    integer :: n\n    type(pt) :: a(n)\n  end subroutine s", "dummy array a has 3 elements, more than the 2 of its actual argument"},
		"dummy huge":        {decl + "type(pt) :: w(2)\n  call s(4000000000_8, w)\ncontains\n  subroutine s(n, a)\n    integer(8) :: n\n    type(pt) :: a(n)\n  end subroutine s", "dummy array a: extent out of range"},
		"real dummy huge":   {"real :: w(2)\n  call s(4000000000_8, w)\ncontains\n  subroutine s(n, a)\n    integer(8) :: n\n    real :: a(n)\n  end subroutine s", "dummy array a: extent out of range"},
		"dummy subscript":   {decl + "type(pt) :: w(2)\n  call s(w)\ncontains\n  subroutine s(a)\n    type(pt) :: a(0:)\n    a(2)%x = 1\n  end subroutine s", "subscript 1 of a is 2, outside 0:1"},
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
