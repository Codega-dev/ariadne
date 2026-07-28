package avoid

import "math"

// Point is an axis-aligned 2D coordinate. Coordinates are float64 so
// the routing math is consistent with libavoid's C++ implementation
// (which uses double); callers integrating with int-coordinate
// frameworks should round at the boundary.
type Point struct {
	X, Y float64
}

// Equal reports exact float equality. Use approxEqual for tolerant
// comparisons inside the algorithm — exact equality is fine for
// snapping freshly-emitted vertices against grid lines we built.
func (p Point) Equal(q Point) bool { return p.X == q.X && p.Y == q.Y }

// Rect is an axis-aligned rectangle defined by two opposite corners.
// MinX/MinY/MaxX/MaxY are the canonical accessors and tolerate either
// corner order; the constructors below ensure (Min, Max) ordering at
// construction time so iteration over edges is predictable.
type Rect struct {
	Min, Max Point
}

// NewRect builds a rectangle from two arbitrary corners; the result is
// always in (Min, Max) form regardless of which corner each input was.
func NewRect(a, b Point) Rect {
	r := Rect{Min: a, Max: b}
	if r.Min.X > r.Max.X {
		r.Min.X, r.Max.X = r.Max.X, r.Min.X
	}
	if r.Min.Y > r.Max.Y {
		r.Min.Y, r.Max.Y = r.Max.Y, r.Min.Y
	}
	return r
}

// NewRectCenter builds a rectangle from a centre point and a (width,
// height). Mirrors libavoid's `Avoid::Rectangle(centre, w, h)` ctor.
func NewRectCenter(centre Point, w, h float64) Rect {
	return Rect{
		Min: Point{X: centre.X - w/2, Y: centre.Y - h/2},
		Max: Point{X: centre.X + w/2, Y: centre.Y + h/2},
	}
}

// Width returns the rectangle's horizontal extent.
func (r Rect) Width() float64 { return r.Max.X - r.Min.X }

// Height returns the rectangle's vertical extent.
func (r Rect) Height() float64 { return r.Max.Y - r.Min.Y }

// Center returns the rectangle's centroid.
func (r Rect) Center() Point {
	return Point{X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2}
}

// ContainsPoint reports whether p lies strictly inside the rectangle
// (open interior — points on the boundary are NOT contained). The open
// test matches libavoid's obstacle semantics: a connector endpoint
// pinned to a shape's edge is allowed to leave that point.
func (r Rect) ContainsPoint(p Point) bool {
	return p.X > r.Min.X && p.X < r.Max.X && p.Y > r.Min.Y && p.Y < r.Max.Y
}

// Contains reports whether r fully contains other (closed test).
func (r Rect) Contains(other Rect) bool {
	return r.Min.X <= other.Min.X && r.Min.Y <= other.Min.Y &&
		r.Max.X >= other.Max.X && r.Max.Y >= other.Max.Y
}

// Intersects reports whether r and other share any interior point.
// Touching-only rectangles (shared edge or corner with zero overlap
// area) return false — this matches libavoid's open-interior obstacle
// semantics so two rectangles that are merely adjacent don't block
// routing through the seam between them.
func (r Rect) Intersects(other Rect) bool {
	return r.Min.X < other.Max.X && r.Max.X > other.Min.X &&
		r.Min.Y < other.Max.Y && r.Max.Y > other.Min.Y
}

// ConnDir is a bitmask of allowed entry/exit sides at a connection
// endpoint. Mirrors libavoid's ConnDirFlags. ConnDirAll permits all
// four sides; a caller can constrain (e.g. ConnDirRight only) when
// the endpoint should only enter via one specific side.
type ConnDir uint8

const (
	// ConnDirUp permits exiting/entering the endpoint via a segment
	// travelling toward negative Y.
	ConnDirUp ConnDir = 1 << iota
	// ConnDirDown permits a segment toward positive Y.
	ConnDirDown
	// ConnDirLeft permits a segment toward negative X.
	ConnDirLeft
	// ConnDirRight permits a segment toward positive X.
	ConnDirRight
)

// ConnDirAll permits all four directions. This is the default when a
// caller doesn't specify directional constraints.
const ConnDirAll = ConnDirUp | ConnDirDown | ConnDirLeft | ConnDirRight

// Has reports whether d includes every flag in want.
func (d ConnDir) Has(want ConnDir) bool { return d&want == want }

// approxEqual returns true when a and b are within absEps of each
// other. Used internally for snapping route vertices against grid
// lines built from obstacle coordinates — exact equality is too
// fragile across the floating-point arithmetic in path costs.
func approxEqual(a, b float64) bool { return math.Abs(a-b) < absEps }

// absEps is the tolerance used by approxEqual. 1e-6 is generous
// relative to the integer-rounded UI coordinates avoid is typically
// fed (whole pixels) and tight enough to distinguish grid lines from
// numerical noise.
const absEps = 1e-6

// PolyLine is a route returned by the router. ps is the ordered list
// of bend points; consecutive points are guaranteed to share either
// an X or a Y coordinate (orthogonal segments).
type PolyLine struct {
	Ps []Point
}

// Empty reports whether the polyline has fewer than two points (i.e.
// nothing to draw).
func (p PolyLine) Empty() bool { return len(p.Ps) < 2 }
