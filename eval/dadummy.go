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
	lo := func(*frame) int64 { return 1 }
	if dm.LoKnown {
		l := dm.Lo
		lo = func(*frame) int64 { return l }
	}
	var hi intFn // nil: the extent of the actual
	switch {
	case dm.Deferred || dm.AssumedShape || dm.Assumed:
	case dm.HiKnown && (dm.LoKnown || dm.Lo == 0):
		h := dm.Hi
		hi = func(*frame) int64 { return h }
	case len(c.dimSyntax) == 1 && c.dimSyntax[0].Hi != nil && !c.dimSyntax[0].Star:
		sd := c.dimSyntax[0]
		c.cur.afterDecls = append(c.cur.afterDecls, func() error {
			h, err := c.intExpr(sd.Hi)
			if err != nil {
				return err
			}
			hi = h
			if sd.Lo != nil {
				l, err := c.intExpr(sd.Lo)
				if err != nil {
					return err
				}
				lo = l
			}
			return nil
		})
		hi = func(*frame) int64 { return 0 } // replaced once the declarations are compiled
	default:
		return c.errf(e, "dummy array %s: an explicit shape with bounds that are not constant needs them in its type declaration", ss.Name)
	}
	slot, at, name, out := s.slot, s.dlbAt, ss.Name, ss.Intent == "out"
	c.cur.init = append(c.cur.init, func(f *frame) {
		a := f.das[slot]
		if a == nil {
			fail(f, "dummy array %s has no actual argument", name)
		}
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
