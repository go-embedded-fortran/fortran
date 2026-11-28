! zero-sized array components of derived type, and the copy of an object whose
! allocatable component is not allocated
program da3
  implicit none
  type :: pt
    integer :: x
  end type pt
  type :: g
    type(pt), allocatable :: a(:)
    type(pt) :: z(0)
  end type g
  type(g) :: v, w
  w = v
  print *, allocated(w%a), size(w%z)
  allocate (v%a(3:2))
  print *, allocated(v%a), size(v%a), lbound(v%a), ubound(v%a)
  w = v
  print *, allocated(w%a), size(w%a)
  deallocate (v%a)
  w = v
  print *, allocated(w%a)
end program da3
