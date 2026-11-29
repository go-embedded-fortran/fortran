! allocatable rank-1 arrays of derived type: allocate with and without a
! lower bound, size and bounds, elements, reallocation on assignment (another
! extent: the bounds of the value) and assignment in place, a scalar
! assigned to every element, an array constructor, deallocate, and an array
! allocated empty
program dv2
  implicit none
  type :: pt
    integer :: x
    character(len=3) :: s = 'abc'
  end type pt
  type(pt), allocatable :: a(:), b(:)
  class(pt), allocatable :: c(:)
  integer :: i
  print *, allocated(a), allocated(c)
  allocate (a(3))
  do i = 1, 3
    a(i)%x = 10 * i
  end do
  print *, size(a), lbound(a), ubound(a), a%x
  allocate (b(-1:0))
  print *, lbound(b), ubound(b), b(-1)%s
  b = a
  print *, size(b), lbound(b), ubound(b), b(3)%x
  b(1)%x = 99
  print *, a(1)%x, b(1)%x
  a(2)%x = 0
  print *, a%x
  b = [pt(1, 'x'), pt(2, 'y'), pt(3, 'z')]
  print *, lbound(b), b%x, b(2)%s
  b = pt(5, 'q')
  print *, b%x, b(3)%s
  c = b
  print *, size(c), c(1)%x
  deallocate (a, b)
  print *, allocated(a), allocated(b)
  allocate (a(5:4))
  print *, allocated(a), size(a), lbound(a), ubound(a)
  b = a
  print *, allocated(b), size(b), lbound(b)
end program dv2
