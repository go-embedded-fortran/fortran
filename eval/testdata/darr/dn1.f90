program dn1
  implicit none
  type :: pt
    integer :: i = 5
    real :: r = 0.5
    logical :: l = .false.
  end type pt
  type(pt) :: a(0:5, 2:8), d(2, 3), b(2, 3), c(2, 0:-1), t(2, 2, 2), u(-1:0, 0:1, 3:3)
  integer :: i, j, k
  print *, lbound(a), ubound(a), size(a), shape(a)
  print *, lbound(a, 1), lbound(a, 2), ubound(a, 1), ubound(a, 2), size(a, 1), size(a, 2)
  print *, lbound(a%i), ubound(a%i), size(a%i), shape(a%i)
  print *, lbound(a%r, 2), ubound(a%r, 2), size(a%l)
  print *, lbound(c), ubound(c), size(c), shape(c), size(c%i)
  print *, lbound(u), ubound(u), size(u), shape(u)
  print *, a(0, 2)%i, a(5, 8)%r, a(3, 4)%l
  do j = 1, 3
    do i = 1, 2
      d(i, j)%i = 10 * i + j
      d(i, j)%r = real(i) / real(j)
      d(i, j)%l = mod(i + j, 2) == 0
    end do
  end do
  print *, d
  print *, d%i
  print *, d%r
  print *, d%l
  print *, sum(d%i), maxval(d%r), count(d%l)
  b = d
  d(1, 1)%i = -1
  print *, b(1, 1)%i, d(1, 1)%i
  print *, b
  d = b
  print *, d(1, 1)
  d(2, 3) = d(1, 1)
  d(2, 3)%i = 99
  print *, d(2, 3), d(1, 1)
  k = 0
  do j = 1, 2
    do i = 1, 2
      t(i, j, 1)%i = k
      t(i, j, 2)%i = k + 100
      k = k + 1
    end do
  end do
  print *, t%i
  print *, t(2, 1, 2)
  print *, shape(t), size(t, 3)
  u(0, 1, 3)%i = 7
  print *, u(0, 1, 3), u(-1, 0, 3)%i
  c = c
  print *, size(c), 'done'
end program dn1
