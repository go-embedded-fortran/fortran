! allocatable scalars of derived type: allocate, deallocate, allocated,
! assignment that allocates, a CLASS(t) variable taken as its declared type,
! a function with an allocatable result, an object passed to a dummy
module m
  implicit none
  type :: pt
    integer :: x = 7
    real(8) :: r
    integer, allocatable :: k(:)
  end type pt
  type(pt), allocatable :: g
contains
  function mk(n) result(p)
    integer, intent(in) :: n
    type(pt), allocatable :: p
    allocate (p)
    p%x = n
    p%r = n / 2d0
  end function mk
  subroutine bump(q)
    type(pt), intent(inout) :: q
    q%x = q%x + 100
  end subroutine bump
end module m

program dv1
  use m
  implicit none
  type(pt), allocatable :: a, b
  class(pt), allocatable :: c
  print *, allocated(a), allocated(b), allocated(c), allocated(g)
  allocate (a)
  print *, allocated(a), a%x
  a%r = 1.5d0
  allocate (a%k(3))
  a%k = [1, 2, 3]
  b = a
  print *, allocated(b), b%x, b%r, b%k
  b%k(2) = 20
  print *, a%k, b%k
  deallocate (a)
  print *, allocated(a), allocated(b)
  a = mk(4)
  print *, a%x, a%r, allocated(a%k)
  call bump(a)
  print *, a%x
  allocate (c)
  c%x = 3
  c%r = 0
  print *, c%x
  c = a
  print *, c%x, c%r
  g = b
  call touch()
  print *, g%x, g%k
  deallocate (b, c)
  print *, allocated(b), allocated(c)
  allocate (pt :: b)
  print *, b%x, allocated(b%k)
contains
  subroutine touch()
    g%x = g%x + 1
  end subroutine touch
end program dv1
