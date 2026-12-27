package eval

import (
	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// Arrays of derived type of rank 2 or more (F2018 7.5, 8.5.8): a local array
// variable of fixed shape, kDN. Its objects are in frame.das as those of a
// rank-1 array, in array element order (F2018 9.5.3.2, Table 9.1: the first
// subscript varies fastest); the lower bounds and extents of its dimensions
// are constants of its symbol. The kind is distinct from kDA on purpose: every
// site that handles a rank-1 array of derived type (sections, dummies,
// allocatables, components, actual arguments, array constructors, intrinsics)
// tests for kDA and so cannot take a kDN for a rank-1 array; each one that is
// not handled here refuses it. What is handled: element reference, read and
// write, and component access of an element; the whole array in LBOUND,
// UBOUND, SIZE, SHAPE, in an assignment from an array of the same shape, in
// PRINT or WRITE, and a%c of a scalar intrinsic component.

// declDN gives the array ss of derived type, of rank 2 or more, its slot.
func (c *compiler) declDN(ss *sema.Symbol, e syntax.Node, s *sym, init syntax.Expr) error {
	switch {
	case ss.Flags&sema.FDummy != 0:
		return c.errf(e, "a dummy array of derived type of rank %d is not supported yet (only rank 1)", ss.Rank)
	case ss.Rank > MaxRank || len(ss.Dims) != ss.Rank:
		return c.errf(e, "an array of derived type of rank %d is not supported", ss.Rank)
	case init != nil:
		return c.errf(e, "an array of derived type needs constant bounds and no initialisation")
	}
	lbs, exts, n := make([]int64, ss.Rank), make([]int, ss.Rank), 1
	for d, dm := range ss.Dims {
		if !dm.HiKnown || dm.Deferred || dm.Assumed {
			return c.errf(e, "an array of derived type needs constant bounds and no initialisation")
		}
		lo := int64(1)
		if dm.LoKnown {
			lo = dm.Lo
		}
		x, ok := daExtent(lo, dm.Hi)
		if !ok {
			return c.errf(e, "the array is too large")
		}
		var fits bool
		if n, fits = boundedMul(n, x, MaxArrayElems/16); !fits {
			return c.errf(e, "the array is too large")
		}
		lbs[d], exts[d] = lo, x
	}
	s.k, s.slot, s.rank, s.dlbs, s.dexts = kDN, c.cur.nDAs, ss.Rank, lbs, exts
	c.cur.nDAs++
	dslot, dt := s.slot, s.dt
	c.cur.init = append(c.cur.init, func(f *frame) {
		f.das[dslot] = newObjs(f, dt, f, n)
	})
	c.syms[ss] = s
	return nil
}

// boundedMul is n*x when it is at most lim, false otherwise, for n, x >= 0 and
// lim > 0. The bound is tested BEFORE the product is formed: on a 32-bit int,
// two extents below 2^24 can multiply past 2^31 and wrap to a small count that
// would pass a check made afterwards, aliasing elements (4097*2^23 wraps to
// 2^23). Generic so that a test can run the 32-bit case on any host.
func boundedMul[T ~int | ~int32 | ~int64](n, x, lim T) (T, bool) {
	if x != 0 && n > lim/x {
		return 0, false
	}
	return n * x, true
}

func (c *compiler) dnIdent(id *syntax.Ident, s *sym) (*ex, error) {
	h, err := c.hops(s, id)
	if err != nil {
		return nil, err
	}
	slot := s.slot
	return &ex{k: kDN, slot: -1, dt: s.dt, rank: s.rank, v: s, dlbs: s.dlbs, dexts: s.dexts,
		da: func(f *frame) []*dobj { return f.at(h).das[slot] }}, nil
}

// dnElement compiles a(i, j, ...), an element of the array of derived type s:
// a live reference. Sections are refused.
func (c *compiler) dnElement(n *syntax.Index, id *syntax.Ident, s *sym) (*ex, error) {
	x, err := c.dnIdent(id, s)
	if err != nil {
		return nil, err
	}
	if len(n.Args) != s.rank {
		return nil, c.errf(n, "%s has rank %d: %d subscripts are given", id.Name, s.rank, len(n.Args))
	}
	ix := make([]intFn, s.rank)
	for d, a := range n.Args {
		if a.Value == nil || a.Keyword != "" {
			return nil, c.errf(n, "a subscript of %s is not an expression", id.Name)
		}
		if _, trip := a.Value.(*syntax.Triplet); trip {
			return nil, c.errf(n, "sections of arrays of derived type are not supported yet")
		}
		if ix[d], err = c.intExpr(a.Value); err != nil {
			return nil, err
		}
	}
	da, lbs, exts, name := x.da, s.dlbs, s.dexts, id.Name
	return &ex{k: kD, slot: -1, dt: x.dt, d: func(f *frame) *dobj {
		a := da(f)
		off, stride := 0, 1
		for d, fn := range ix {
			v := fn(f)
			k := v - lbs[d]
			if uint64(k) >= uint64(exts[d]) {
				fail(f, "subscript %d of %s is %d, outside %d:%d", d+1, name, v, lbs[d], lbs[d]+int64(exts[d])-1)
			}
			off += int(k) * stride
			stride *= exts[d]
		}
		return a[off]
	}}, nil
}

// dnComponent compiles a%name of the array a: for a scalar component of an
// intrinsic type, an array of the shape of a with the lower bounds 1 (F2018
// 9.5.3.2, a part of an array is an array of the same shape).
func (c *compiler) dnComponent(n *syntax.Component, x *ex) (*ex, error) {
	dc, i, err := c.lookupComp(n, x.dt, n.Name.Name)
	if err != nil {
		return nil, err
	}
	if dc.k != kInt && dc.k != kReal && dc.k != kLog || dc.rank != 0 {
		return nil, c.errf(n, "%%%s of an array of derived type of rank %d is not supported yet (only a scalar component of integer, real or logical type)", dc.name, x.rank)
	}
	da, et, kd, exts := x.da, dc.k, dc.kd, x.dexts
	lb := make([]int64, len(exts))
	for d := range lb {
		lb[d] = 1
	}
	return &ex{k: kGA, slot: -1, rank: x.rank, et: et, kd: kd, g: func(f *frame) *garr {
		a := da(f)
		g := newGarr(f, et, kd, lb, exts)
		for k, o := range a {
			if et == kReal {
				g.r[k] = o.v[i].r
			} else {
				g.i[k] = o.v[i].i
			}
		}
		return g
	}}, nil
}

// assignDN compiles dst = rhs for the array dst of derived type, of rank 2 or
// more: rhs is an array of the same type and of the same shape. A shape that
// differs fails when the statement runs, before any element is assigned.
func (c *compiler) assignDN(at syntax.Node, dst, rhs *ex) (stmtFn, error) {
	if rhs.k != kDN || dst.dt != rhs.dt || rhs.rank != dst.rank {
		return nil, c.errf(at, "this assignment to an array of derived type is not supported yet")
	}
	// the bounds are constants, so the analyser has already refused two shapes
	// that differ (F2018 10.2.1.3): this is a second line, not a feature
	for k := range dst.dexts {
		if dst.dexts[k] != rhs.dexts[k] {
			return nil, c.errf(at, "arrays of shapes %v and %v are not conformable", dst.dexts, rhs.dexts)
		}
	}
	d, s, t := dst.da, rhs.da, dst.dt
	return func(f *frame) { assignObjs(f, t, d(f), s(f)) }, nil
}

// dnShape is the shape of the array of derived type x, for SIZE, LBOUND,
// UBOUND and SHAPE; a dimension of no elements has the bounds 1 and 0, as the
// intrinsics read them from the shape (arrfuncs.go).
func dnShape(x *ex) gaFn {
	lb, ext := x.dlbs, x.dexts
	return func(f *frame) *garr {
		return &garr{et: kInt, lb: append([]int64(nil), lb...), ext: append([]int(nil), ext...)}
	}
}
