! a structure constructor given unallocated allocatables for its allocatable
! components leaves them unallocated (F2018 7.5.10 p7); allocated ones are
! copied with their bounds
program dv4
  implicit none
  type :: pt
    integer :: x
  end type pt
  type :: holder
    integer, allocatable :: k(:, :)
    type(pt), allocatable :: q(:)
  end type holder
  type :: outer
    type(holder), allocatable :: h(:)
  end type outer
  integer, allocatable :: yy(:, :)
  type(pt), allocatable :: bar(:)
  type(holder), allocatable :: hs(:)
  type(holder) :: x, y
  type(outer) :: o
  x = holder(yy, bar)
  print *, allocated(x%k), allocated(x%q)
  o = outer(hs)
  print *, allocated(o%h)
  allocate (yy(2, 2), bar(0:1))
  yy = reshape([10, 20, 30, 40], [2, 2])
  bar(0)%x = 5
  bar(1)%x = 6
  y = holder(yy, bar)
  print *, allocated(y%k), allocated(y%q), y%k, lbound(y%q), y%q%x
  hs = [y, x]
  o = outer(hs)
  print *, allocated(o%h), size(o%h), allocated(o%h(1)%q), allocated(o%h(2)%q)
end program dv4
