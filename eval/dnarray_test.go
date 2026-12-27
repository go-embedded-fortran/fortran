package eval

import (
	"strings"
	"testing"

	"github.com/go-embedded-fortran/fortran/syntax"
)

// TestDerivedArraysRankNRefusals pins what dnarray.go does not take: each is
// refused with its own message, never run as a rank-1 array.
func TestDerivedArraysRankNRefusals(t *testing.T) {
	const decl = "type :: pt\n    integer :: x\n    real :: r\n  end type pt\n  type :: hv\n    integer :: v(3)\n  end type hv\n  type(pt) :: a(2, 3), b(3, 2), s(6)\n  type(hv) :: h(2, 2)\n  integer :: n\n  "
	for name, c := range map[string]struct{ src, want string }{
		"dummy":                {decl + "call q(a)\ncontains\n  subroutine q(z)\n    type(pt) :: z(2, 3)\n  end subroutine q", "a dummy array of derived type of rank 2 is not supported yet"},
		"allocatable":          {decl + "type(pt), allocatable :: z(:, :)", "an allocatable array of derived type of rank 2 is not supported yet"},
		"initialised":          {"type :: q\n    integer :: x\n  end type q\n  type(q) :: z(2, 2) = q(1)", "an array of derived type needs constant bounds and no initialisation"},
		"bound not const":      {decl + "type(pt) :: z(n, 2)", "an array of derived type needs constant bounds"},
		"too large":            {decl + "type(pt) :: z(5000, 5000)", "the array is too large"},
		"extent too large":     {decl + "type(pt) :: z(4000000000_8, 2)", "the array is too large"},
		"rank 8":               {decl + "type(pt) :: z(1, 1, 1, 1, 1, 1, 1, 1)", "of rank 8 is not supported"},
		"section":              {decl + "print *, a(1:2, 1)", "sections of arrays of derived type are not supported yet"},
		"section element":      {decl + "a(:, 1)%x = 1", "sections of arrays of derived type are not supported yet"},
		"whole to rank 1":      {decl + "call q(a)\ncontains\n  subroutine q(z)\n    type(pt) :: z(6)\n  end subroutine q", "differ in type"},
		"scalar to array":      {decl + "a = a(1, 1)", "this assignment to an array of derived type is not supported yet"},
		"array component":      {decl + "print *, h%v", "of an array of derived type of rank 2 is not supported yet"},
		"reshape":              {decl + "s = reshape(a, [6])", "reshape of an array of derived type of rank 2 is not supported yet"},
		"transpose":            {decl + "b = transpose(a)", "transpose of an array of derived type of rank 2 is not supported yet"},
		"pack":                 {decl + "s = pack(a, .true.)", "pack of an array of derived type of rank 2 is not supported yet"},
		"subscript expression": {decl + "print *, a(maxloc([1, 2], 1), 1)", "not supported"},
		"function":             {decl + "b = f()\ncontains\n  function f()\n    type(pt) :: f(3, 2)\n  end function f", "of derived type"},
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
		"subscript 1 high": {decl + "n = 3\n  a(n, 1)%x = 1", "subscript 1 of a is 3, outside 1:2"},
		"subscript 2 low":  {decl + "n = 0\n  print *, a(1, n)", "subscript 2 of a is 0, outside 1:3"},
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

// TestDerivedArrayRankNGuards drives the refusals the analyser makes first, and
// the one a symbol of another program unit would reach: a name that is not in
// the frames of the unit, a wrong subscript count, a keyword or an absent
// subscript, and a component the type does not have.
func TestDerivedArrayRankNGuards(t *testing.T) {
	f, err := syntax.Parse("g.f90", []byte("end\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &compiler{file: f, cur: &procCode{}}
	own := &sym{k: kDN, rank: 2, owner: c.cur, dlbs: []int64{1, 1}, dexts: []int{2, 2}, dt: &dtype{name: "pt", idx: map[string]int{}}}
	foreign := &sym{k: kDN, rank: 2, owner: &procCode{}, dt: own.dt}
	id := &syntax.Ident{Name: "a"}
	if _, err := c.dnIdent(id, foreign); err == nil || !strings.Contains(err.Error(), "another program unit") {
		t.Errorf("a variable of another program unit: %v", err)
	}
	if _, err := c.dnElement(&syntax.Index{}, id, foreign); err == nil || !strings.Contains(err.Error(), "another program unit") {
		t.Errorf("an element of a variable of another program unit: %v", err)
	}
	one := syntax.Arg{Value: &syntax.IntLit{Text: "1"}}
	for name, c2 := range map[string]struct {
		args []syntax.Arg
		want string
	}{
		"one subscript":  {[]syntax.Arg{one}, "has rank 2"},
		"three":          {[]syntax.Arg{one, one, one}, "has rank 2"},
		"keyword first":  {[]syntax.Arg{{Keyword: "i", Value: one.Value}, one}, "not an expression"},
		"no value first": {[]syntax.Arg{{}, one}, "not an expression"},
	} {
		err := guarded(t, name, func() error { _, err := c.dnElement(&syntax.Index{Args: c2.args}, id, own); return err })
		if err == nil || !strings.Contains(err.Error(), c2.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	x, err := c.dnIdent(id, own)
	if err != nil {
		t.Fatal(err)
	}
	err = guarded(t, "unknown component", func() error {
		_, err := c.dnComponent(&syntax.Component{Name: syntax.Ident{Name: "zz"}}, x)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "has no component zz") {
		t.Errorf("an unknown component: %v", err)
	}
}

// guarded runs fn and turns a panic into a test failure that names the guard:
// the compiler of these tests has no analyser information, so an input that
// gets past a missing guard crashes further on, and the failure must be an
// assertion about the guard, not a crash.
func guarded(t *testing.T, name string, fn func() error) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: the guard is missing, the input went on and crashed: %v", name, r)
			err = nil
		}
	}()
	return fn()
}

// TestBoundedMul pins the order of boundedMul on a 32-bit integer, where the
// product of two extents below 2^24 wraps: 4097*2^23 = 2^35+2^23 wraps to 2^23,
// below the limit 2^24, and 4096*2^23 wraps to 0. Both must be refused.
func TestBoundedMul(t *testing.T) {
	const lim = int32(MaxArrayElems / 16)
	for _, c := range []struct {
		n, x, want int32
		ok         bool
	}{
		{4097, 8388608, 0, false},
		{4096, 8388608, 0, false},
		{4096, 4096, 1 << 24, true},
		{4097, 4096, 0, false},
		{0, 8388607, 0, true},
		{8388607, 0, 0, true},
		{1, lim, lim, true},
		{2, lim, 0, false},
	} {
		if got, ok := boundedMul(c.n, c.x, lim); got != c.want || ok != c.ok {
			t.Errorf("boundedMul(%d, %d, %d) = %d, %v, want %d, %v", c.n, c.x, lim, got, ok, c.want, c.ok)
		}
	}
	if _, ok := boundedMul(int64(1<<40), int64(1<<40), int64(1<<62)); ok {
		t.Error("boundedMul on int64: 2^80 is accepted")
	}
}

// TestDerivedArrayRankNShapes: two shapes that differ are refused even though
// the analyser has already refused them for constant bounds.
func TestDerivedArrayRankNShapes(t *testing.T) {
	f, err := syntax.Parse("g.f90", []byte("end\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &compiler{file: f, cur: &procCode{}}
	dt := &dtype{name: "pt"}
	mk := func(exts ...int) *ex { return &ex{k: kDN, dt: dt, rank: len(exts), dexts: exts} }
	if _, err := c.assignDN(&syntax.Ident{}, mk(2, 3), mk(2, 4)); err == nil || !strings.Contains(err.Error(), "not conformable") {
		t.Errorf("shapes (2 3) and (2 4): %v", err)
	}
	if _, err := c.assignDN(&syntax.Ident{}, mk(2, 3), mk(2, 3)); err != nil {
		t.Errorf("equal shapes: %v", err)
	}
}
