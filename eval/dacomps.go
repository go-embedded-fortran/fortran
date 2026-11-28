package eval

import (
	"github.com/go-embedded-fortran/fortran/sema"
	"github.com/go-embedded-fortran/fortran/syntax"
)

// Array components of derived type (F2018 7.5.4.1): a rank-1 component whose
// elements are objects of a derived type, of constant bounds or allocatable.
// Its value is a slice of objects held in the cv of the object that has it
// (cv.da, its lower bound cv.dlb). An allocatable one is nil while it is not
// allocated; one allocated with no element is an empty slice, not nil.
//
// Storage is counted as for an array of derived type (declD): the slots of the
// slice, then each object. An allocatable component gives its storage back
// when it is deallocated or reallocated (free), which an object held by a
// variable never needs to: the variable's frame gives it back when it returns.

// daSlotBytes is the storage of the slice of n objects (the objects aside).
func daSlotBytes(n int) int64 { return 8 * int64(n) }

// daComp lays out the derived-type component sc of rank > 0 as dc.
func (c *compiler) daComp(td *syntax.TypeDef, sc *sema.Component, dc *dcomp) error {
	if sc.Rank != 1 || len(sc.Dims) != 1 {
		return c.errf(td, "array component %s of derived type: only rank 1 is supported yet", sc.Name)
	}
	dc.k = kDA
	if sc.Alloc {
		return nil
	}
	dm := sc.Dims[0]
	if !dm.HiKnown || dm.Deferred || dm.Assumed {
		return c.errf(td, "array component %s needs constant bounds or allocatable", sc.Name)
	}
	lo := int64(1)
	if dm.LoKnown {
		lo = dm.Lo
	}
	n, ok := daExtent(lo, dm.Hi)
	if !ok {
		return c.errf(td, "array component %s is too large", sc.Name)
	}
	dc.lb, dc.ext = []int64{lo}, []int{n}
	return nil
}

// daExtent is the number of elements of the bounds lo:hi of an array of derived
// type, false past MaxArrayElems/16 (the bound declD keeps). The difference is
// taken without overflow: hi-lo of two int64 is exact in uint64 when hi >= lo.
func daExtent(lo, hi int64) (int, bool) {
	if hi < lo {
		return 0, true
	}
	d := uint64(hi) - uint64(lo)
	if d >= MaxArrayElems/16 {
		return 0, false
	}
	return int(d) + 1, true
}

// newObjs makes n objects of type t, charged to own (checked only when own is
// nil: a temporary).
func newObjs(f *frame, t *dtype, own *frame, n int) []*dobj {
	f.bud.charge(f, own, daSlotBytes(n)) // the slots, before they are allocated
	a := make([]*dobj, n)
	for i := range a {
		a[i] = t.newObj(f, own)
	}
	return a
}

// copyObjs is a copy of the objects src, charged to own: nil for nil (an
// allocatable component that is not allocated).
func copyObjs(f *frame, t *dtype, own *frame, src []*dobj) []*dobj {
	if src == nil {
		return nil
	}
	a := newObjs(f, t, own, len(src))
	for k, o := range a {
		o.assign(f, src[k])
	}
	return a
}

// free gives back what o and the storage it holds were charged: o is let go
// (an element of an allocatable array component deallocated or reallocated).
// Storage charged to a frame that has returned was given back with the frame.
func (o *dobj) free(f *frame) {
	for i, dc := range o.t.comps {
		switch dc.k {
		case kGA:
			f.bud.release(f, o.v[i].g)
			o.v[i].g = nil
		case kD:
			o.v[i].d.free(f)
		case kDA:
			freeObjs(f, o.own, o.v[i].da)
			o.v[i].da = nil
		}
	}
	if o.own != nil && !o.own.dead {
		f.bud.credit(f, o.own, o.t.objBytes())
	}
}

// freeObjs lets go of the objects a, charged to own, and of their slots (nil,
// not allocated, holds none: nothing is credited).
func freeObjs(f *frame, own *frame, a []*dobj) {
	for _, o := range a {
		o.free(f)
	}
	if own != nil && !own.dead {
		f.bud.credit(f, own, daSlotBytes(len(a)))
	}
}

// daCompOf resolves comp to an array component of derived type of a
// derived-type scalar: the object, the component and its index; ok is false
// when comp is something else (an array component of an intrinsic type, a
// type-bound procedure), which the caller compiles as before.
func (c *compiler) daCompOf(comp *syntax.Component) (x *ex, dc *dcomp, i int, ok bool, err error) {
	x, err = c.expr(comp.X)
	if err != nil {
		return nil, nil, 0, false, err
	}
	if x.k != kD {
		return nil, nil, 0, false, nil
	}
	i, found := x.dt.idx[comp.Name.Name]
	if !found || x.dt.comps[i].k != kDA {
		return nil, nil, 0, false, nil
	}
	return x, x.dt.comps[i], i, true, nil
}

// daCompEx is the array component i of the objects o: reading one that is not
// allocated is an error, as it is undefined (F2018 9.7.1.3).
func daCompEx(o func(*frame) *dobj, dc *dcomp, i int) *ex {
	name, alloc := dc.name, dc.alloc
	return &ex{k: kDA, slot: -1, dt: dc.dt, rank: 1,
		da: func(f *frame) []*dobj {
			a := o(f).v[i].da
			if a == nil && alloc {
				fail(f, "the allocatable component %s is not allocated", name)
			}
			return a
		},
		dlb: func(f *frame) int64 { return o(f).v[i].dlb }}
}

// daElementOf compiles x(i), an element of the array of derived type x named
// name: a live reference (assigning through it changes the array).
func (c *compiler) daElementOf(n *syntax.Index, x *ex, name string) (*ex, error) {
	if len(n.Args) != 1 || n.Args[0].Value == nil || n.Args[0].Keyword != "" {
		return nil, c.errf(n, "an element of %s takes one subscript (sections of arrays of derived type are not supported yet)", name)
	}
	if _, trip := n.Args[0].Value.(*syntax.Triplet); trip {
		return nil, c.errf(n, "sections of arrays of derived type are not supported yet")
	}
	ix, err := c.intExpr(n.Args[0].Value)
	if err != nil {
		return nil, err
	}
	da, lbf := x.da, x.dlb
	return &ex{k: kD, slot: -1, dt: x.dt, d: func(f *frame) *dobj {
		a, lb := da(f), lbf(f)
		k := ix(f) - lb
		if uint64(k) >= uint64(len(a)) {
			fail(f, "subscript 1 of %s is %d, outside %d:%d", name, k+lb, lb, lb+int64(len(a))-1)
		}
		return a[k]
	}}, nil
}

// assignDAComp compiles x%name = rhs for the array component dc (index i) of
// the objects o, as an intrinsic assignment of an array (F2018 10.2.1.3): an
// allocatable component not allocated, or of another extent, is allocated with
// the bounds of the value; otherwise the elements are assigned in place, from
// a copy of the value (it may be the component itself).
func (c *compiler) assignDAComp(at syntax.Node, o func(*frame) *dobj, dc *dcomp, i int, rhs *ex) (stmtFn, error) {
	if rhs.k != kDA || rhs.dt != dc.dt {
		return nil, c.errf(at, "this assignment to the array component %s is not supported yet", dc.name)
	}
	src, slb, t, alloc := rhs.da, rhs.dlb, dc.dt, dc.alloc
	return func(f *frame) {
		obj := o(f)
		v := &obj.v[i]
		s := src(f)
		if alloc && (v.da == nil || len(v.da) != len(s)) {
			na, lb := copyObjs(f, t, obj.own, s), slb(f)
			freeObjs(f, obj.own, v.da)
			v.da, v.dlb = na, lb
			return
		}
		assignObjs(f, t, v.da, s)
	}, nil
}

// assignObjs assigns the objects src to the objects dst, of one extent, from a
// copy of src (src may overlap dst).
func assignObjs(f *frame, t *dtype, dst, src []*dobj) {
	if len(dst) != len(src) {
		fail(f, "arrays of extents [%d] and [%d] are not conformable", len(dst), len(src))
	}
	tmp := copyObjs(f, t, nil, src)
	for k, o := range dst {
		o.assign(f, tmp[k])
	}
}

// allocateDAComp compiles ALLOCATE(x%name(lo:hi)) and DEALLOCATE(x%name) of an
// allocatable array component of derived type; ok is false when o is not one.
func (c *compiler) allocateDAComp(a *syntax.Allocate, o syntax.Expr) (fn stmtFn, ok bool, err error) {
	var base syntax.Expr = o
	ix, isIx := o.(*syntax.Index)
	if isIx {
		base = ix.X
	}
	comp, isComp := base.(*syntax.Component)
	if !isComp {
		return nil, false, nil
	}
	x, dc, i, ok, err := c.daCompOf(comp)
	if err != nil || !ok {
		return nil, false, err
	}
	if !dc.alloc {
		return nil, true, c.errf(o, "%s is not allocatable", dc.name)
	}
	obj, name, t := x.d, dc.name, dc.dt
	if a.Dealloc {
		if isIx {
			return nil, true, c.errf(o, "deallocate takes the name of %s, without bounds", name)
		}
		return func(f *frame) {
			p := obj(f)
			if p.v[i].da == nil {
				fail(f, "the allocatable component %s is not allocated", name)
			}
			freeObjs(f, p.own, p.v[i].da)
			p.v[i].da = nil
		}, true, nil
	}
	if !isIx || len(ix.Args) != 1 || ix.Args[0].Value == nil || ix.Args[0].Keyword != "" {
		return nil, true, c.errf(o, "%s has rank 1", name)
	}
	var lo, hi intFn
	if tr, ok := ix.Args[0].Value.(*syntax.Triplet); ok {
		if tr.Hi == nil || tr.Stride != nil {
			return nil, true, c.errf(o, "bad bounds")
		}
		if tr.Lo != nil {
			if lo, err = c.intExpr(tr.Lo); err != nil {
				return nil, true, err
			}
		}
		hi, err = c.intExpr(tr.Hi)
	} else {
		hi, err = c.intExpr(ix.Args[0].Value)
	}
	if err != nil {
		return nil, true, err
	}
	return func(f *frame) {
		p := obj(f)
		if p.v[i].da != nil {
			fail(f, "the allocatable component %s is already allocated", name)
		}
		l := int64(1)
		if lo != nil {
			l = lo(f)
		}
		h := hi(f)
		n, ok := daExtent(l, h)
		if !ok {
			fail(f, "array extent %d:%d of %s is out of range", l, h, name)
		}
		p.v[i].da, p.v[i].dlb = newObjs(f, t, p.own, n), l
	}, true, nil
}

// allocatedDAComp compiles ALLOCATED(x%name) of an array component of derived
// type; ok is false when arg is not one.
func (c *compiler) allocatedDAComp(n *syntax.Index, arg syntax.Expr) (*ex, bool, error) {
	comp, isComp := arg.(*syntax.Component)
	if !isComp {
		return nil, false, nil
	}
	x, dc, i, ok, err := c.daCompOf(comp)
	if err != nil || !ok {
		return nil, false, err
	}
	if !dc.alloc {
		return nil, true, c.errf(n, "allocated needs an allocatable array, and %s is not allocatable", dc.name)
	}
	obj := x.d
	return &ex{k: kLog, slot: -1, b: func(f *frame) bool { return obj(f).v[i].da != nil }}, true, nil
}

// daArrayCons compiles [v1, v2, ...] of derived type (F2018 7.8): each item is
// an object or an array of objects of the constructor's type, the value a new
// array of copies with a lower bound of 1.
func (c *compiler) daArrayCons(n *syntax.ArrayCons, tv sema.TV) (*ex, error) {
	dt, err := c.dtypeOf(n, tv.Type.Der)
	if err != nil {
		return nil, err
	}
	type part struct {
		one  func(*frame) *dobj
		many func(*frame) []*dobj
	}
	parts := make([]part, len(n.Elems))
	for k, e := range n.Elems {
		if _, ido := e.(*syntax.ImpliedDo); ido {
			return nil, c.errf(e, "an implied-do in an array constructor of derived type is not supported yet")
		}
		x, err := c.expr(e)
		if err != nil {
			return nil, err
		}
		switch {
		case x.k == kD && x.dt == dt:
			parts[k].one = x.d
		case x.k == kDA && x.dt == dt:
			parts[k].many = x.da
		default:
			return nil, c.errf(e, "an item of an array constructor of type %s is not a value of that type", dt.name)
		}
	}
	return &ex{k: kDA, slot: -1, dt: dt, rank: 1,
		da: func(f *frame) []*dobj {
			// every item is read before the new objects are made
			ones, many, total := make([]*dobj, len(parts)), make([][]*dobj, len(parts)), 0
			for k, p := range parts {
				if p.one != nil {
					ones[k] = p.one(f)
					total++
				} else {
					many[k] = p.many(f)
					total += len(many[k])
				}
				if total >= MaxArrayElems/16 {
					fail(f, "an array constructor of type %s of more than %d elements", dt.name, MaxArrayElems/16)
				}
			}
			a, j := newObjs(f, dt, nil, total), 0 // no element: an empty array, not nil
			for k := range parts {
				if ones[k] != nil {
					a[j].assign(f, ones[k])
					j++
					continue
				}
				for _, o := range many[k] {
					a[j].assign(f, o)
					j++
				}
			}
			return a
		},
		dlb: func(*frame) int64 { return 1 }}, nil
}

// daShape is the shape of the array of derived type x, for SIZE, LBOUND,
// UBOUND and SHAPE: an array of no elements of the right bounds. The lower
// bound of an empty array is 1 (F2018 16.9.109), whatever it was declared.
func daShape(x *ex) gaFn {
	da, lb := x.da, x.dlb
	return func(f *frame) *garr {
		n, l := len(da(f)), int64(1)
		if n > 0 {
			l = lb(f)
		}
		return &garr{et: kInt, lb: []int64{l}, ext: []int{n}}
	}
}
