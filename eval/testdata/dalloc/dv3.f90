! allocate with SOURCE= and MOLD=, a type-spec naming the declared type,
! move_alloc between variables and from a component, an allocatable array
! component allocated from a source
program dv3
  implicit none
  type :: pt
    integer :: x = -1
  end type pt
  type :: box
    type(pt), allocatable :: p(:)
  end type box
  type(pt), allocatable :: a, b, v(:), w(:)
  type(pt) :: q(3)
  type(box) :: bx
  integer :: i
  do i = 1, 3
    q(i)%x = i
  end do
  allocate (a, source=pt(42))
  print *, a%x
  allocate (b, mold=a)
  print *, b%x
  allocate (v, source=q)
  print *, size(v), lbound(v), v%x
  allocate (w(0:2), source=pt(8))
  print *, lbound(w), w%x
  deallocate (w)
  allocate (w(3), mold=v)
  print *, size(w), w%x
  deallocate (w)
  allocate (pt :: w(2))
  print *, w%x
  call move_alloc(v, w)
  print *, allocated(v), allocated(w), size(w), w%x
  call move_alloc(a, b)
  print *, allocated(a), b%x
  allocate (bx%p(2:3), source=[q(2), q(3)])
  print *, lbound(bx%p), bx%p%x
  call move_alloc(bx%p, v)
  print *, allocated(bx%p), lbound(v), v%x
end program dv3
