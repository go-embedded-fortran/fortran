package eval

import (
	"os"
	"strings"
	"testing"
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
	for _, name := range []string{"da1", "da2"} {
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
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runExact(t, "program p\n  implicit none\n  "+c.src+"\nend program p\n")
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
		"read unallocated": {adecl + "print *, v%a(1)%x", "the allocatable component a is not allocated"},
		"deallocate twice": {adecl + "allocate (v%a(1))\n  deallocate (v%a)\n  deallocate (v%a)", "the allocatable component a is not allocated"},
		"allocate twice":   {adecl + "allocate (v%a(1))\n  allocate (v%a(2))", "the allocatable component a is already allocated"},
		"subscript past":   {adecl + "allocate (v%a(0:1))\n  v%a(2)%x = 1", "subscript 1 of a is 2, outside 0:1"},
		"not conformable":  {decl + "type :: g\n    type(pt) :: a(3)\n  end type g\n  type(g) :: v\n  type(pt) :: w(2)\n  w(1) = pt(1)\n  w(2) = pt(2)\n  v%a = w", "not conformable"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runExact(t, "program p\n  implicit none\n  "+c.src+"\nend program p\n")
			if err == nil {
				t.Fatal("ran without the error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("failed for another reason: %v", err)
			}
		})
	}
}
