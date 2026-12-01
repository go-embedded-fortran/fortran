package eval

import (
	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// explicitShapeDummy gives a dummy array of an intrinsic type its declared
// bounds; bind made it a view of the whole actual with lower bounds 1.
//
// An assumed-shape dummy, (:) or (lo:), keeps the actual's extents and takes
// the declared lower bounds (F2018 8.5.8.3): b(0:) given w(1:6) is b(0:5).
//
// An explicit-shape dummy, or an assumed-size one (*) in its last dimension,
// is associated with the actual as a sequence of elements (sequence
// association, F2018 15.5.2.11): on entry the dummy becomes a view of the
// first elements of the actual's storage, in array element order, with the
// declared bounds. The last extent of an assumed-size dummy is what the
// actual holds past the other dimensions.
//
// Bounds may depend on the other dummies (dependent_decls_3 of gfortran.dg:
// w(size(v,dim=1)/4, size(v,dim=2)/2)), so they are evaluated in the callee's
// frame, after the arguments are bound. sema gives an absent lower bound as
// the constant 1, except for (:), and a bound that is not constant as not
// known; one that is not constant is compiled from the type declaration,
// and refused when the dimensions are given elsewhere.
func (c *compiler) explicitShapeDummy(ss *sema.Symbol, e syntax.Node, s *sym) error {
	rank := ss.Rank
	los, his := make([]intFn, rank), make([]intFn, rank) // his[d] nil: from the actual
	one := func(*frame) int64 { return 1 }
	shape, star, plain := false, false, true
	var needLo, needHi []bool
	later := false
	for d, dm := range ss.Dims {
		los[d] = one
		if dm.LoKnown && dm.Lo != 1 {
			l := dm.Lo
			los[d] = func(*frame) int64 { return l }
			plain = false
		}
		switch {
		case dm.Deferred:
			shape = true
		case dm.Assumed:
			star = true
		case dm.HiKnown:
			h := dm.Hi
			his[d] = func(*frame) int64 { return h }
			plain = false
		}
		nl := !dm.LoKnown && dm.AssumedShape == dm.Deferred
		nh := !dm.Deferred && !dm.Assumed && !dm.HiKnown
		needLo, needHi = append(needLo, nl), append(needHi, nh)
		if nl || nh {
			if len(c.dimSyntax) != rank || nl && c.dimSyntax[d].Lo == nil || nh && c.dimSyntax[d].Hi == nil {
				return c.errf(e, "dummy array %s: bounds that are not constant need to be in its type declaration", ss.Name)
			}
			later, plain = true, false
		}
	}
	if plain && !(star && rank > 1) {
		return nil // lower bounds 1 and the actual's shape: bind's view
	}
	if later {
		sds := c.dimSyntax
		c.cur.afterDecls = append(c.cur.afterDecls, func() error {
			for d, sd := range sds {
				if needHi[d] {
					h, err := c.intExpr(sd.Hi)
					if err != nil {
						return err
					}
					his[d] = h
				}
				if needLo[d] {
					l, err := c.intExpr(sd.Lo)
					if err != nil {
						return err
					}
					los[d] = l
				}
			}
			return nil
		})
	}
	slot, name := s.slot, ss.Name
	c.cur.init = append(c.cur.init, func(f *frame) {
		// never nil: bind reads the actual's shape to make it, and an optional
		// dummy array is refused
		g := f.gas[slot]
		lb := make([]int64, rank)
		for d := range rank {
			lb[d] = los[d](f)
		}
		if shape {
			v := *g
			v.lb = lb
			f.gas[slot] = &v
			return
		}
		ext := make([]int, rank)
		n := 1
		for d := range rank {
			if his[d] == nil { // the last dimension of an assumed-size dummy
				continue
			}
			x := his[d](f) - lb[d] + 1
			if x < 0 {
				x = 0
			}
			if x > int64(MaxArrayElems) || x > 0 && n > MaxArrayElems/int(x) {
				fail(f, "dummy array %s: extent out of range (more than %d elements)", name, MaxArrayElems)
			}
			ext[d] = int(x)
			n *= ext[d]
		}
		if star {
			last := 0
			if n > 0 {
				last = g.size() / n
			}
			ext[rank-1] = last
			n *= last
		}
		if n > g.size() {
			fail(f, "dummy array %s has %d elements, more than the %d of its actual argument", name, n, g.size())
		}
		v := &garr{et: g.et, kd: g.kd, lb: lb, ext: ext}
		if g.r != nil {
			v.r = g.r[:n:n]
		}
		if g.i != nil {
			v.i = g.i[:n:n]
		}
		if g.c != nil {
			v.c = g.c[:n:n]
		}
		f.gas[slot] = v
	})
	return nil
}
