package eval

import (
	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// Dummy arrays of derived type (F2018 15.5.2.4): a rank-1 dummy argument whose
// elements are objects of a derived type. The dummy is associated with the
// objects of the actual argument themselves (bind), so what the procedure
// does to an element it does to the actual's. An assumed-shape (:) or
// assumed-size (*) dummy takes the extent of the actual; an explicit-shape
// one takes the first elements of the actual in array element order
// (sequence association, F2018 15.5.2.11), as explicitShapeDummy does for
// arrays of an intrinsic type. Its lower bound is the declared one, 1 when
// none is given (F2018 8.5.8.3), kept in ints[dlbAt] since an explicit one
// may be an expression.

// declDADummy gives the rank-1 dummy array of derived type s its slot, and
// the code that takes the bounds when the procedure starts, after its
// arguments are bound.
func (c *compiler) declDADummy(ss *sema.Symbol, e syntax.Node, s *sym) error {
	dm := ss.Dims[0]
	s.k, s.slot, s.rank = kDA, c.cur.nDAs, 1
	c.cur.nDAs++
	s.dlbDyn, s.dlbAt = true, c.cur.nInts
	c.cur.nInts++
	// sema gives an absent lower bound as the constant 1, except for (:), and
	// a bound that is not constant as not known; (:) is Deferred alone, (lo:)
	// is also AssumedShape
	lo := func(*frame) int64 { return 1 }
	if dm.LoKnown {
		l := dm.Lo
		lo = func(*frame) int64 { return l }
	}
	var hi intFn // nil: the extent of the actual
	hasHi := !dm.Deferred && !dm.Assumed
	if hasHi && dm.HiKnown {
		h := dm.Hi
		hi = func(*frame) int64 { return h }
	}
	needLo := !dm.LoKnown && dm.AssumedShape == dm.Deferred
	needHi := hasHi && !dm.HiKnown
	if needLo || needHi {
		if len(c.dimSyntax) != 1 || needLo && c.dimSyntax[0].Lo == nil || needHi && c.dimSyntax[0].Hi == nil {
			return c.errf(e, "dummy array %s: bounds that are not constant need to be in its type declaration", ss.Name)
		}
		sd := c.dimSyntax[0]
		c.cur.afterDecls = append(c.cur.afterDecls, func() error {
			if needHi {
				h, err := c.intExpr(sd.Hi)
				if err != nil {
					return err
				}
				hi = h
			}
			if needLo {
				l, err := c.intExpr(sd.Lo)
				if err != nil {
					return err
				}
				lo = l
			}
			return nil
		})
	}
	slot, at, name, out := s.slot, s.dlbAt, ss.Name, ss.Intent == "out"
	c.cur.init = append(c.cur.init, func(f *frame) {
		// never nil: every actual array of derived type is (reading an
		// unallocated allocatable fails), and an optional dummy array is refused
		a := f.das[slot]
		l := lo(f)
		if hi != nil {
			n, ok := daExtent(l, hi(f))
			if !ok {
				fail(f, "dummy array %s: extent out of range (more than %d elements)", name, MaxArrayElems/16)
			}
			if n > len(a) {
				fail(f, "dummy array %s has %d elements, more than the %d of its actual argument", name, n, len(a))
			}
			a = a[:n:n]
			f.das[slot] = a
		}
		f.ints[at] = l
		if out {
			// an intent(out) dummy becomes undefined, its default
			// initialisation aside (F2018 8.5.10), the elements it has only
			for _, o := range a {
				o.becomeOut(f)
			}
		}
	})
	c.syms[ss] = s
	return nil
}

// bindDA associates the actual argument v (a, as written) with the dummy
// array of derived type ps: the dummy holds the actual's objects; (x) is a
// value, so the dummy gets copies of them.
func (c *compiler) bindDA(a syntax.Expr, v *ex, ps *sym) (binding, error) {
	if v.dt != ps.dt {
		return binding{}, c.errf(a, "the actual argument is not of type %s", ps.dt.name)
	}
	fn, slot := v.da, ps.slot
	if _, paren := a.(*syntax.Paren); paren {
		src, t := fn, v.dt
		fn = func(f *frame) []*dobj { return copyObjs(f, t, nil, src(f)) }
	}
	return binding{set: func(f, cf *frame) { cf.das[slot] = fn(f) }}, nil
}
