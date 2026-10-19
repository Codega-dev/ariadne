package avoid

// Shape is an axis-aligned rectangular obstacle the router treats as
// impenetrable. Connectors route around shapes but may TERMINATE at
// a point on a shape's boundary (the connector's endpoint sits on the
// border and the route leaves toward the permitted ConnDir).
//
// **invariant:** while a Shape is owned by a Router, its Rect is
// immutable from the caller's perspective — call Router.MoveShape to
// reposition it, so the router can invalidate the affected routes.
type Shape struct {
	id   ShapeID
	rect Rect
}

// ID returns the shape's stable router-scoped identifier. Allocated
// at AddShape time and stable for the shape's lifetime.
func (s *Shape) ID() ShapeID { return s.id }

// Rect returns a copy of the shape's bounding rectangle.
func (s *Shape) Rect() Rect { return s.rect }

// ShapeID is the stable identifier returned by AddShape and used by
// MoveShape / RemoveShape and by connection endpoints that pin to a
// shape's centre.
type ShapeID uint32

// Connector is one routing request: a source endpoint, a destination
// endpoint, and the most recently computed route.
//
// **invariant:** Route is empty until Router.Run has been called at
// least once with the connector present. Subsequent edits (add/move/
// remove shape, change endpoints) invalidate the route — the next
// Run recomputes it.
type Connector struct {
	id  ConnID
	src ConnEnd
	dst ConnEnd
	// route is the polyline produced by the last successful Run. It is
	// re-assigned wholesale on each Run, never mutated in place, so
	// callers holding the returned PolyLine are not racing the router.
	route PolyLine
	// dirty marks the connector as needing recomputation on the next
	// Run. Set whenever the connector or any obstacle is mutated.
	dirty bool
}

// ID returns the connector's stable router-scoped identifier.
func (c *Connector) ID() ConnID { return c.id }

// Route returns the most recently computed orthogonal polyline. Empty
// until Run has been called at least once.
func (c *Connector) Route() PolyLine { return c.route }

// Src returns the connector's source endpoint.
func (c *Connector) Src() ConnEnd { return c.src }

// Dst returns the connector's destination endpoint.
func (c *Connector) Dst() ConnEnd { return c.dst }

// ConnID is the stable identifier returned by AddConnector.
type ConnID uint32

// ConnEnd describes one endpoint of a connector. The simplest form is
// a free-floating point with all four sides allowed; constructors
// below cover pinning to a shape and constraining directions.
type ConnEnd struct {
	// Pt is the world-space point the endpoint anchors to.
	Pt Point
	// Dirs is the bitmask of sides the route may enter/exit through.
	// Zero is treated as ConnDirAll for caller convenience.
	Dirs ConnDir
	// NoNudge pins the route's terminal exactly at Pt: the endpoint
	// nudging post-process leaves this end untouched, so several
	// connectors sharing the point stack their arrowheads instead
	// of fanning into adjacent ports. Interior-segment nudging
	// still applies, so stacked tips can have distinct trunks.
	NoNudge bool
}

// NewConnEnd returns a free-floating endpoint at p with all four
// directions permitted.
func NewConnEnd(p Point) ConnEnd {
	return ConnEnd{Pt: p, Dirs: ConnDirAll}
}

// NewConnEndDir returns a free-floating endpoint at p constrained to
// the given direction set. Empty dirs (== 0) is normalised to
// ConnDirAll so a caller passing the default flag value still works.
func NewConnEndDir(p Point, dirs ConnDir) ConnEnd {
	if dirs == 0 {
		dirs = ConnDirAll
	}
	return ConnEnd{Pt: p, Dirs: dirs}
}

// Router is the top-level routing context. Shapes and connectors are
// registered against a router; calling Run computes routes for every
// connector currently registered.
//
// **invariant:** the router holds no per-Run scratch state across
// calls — every Run rebuilds the visibility graph from the current
// shape set. Incremental updates (add/move/remove between Runs) are
// supported by re-marking affected connectors as dirty; the graph
// rebuild is O(|shapes|²) but the path search only re-runs for
// connectors whose route the change could plausibly affect.
type Router struct {
	mode Mode

	nextShape ShapeID
	nextConn  ConnID
	shapes    map[ShapeID]*Shape
	conns     map[ConnID]*Connector

	// shapeOrder / connOrder are insertion-ordered slices kept in sync
	// with the maps so iteration produces deterministic results — Run
	// is required to be deterministic by the package invariant.
	shapeOrder []ShapeID
	connOrder  []ConnID

	// penalties tunes the path-cost function. Defaults are set in
	// NewRouter.
	penalties Penalties
}

// Mode picks the family of routes the router emits. v1 supports
// orthogonal routing only; the constant is exported for API stability
// with future poly-line work.
type Mode int

const (
	// OrthogonalRouting emits axis-aligned polylines made of horizontal
	// and vertical segments only.
	OrthogonalRouting Mode = iota
	// PolyLineRouting (not yet implemented) will emit polygonal
	// routes with arbitrary segment directions.
	PolyLineRouting
)

// Penalties tunes the relative cost of different path features inside
// the A* search. Higher values produce routes that more aggressively
// avoid the corresponding feature.
//
// The cost of any route under the search is:
//
//	totalLength
//	  + Bend * numBends
//	  + sum_over_segments( SegmentProximityPenalty
//	                       * max(0, IdealChannelHalfWidth - distanceToNearestObstacle)
//	                       * segmentLength )
//	  + CrossingPenalty * numCrossings    // mechanism 2, not yet implemented
//
// Defaults are tuned so a route gets pushed off an obstacle boundary
// into the channel centre when there is room, but still skims an
// obstacle when no clearance exists ("best effort"). Set
// SegmentProximityPenalty or IdealChannelHalfWidth to 0 to disable
// the proximity preference entirely.
type Penalties struct {
	// Bend is added to a path's cost once per right-angle turn.
	Bend float64
	// CrossingPenalty is added once per crossing of another already-
	// routed connector. Encourages parallel routes to bundle rather
	// than weave. Not yet implemented in v1 — declared so the API
	// shape stays stable when nudging lands.
	CrossingPenalty float64
	// ShapeBufferDistance is the desired clearance between a route
	// and the nearest obstacle boundary, in the same units as the
	// obstacle rectangles. The graph reserves candidate axes at +/-
	// this distance from every shape edge so a route can run that
	// far off any boundary even when no other obstacle pushes it.
	ShapeBufferDistance float64
	// SegmentProximityPenalty is the cost per (length × shortfall)
	// added to any segment that runs closer than
	// IdealChannelHalfWidth to a non-endpoint obstacle. Higher values
	// push routes more aggressively toward channel centres; 0
	// disables the proximity preference. The penalty scales with
	// segment length so a long skimming segment costs more than a
	// short one.
	SegmentProximityPenalty float64
	// IdealChannelHalfWidth is the distance below which the
	// proximity penalty starts to kick in. A segment running
	// IdealChannelHalfWidth or further from every non-endpoint
	// obstacle pays zero proximity cost; closer than that, the cost
	// grows linearly toward (IdealChannelHalfWidth × length ×
	// SegmentProximityPenalty) as the distance falls to zero. Pick
	// this to match the visual breathing room you want around
	// obstacles — typically 2-4× ShapeBufferDistance so the buffer
	// edge isn't the comfort zone.
	IdealChannelHalfWidth float64
	// IdealNudgingDistance is the spacing applied between
	// connectors that converge on the same endpoint coordinate.
	// After A* computes the routes, any group of connectors sharing
	// a source or destination point is redistributed along the
	// perpendicular axis with this spacing so each connector's
	// final approach lands at a distinct port on the host side
	// rather than stacking arrowheads on a single point. 0 disables
	// nudging — routes terminate at the exact stated endpoints,
	// overlapping when they coincide.
	IdealNudgingDistance float64
}

// DefaultPenalties returns libavoid-inspired cost defaults plus the
// proximity-preference terms added by the v1.1 port. Tuned so the
// channel-centre preference dominates a single bend's cost (so the
// search will add a bend to escape an obstacle skim) but stays
// dominated by the obstacle itself (a route never breaks an
// invariant to satisfy the preference).
func DefaultPenalties() Penalties {
	return Penalties{
		Bend:                    200,
		CrossingPenalty:         200,
		ShapeBufferDistance:     4,
		SegmentProximityPenalty: 2,
		IdealChannelHalfWidth:   16,
		IdealNudgingDistance:    12,
	}
}

// NewRouter builds an empty router in the given mode with default
// penalties. Mode is fixed at construction time — switching modes
// requires a new router.
func NewRouter(mode Mode) *Router {
	return &Router{
		mode:      mode,
		shapes:    map[ShapeID]*Shape{},
		conns:     map[ConnID]*Connector{},
		penalties: DefaultPenalties(),
	}
}

// SetPenalties replaces the router's penalty table. Takes effect on
// the next Run.
func (r *Router) SetPenalties(p Penalties) { r.penalties = p }

// Penalties returns a copy of the router's current penalty table.
func (r *Router) Penalties() Penalties { return r.penalties }

// AddShape registers a new rectangular obstacle and returns it.
// Subsequent Runs treat the rectangle as impenetrable.
func (r *Router) AddShape(rect Rect) *Shape {
	r.nextShape++
	s := &Shape{id: r.nextShape, rect: rect}
	r.shapes[s.id] = s
	r.shapeOrder = append(r.shapeOrder, s.id)
	r.markAllDirty()
	return s
}

// MoveShape repositions an existing shape. No-op when id is unknown.
func (r *Router) MoveShape(id ShapeID, rect Rect) {
	s, ok := r.shapes[id]
	if !ok {
		return
	}
	s.rect = rect
	r.markAllDirty()
}

// RemoveShape deregisters a shape. Connectors are not deleted; they
// will reroute on the next Run.
func (r *Router) RemoveShape(id ShapeID) {
	if _, ok := r.shapes[id]; !ok {
		return
	}
	delete(r.shapes, id)
	for i, sid := range r.shapeOrder {
		if sid == id {
			r.shapeOrder = append(r.shapeOrder[:i], r.shapeOrder[i+1:]...)
			break
		}
	}
	r.markAllDirty()
}

// Shapes returns a copy of the registered shape slice in insertion
// order. The Shape pointers themselves are not copied — callers must
// treat them as immutable; mutate via MoveShape only.
func (r *Router) Shapes() []*Shape {
	out := make([]*Shape, 0, len(r.shapeOrder))
	for _, id := range r.shapeOrder {
		out = append(out, r.shapes[id])
	}
	return out
}

// AddConnector registers a new routing request and returns it. The
// returned Connector's Route is empty until Run is called.
func (r *Router) AddConnector(src, dst ConnEnd) *Connector {
	r.nextConn++
	c := &Connector{id: r.nextConn, src: src, dst: dst, dirty: true}
	r.conns[c.id] = c
	r.connOrder = append(r.connOrder, c.id)
	return c
}

// SetEndpoints updates a connector's source and destination. No-op on
// unknown ID.
func (r *Router) SetEndpoints(id ConnID, src, dst ConnEnd) {
	c, ok := r.conns[id]
	if !ok {
		return
	}
	c.src, c.dst = src, dst
	c.dirty = true
}

// RemoveConnector deregisters a connector.
func (r *Router) RemoveConnector(id ConnID) {
	if _, ok := r.conns[id]; !ok {
		return
	}
	delete(r.conns, id)
	for i, cid := range r.connOrder {
		if cid == id {
			r.connOrder = append(r.connOrder[:i], r.connOrder[i+1:]...)
			break
		}
	}
}

// Connectors returns a copy of the registered connector slice in
// insertion order.
func (r *Router) Connectors() []*Connector {
	out := make([]*Connector, 0, len(r.connOrder))
	for _, id := range r.connOrder {
		out = append(out, r.conns[id])
	}
	return out
}

// markAllDirty flags every connector for recomputation. Called after
// any shape mutation — narrowing this to "only connectors a shape
// could affect" is a known optimisation in libavoid (the "transaction"
// mechanism); the v1 port runs everything to keep the algorithm
// straightforward to reason about and validate.
func (r *Router) markAllDirty() {
	for _, c := range r.conns {
		c.dirty = true
	}
}
