! Dummy arrays of derived type of rank 1: assumed-shape, explicit-shape and
! assumed-size, TYPE and CLASS, with declared lower bounds, intent(out) and a
! default initialisation, actual arguments that are variables, allocatables,
! components, constructors and (x).
module m
  implicit none
  type :: pt
    integer :: x = -1
    real :: w
  end type
  type :: box
    type(pt) :: in(3)
    type(pt), allocatable :: more(:)
  end type
contains
  integer function total(a)
    type(pt), intent(in) :: a(:)
    integer :: i
    total = 0
    do i = 1, size(a)
      total = total + a(i)%x
    end do
  end function

  subroutine bump(a, by)
    class(pt), intent(inout) :: a(:)
    integer, intent(in) :: by
    integer :: i
    do i = lbound(a, 1), ubound(a, 1)
      a(i)%x = a(i)%x + by
    end do
  end subroutine

  subroutine from0(a)
    type(pt), intent(in) :: a(0:)
    print *, 'from0', lbound(a, 1), ubound(a, 1), a(0)%x, a(ubound(a, 1))%x
  end subroutine

  subroutine firstn(n, a)
    integer, intent(in) :: n
    type(pt), intent(inout) :: a(n)
    print *, 'firstn', size(a), lbound(a, 1), ubound(a, 1), total(a)
    a(n)%x = 100
  end subroutine

  subroutine fixed(a)
    type(pt), intent(in) :: a(2:3)
    print *, 'fixed', lbound(a, 1), ubound(a, 1), size(a), a(2)%x, a(3)%x
  end subroutine

  subroutine span(m, n, a)
    integer, intent(in) :: m, n
    type(pt), intent(in) :: a(m:n)
    print *, 'span', lbound(a, 1), ubound(a, 1), a(m)%x, a(n)%x
  end subroutine

  subroutine fromm(m, a, b)
    integer, intent(in) :: m
    type(pt), intent(in) :: a(m:), b(m:*)
    print *, 'fromm', lbound(a, 1), ubound(a, 1), a(m)%x, b(m + 1)%x
  end subroutine

  subroutine star(a)
    type(pt), intent(in) :: a(*)
    print *, 'star', a(1)%x, a(2)%x
  end subroutine

  subroutine reset(a)
    type(pt), intent(out) :: a(:)
    print *, 'reset', size(a), a(1)%x
  end subroutine

  subroutine both(a, b)
    type(pt), intent(inout) :: a(:)
    type(pt), intent(in) :: b(:)
    a(1)%x = 50
    print *, 'both', b(1)%x
  end subroutine

  subroutine pass(a)
    type(pt), intent(inout) :: a(:)
    call bump(a, 1000)
  end subroutine
end module

program dd1
  use m
  implicit none
  type(pt) :: v(4)
  type(pt), allocatable :: al(:)
  type(box) :: bx
  integer :: i
  do i = 1, 4
    v(i)%x = i
    v(i)%w = 0.5 * i
  end do
  print *, total(v)
  call bump(v, 10)
  print *, v%x
  call from0(v)
  call firstn(2, v)
  print *, v%x
  call fixed(v)
  call star(v)
  call span(-1, 1, v)
  call fromm(5, v, v)
  allocate (al(3))
  do i = 1, 3
    al(i)%x = 6 + i
  end do
  call bump(al, 1)
  print *, al%x, total(al)
  do i = 1, 3
    bx%in(i)%x = i
  end do
  call bump(bx%in, 5)
  print *, bx%in%x
  allocate (bx%more(2))
  bx%more(1)%x = 4
  bx%more(2)%x = 6
  call bump(bx%more, 2)
  print *, bx%more%x
  print *, total([pt(3, 1.0), pt(4, 2.0)])
  call both(v, (v))
  print *, v(1)%x
  call pass(v)
  print *, v%x
  call reset(al)
  print *, al%x
end program
