! array components of derived type, of constant bounds: element assignment
! and reads, whole assignment of the component, of the object, a structure
! constructor, size and the bounds, a lower bound other than 1, print
program da1
  implicit none
  type :: pt
    integer :: x
    real(8) :: y
  end type pt
  type :: bag
    integer :: count
    type(pt) :: p(3)
    type(pt) :: q(0:1)
  end type bag
  type(bag) :: b, c
  type(pt) :: w(3)
  integer :: i
  b%count = 0
  do i = 1, 3
    b%p(i)%x = i * 10
    b%p(i)%y = i / 4d0
    b%count = b%count + 1
  end do
  b%q(0) = pt(-1, 0.5d0)
  b%q(1) = b%p(2)
  print *, b%count, b%p(2)%x, b%p(3)%y
  print *, b%q(0)%x, b%q(1)%x, b%q(1)%y
  print *, size(b%p), lbound(b%q), ubound(b%q), shape(b%p)
  print *, b%p
  c = b
  c%p(1)%x = 99
  print *, b%p(1)%x, c%p(1)%x, c%q(0)%y
  ! the component reassigned from itself, reversed through a temporary
  w(1) = b%p(3)
  w(2) = b%p(2)
  w(3) = b%p(1)
  b%p = w
  print *, b%p(1)%x, b%p(3)%x
  ! a whole array variable given the component
  w = b%p
  print *, w(1)%x, w(3)%x
  c = bag(7, [pt(1, 1d0), pt(2, 2d0), pt(3, 3d0)], [pt(4, 4d0), pt(5, 5d0)])
  print *, c%count, c%p(3)%x, c%q(1)%y
  call show(c%p(2))
  call bump(c%p(2))
  print *, c%p(2)%x
contains
  subroutine show(v)
    type(pt), intent(in) :: v
    print *, 'show', v%x, v%y
  end subroutine show
  subroutine bump(v)
    type(pt), intent(inout) :: v
    v%x = v%x + 100
  end subroutine bump
end program da1
