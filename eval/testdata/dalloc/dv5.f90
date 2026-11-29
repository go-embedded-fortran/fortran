! A structure constructor given, for an allocatable component, an entity that
! is not allocatable: a fixed-size array component of derived type and a named
! constant array, a variable and a part of an array of derived type. The component is allocated with the value (F2018 7.5.10).
program dv5
  implicit none
  type :: p
    integer :: v
  end type
  type :: fixed
    type(p) :: a(2)
  end type
  type :: holder
    type(p), allocatable :: k(:)
    integer, allocatable :: n(:)
  end type
  integer, parameter :: c(3) = [7, 8, 9]
  integer :: iv(2)
  type(fixed) :: src
  type(holder) :: h
  src%a(1)%v = 4
  src%a(2)%v = 5
  h = holder(src%a, c)
  print *, allocated(h%k), size(h%k), h%k(1)%v, h%k(2)%v
  print *, allocated(h%n), size(h%n), h%n
  iv = [1, 2]
  h = holder(src%a, iv)
  print *, allocated(h%n), size(h%n), h%n
  h = holder(src%a, src%a%v)
  ! gfortran 15.2.0 stops with "list_formatted_write(): Bad type" on h%n
  ! printed whole here; its elements print.
  print *, allocated(h%n), size(h%n), h%n(1), h%n(2)
end program
