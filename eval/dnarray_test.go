package eval

import (
	"strings"
	"testing"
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
