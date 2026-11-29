package eval

import (
	"strings"

	"github.com/go-embedded-fortran/fortran/syntax"
)

// Allocatable objects of derived type: allocatable variables (F2018 8.5.3),
// scalar or of rank 1, and allocatable array components (dacomps.go). Each
// lives in a cv: cv.d for a scalar, cv.da and cv.dlb for an array, nil while
// it is not allocated (an array allocated with no element is an empty slice,
// not nil). A variable's cv is in frame.acvs, a component's in the object that
// has it.
//
// An aloc says where that cv is and which frame its storage is charged to, so
// that ALLOCATE, DEALLOCATE, ALLOCATED, MOVE_ALLOC and the intrinsic
// assignment are written once for both. A CLASS(t) variable is taken as its
// declared type, as CLASS(t) dummy arguments are: what would give it another
// dynamic type (a type-spec or a SOURCE= of another type) is refused.

// aloc is an allocatable object of derived type.
type aloc struct {
	// at gives the cv and the frame its storage is charged to (nil: a
	// temporary), both from one evaluation of the designator (a subscript of
	// the object that has the component may have side effects)
	at   func(*frame) (*cv, *frame)
	dt   *dtype
	rank int    // 0 or 1
	name string // the component's or the variable's
	what string // "allocatable component c", "allocatable variable x"
}

// compLoc is the allocatable array component dc (index i) of the objects o.
func compLoc(o func(*frame) *dobj, dc *dcomp, i int) aloc {
	return aloc{at: func(f *frame) (*cv, *frame) { p := o(f); return &p.v[i], p.own },
		dt: dc.dt, rank: 1, name: dc.name, what: "allocatable component " + dc.name}
}

// varLoc is the allocatable variable s of derived type, h static links up.
func varLoc(s *sym, name string, h int) aloc {
	slot := s.slot
	return aloc{at: func(f *frame) (*cv, *frame) { o := f.at(h); return &o.acvs[slot], o },
		dt: s.dt, rank: s.rank, name: name, what: "allocatable variable " + name}
}

// declAlloc gives the allocatable variable s of derived type its cv: none
// of its objects exists before an ALLOCATE or an assignment.
func (c *compiler) declAlloc(s *sym, rank int) {
	s.alloc, s.rank, s.slot = true, rank, c.cur.nACVs
	c.cur.nACVs++
	s.k = kD
	if rank == 1 {
		s.k = kDA
	}
}

// read is the value of l: reading it while it is not allocated is an error,
// as its value is undefined (F2018 9.7.1.3).
func (l aloc) read() *ex {
	at, what := l.at, l.what
	if l.rank == 0 {
		return &ex{k: kD, slot: -1, dt: l.dt, d: func(f *frame) *dobj {
			v, _ := at(f)
			if v.d == nil {
				fail(f, "the %s is not allocated", what)
			}
			return v.d
		}}
	}
	return &ex{k: kDA, slot: -1, dt: l.dt, rank: 1,
		da: func(f *frame) []*dobj {
			v, _ := at(f)
			if v.da == nil {
				fail(f, "the %s is not allocated", what)
			}
			return v.da
		},
		dlb: func(f *frame) int64 { v, _ := at(f); return v.dlb }}
}

// allocated is ALLOCATED(l).
func (l aloc) allocated() *ex {
	at := l.at
	if l.rank == 0 {
		return &ex{k: kLog, slot: -1, b: func(f *frame) bool { v, _ := at(f); return v.d != nil }}
	}
	return &ex{k: kLog, slot: -1, b: func(f *frame) bool { v, _ := at(f); return v.da != nil }}
}

// release lets go of what v holds, charged to own, and leaves it not allocated.
func (l aloc) release(f *frame, v *cv, own *frame) {
	if l.rank == 0 {
		if v.d != nil {
			v.d.free(f)
		}
		v.d = nil
		return
	}
	freeObjs(f, own, v.da)
	v.da = nil
}

// dealloc is DEALLOCATE(l).
func (l aloc) dealloc() stmtFn {
	return func(f *frame) {
		v, own := l.at(f)
		if v.d == nil && v.da == nil {
			fail(f, "the %s is not allocated", l.what)
		}
		l.release(f, v, own)
	}
}

// alloc is ALLOCATE(l): lo and hi are the bounds of an array (lo nil: 1),
// src the value of SOURCE= or MOLD= (nil: none), which gives the bounds when
// hi is nil. MOLD= gives only the type and the shape: the objects are
// default-initialized (F2018 9.7.1.2).
func (l aloc) alloc(lo, hi intFn, src *ex, mold bool) stmtFn {
	at, what, name, t := l.at, l.what, l.name, l.dt
	if l.rank == 0 {
		return func(f *frame) {
			var s *dobj
			if src != nil && !mold {
				s = src.d(f)
			}
			v, own := at(f)
			if v.d != nil {
				fail(f, "the %s is already allocated", what)
			}
			o := t.newObj(f, own)
			if s != nil {
				o.assign(f, s)
			}
			v.d = o
		}
	}
	return func(f *frame) {
		var one *dobj    // a scalar source: every element is a copy of it
		var many []*dobj // an array source or mold: its shape, and its values for a source
		slb := int64(1)
		switch {
		case src == nil:
		case src.k == kD && !mold:
			one = src.d(f)
		case src.k == kDA:
			many = src.da(f)
			if len(many) > 0 {
				slb = src.dlb(f)
			}
		}
		l0, n := slb, len(many)
		if hi != nil {
			l0 = 1
			if lo != nil {
				l0 = lo(f)
			}
			h := hi(f)
			var ok bool
			if n, ok = daExtent(l0, h); !ok {
				fail(f, "array extent %d:%d of %s is out of range", l0, h, name)
			}
			if many != nil && !mold && len(many) != n {
				fail(f, "the source of extent %d does not conform to the %s of extent %d", len(many), what, n)
			}
		}
		v, own := at(f)
		if v.da != nil {
			fail(f, "the %s is already allocated", what)
		}
		a := newObjs(f, t, own, n)
		switch {
		case one != nil:
			for _, o := range a {
				o.assign(f, one)
			}
		case many != nil && !mold:
			for k, o := range a {
				o.assign(f, many[k])
			}
		}
		v.da, v.dlb = a, l0
	}
}

// assign is the intrinsic assignment l = rhs (F2018 10.2.1.3): l is allocated
// with the value's bounds when it is not allocated, or when it is an array of
// another extent; otherwise the value is assigned in place. An array is
// assigned from a copy of the value, which may be l itself. A scalar value
// assigned to an array goes to every element of an allocated array.
func (l aloc) assign(c *compiler, at syntax.Node, rhs *ex) (stmtFn, error) {
	acc, what, t := l.at, l.what, l.dt
	if rhs.dt != t || rhs.k != kD && rhs.k != kDA || l.rank == 0 && rhs.k != kD {
		return nil, c.errf(at, "this assignment to the %s is not supported yet", what)
	}
	if l.rank == 0 {
		src := rhs.d
		return func(f *frame) {
			s := src(f)
			v, own := acc(f)
			if v.d == nil {
				o := t.newObj(f, own)
				o.assign(f, s)
				v.d = o
				return
			}
			v.d.assign(f, s)
		}, nil
	}
	if rhs.k == kD {
		src := rhs.d
		return func(f *frame) {
			tmp := t.newObj(f, nil) // the value may be an element of l
			tmp.assign(f, src(f))
			v, _ := acc(f)
			if v.da == nil {
				fail(f, "the %s is not allocated (a scalar gives it no shape)", what)
			}
			for _, o := range v.da {
				o.assign(f, tmp)
			}
		}, nil
	}
	src, slb := rhs.da, rhs.dlb
	return func(f *frame) {
		s := src(f)
		lb := int64(1)
		if len(s) > 0 {
			lb = slb(f)
		}
		v, own := acc(f)
		if v.da == nil || len(v.da) != len(s) {
			na := copyObjs(f, t, own, s)
			freeObjs(f, own, v.da)
			v.da, v.dlb = na, lb
			return
		}
		assignObjs(f, t, v.da, s)
	}, nil
}

// moveTo is MOVE_ALLOC(l, to) (F2018 16.9.137): to is deallocated, then
// takes the allocation of l, which becomes not allocated. Objects charged to
// another frame than to's are copied there and let go, so that the storage of
// each frame stays what it holds.
func (l aloc) moveTo(to aloc) stmtFn {
	return func(f *frame) {
		v, own := l.at(f)
		w, town := to.at(f)
		if v == w {
			return
		}
		to.release(f, w, town)
		switch {
		case l.rank == 0 && own == town:
			w.d, v.d = v.d, nil
		case l.rank == 0:
			if v.d != nil {
				o := l.dt.newObj(f, town)
				o.assign(f, v.d)
				w.d = o
			}
			l.release(f, v, own)
		case own == town:
			w.da, w.dlb, v.da = v.da, v.dlb, nil
		default:
			w.da, w.dlb = copyObjs(f, l.dt, town, v.da), v.dlb
			l.release(f, v, own)
		}
	}
}

// dalloc resolves e to an allocatable object of derived type: a variable or
// an allocatable array component, written name or name(args); ix is the
// (args), nil without; ok is false when e is something else, which the caller
// compiles as before.
func (c *compiler) dalloc(e syntax.Expr) (l aloc, ix *syntax.Index, ok bool, err error) {
	base := e
	if x, isIx := e.(*syntax.Index); isIx {
		base, ix = x.X, x
	}
	switch b := base.(type) {
	case *syntax.Ident:
		s, _, err := c.symOf(b)
		if err != nil || !s.alloc || s.k != kD && s.k != kDA {
			return aloc{}, nil, false, nil
		}
		h, err := c.hops(s, b)
		if err != nil {
			return aloc{}, nil, false, err
		}
		return varLoc(s, b.Name, h), ix, true, nil
	case *syntax.Component:
		x, dc, i, ok, err := c.daCompOf(b)
		if err != nil || !ok {
			return aloc{}, nil, false, err
		}
		if !dc.alloc {
			return aloc{}, nil, true, c.errf(e, "%s is not allocatable", dc.name)
		}
		return compLoc(x.d, dc, i), ix, true, nil
	}
	return aloc{}, nil, false, nil
}

// allocStatus is, for e an allocatable entity as a whole (a variable or a
// component, of derived or of intrinsic type), the test of its allocation
// status; nil for any other expression. A structure constructor gives an
// allocatable component the allocation status of such an expression (F2018
// 7.5.10 p7): an unallocated one leaves the component unallocated.
func (c *compiler) allocStatus(e syntax.Expr) boolFn {
	if l, ix, ok, err := c.dalloc(e); ok {
		if err != nil || ix != nil {
			return nil
		}
		return l.allocated().b
	}
	switch e.(type) {
	case *syntax.Ident, *syntax.Component:
	default:
		return nil
	}
	ref, ix, err := c.lhsRef(e, e)
	if err != nil || ix != nil || !ref.alloc {
		return nil
	}
	ptr := ref.ptr
	return func(f *frame) bool { return *ptr(f) != nil }
}

// allocateD compiles one object of ALLOCATE or DEALLOCATE when it is an
// allocatable of derived type (ok false otherwise); src is the SOURCE= or
// MOLD= value, nil without.
func (c *compiler) allocateD(a *syntax.Allocate, o syntax.Expr, src *ex, mold bool) (fn stmtFn, ok bool, err error) {
	l, ix, ok, err := c.dalloc(o)
	if err != nil || !ok {
		return nil, ok, err
	}
	name := l.name
	if a.Dealloc {
		if ix != nil {
			return nil, true, c.errf(o, "deallocate takes the name of %s, without bounds", name)
		}
		return l.dealloc(), true, nil
	}
	if src != nil && (src.dt != l.dt || src.k == kDA && l.rank == 0) {
		return nil, true, c.errf(o, "the source of %s is not a value of type %s", name, l.dt.name)
	}
	if l.rank == 0 {
		if ix != nil {
			return nil, true, c.errf(o, "%s is a scalar", name)
		}
		return l.alloc(nil, nil, src, mold), true, nil
	}
	if ix == nil {
		if src == nil || src.k != kDA {
			return nil, true, c.errf(o, "%s has rank 1: allocate needs its bounds or an array source", name)
		}
		return l.alloc(nil, nil, src, mold), true, nil
	}
	if len(ix.Args) != 1 || ix.Args[0].Value == nil || ix.Args[0].Keyword != "" {
		return nil, true, c.errf(o, "%s has rank 1", name)
	}
	var lo, hi intFn
	if tr, isTr := ix.Args[0].Value.(*syntax.Triplet); isTr {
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
	return l.alloc(lo, hi, src, mold), true, nil
}

// allocateSpecs compiles an ALLOCATE with a type-spec or with SOURCE= or
// MOLD=, of allocatables of derived type only. The type-spec must name the
// declared type: another one would be a dynamic type, which is not supported.
// STAT= and ERRMSG= are refused: an error is reported, never returned.
func (c *compiler) allocateSpecs(a *syntax.Allocate) (stmtFn, error) {
	var src *ex
	mold := false
	for _, sp := range a.Specs {
		switch sp.Keyword {
		case "source", "mold":
			if src != nil {
				return nil, c.errf(a, "source= and mold= are given together")
			}
			x, err := c.expr(sp.Value)
			if err != nil {
				return nil, err
			}
			if x.k != kD && x.k != kDA {
				return nil, c.errf(sp.Value, "%s= of a value that is not of derived type is not supported yet", sp.Keyword)
			}
			src, mold = x, sp.Keyword == "mold"
		default:
			return nil, c.errf(a, "%s= in allocate is not supported yet", sp.Keyword)
		}
	}
	var fns []stmtFn
	for _, o := range a.Objects {
		if a.Type != nil {
			// an error resolving o is reported by allocateD below
			if l, _, ok, err := c.dalloc(o); err == nil && ok && (a.Type.Name != "type" || !strings.EqualFold(a.Type.Derived, l.dt.name)) {
				return nil, c.errf(a, "allocate with a type other than the declared type of the object (a dynamic type) is not supported yet")
			}
		}
		fn, ok, err := c.allocateD(a, o, src, mold)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, c.errf(o, "only plain allocate(name(extents)) and deallocate(name) are supported (a type-spec, source= or mold= only for allocatables of derived type)")
		}
		fns = append(fns, fn)
	}
	return func(f *frame) {
		for _, fn := range fns {
			fn(f)
		}
	}, nil
}
