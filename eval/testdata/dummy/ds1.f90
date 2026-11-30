! The bounds of dummy arrays of an intrinsic type: a lower bound that is not
! constant, an assumed-shape dummy with a declared lower bound, assumed-size
! dummies of rank 1 and 2 (sequence association, F2018 15.5.2.11), and
! explicit shapes of rank 2 given a rank-1 actual.
program ds1
  implicit none
  real :: w(6)
  integer :: k(2, 3)
  w = [1, 2, 3, 4, 5, 6]
  k = reshape([1, 2, 3, 4, 5, 6], [2, 3])
  call s(3, w, w)
  call t(w, w)
  call u(k, 1)
  call ex(w, 3)
  call z(w)
contains
  subroutine z(a)
    real :: a(5:2)
    print *, size(a), lbound(a, 1), ubound(a, 1)
  end subroutine z

  subroutine s(m, a, b)
    integer :: m
    real :: a(m:5), b(0:)
    print *, lbound(a, 1), ubound(a, 1), a(m), size(a)
    print *, lbound(b, 1), ubound(b, 1), b(1)
    b(0) = 10
  end subroutine s

  subroutine t(a, b)
    real :: a(2, *), b(0:*)
    print *, a(1, 3), a(2, 2), lbound(b, 1), b(1), lbound(a, 2)
  end subroutine t

  subroutine u(a, lo)
    integer :: lo
    integer :: a(lo:, -1:)
    print *, lbound(a), ubound(a), a(1, -1), a(2, 1)
  end subroutine u

  subroutine ex(a, n)
    integer :: n
    real :: a(2, n)
    print *, shape(a), a(2, 1), a(1, n)
  end subroutine ex
end program ds1
