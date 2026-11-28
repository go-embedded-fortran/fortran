! allocatable array components of derived type: allocate with and without a
! lower bound, allocated, deallocate, reallocation on assignment taking the
! value's bounds, the copy of an object that holds one, intent(out)
program da2
  implicit none
  type :: node
    integer :: v
  end type node
  type :: list
    integer :: n
    type(node), allocatable :: items(:)
  end type list
  type(list) :: a, b
  integer :: i
  print *, allocated(a%items)
  allocate (a%items(3))
  print *, allocated(a%items), size(a%items), lbound(a%items), ubound(a%items)
  do i = 1, 3
    a%items(i)%v = i * i
  end do
  a%n = 3
  b = a
  b%items(1)%v = -5
  print *, a%items(1)%v, b%items(1)%v, size(b%items)
  deallocate (a%items)
  print *, allocated(a%items), allocated(b%items)
  allocate (a%items(-2:1))
  do i = -2, 1
    a%items(i)%v = 7 + i
  end do
  print *, lbound(a%items), ubound(a%items), a%items(-2)%v, a%items(1)%v
  ! reallocated: another extent, the bounds of the value
  b%items = a%items
  print *, size(b%items), lbound(b%items), b%items(-2)%v, b%items(1)%v
  ! same extent: assigned in place, the bounds kept
  deallocate (a%items)
  allocate (a%items(5:8))
  do i = 5, 8
    a%items(i)%v = i * 100
  end do
  b%items = a%items
  print *, lbound(b%items), b%items(-2)%v, b%items(1)%v
  ! the component of an object assigned to itself through an element
  b%items(-1) = b%items(1)
  print *, b%items(-1)%v
  call reset(b)
  print *, allocated(b%items), b%n
  b = list(4, [node(8), node(9)])
  print *, b%n, size(b%items), b%items(2)%v
  b = list(5, a%items)
  print *, b%n, lbound(b%items), b%items(7)%v
contains
  subroutine reset(x)
    type(list), intent(out) :: x
    x%n = -1
  end subroutine reset
end program da2
