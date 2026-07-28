package hola

// Node is one element to be laid out. The caller assigns ID strings;
// W and H are the node's natural size in the same units the caller
// will render in. Sizes default to 80×40 when zero (matching the
// dagre default so a node with no W/H still gets a sensible slot).
type Node struct {
	ID   string
	W, H int
}

// Edge connects two nodes by ID. Direction matters for the core
// layout's rank assignment but is otherwise treated as a hint, not
// a constraint — the layout may visually "reverse" an edge if the
// resulting diagram is cleaner.
type Edge struct {
	From, To string
}

// NodePos is the computed top-left position of one node.
type NodePos struct {
	ID   string
	X, Y int
	W, H int // width and height carried forward so callers don't need to re-look-up the Node
}

// Layout is the result of running the algorithm — one NodePos per
// input Node, in the SAME ORDER as the input slice. Edges are not
// returned because hola produces positions only; the consumer is
// expected to route edges separately (the intended companion is
// avoid).
type LayoutResult struct {
	Nodes []NodePos
}

// Options tunes the layout algorithm. Defaults are picked so calls
// like `hola.Layout(nodes, edges, hola.Options{})` produce a
// reasonable layout for typical UML/ER graphs.
type Options struct {
	// NodeSep is the minimum gap between adjacent nodes inside the
	// same row (px). Default 40.
	NodeSep int
	// RankSep is the minimum gap between successive rows (px).
	// Default 60.
	RankSep int
	// TreePack controls how tightly tree subgraphs are packed back
	// against their attachment node. AlignTight tucks the tree
	// flush against the core's bounding box; AlignLoose leaves
	// breathing room.
	TreePack TreePackMode
	// CoreLayout picks the algorithm used to place the
	// 2-edge-connected core. CoreLayoutStress (default) uses
	// stress majorization — best for dense/cyclic graphs (ER
	// schemas, biology networks). CoreLayoutSugiyama uses the
	// layered algorithm in core.go — best when the graph is a
	// near-DAG and a top-to-bottom flow is preferred.
	CoreLayout CoreLayoutKind
}

// CoreLayoutKind selects the algorithm used to lay out the core
// subgraph (the part left after peeling trees).
type CoreLayoutKind int

const (
	// CoreLayoutStress uses stress majorization. Best for dense,
	// cyclic, ER-style graphs where nodes have edges across many
	// ranks; lets nodes settle anywhere on the plane rather than
	// pinning them to longest-path ranks.
	CoreLayoutStress CoreLayoutKind = iota
	// CoreLayoutSugiyama uses the layered algorithm in core.go.
	// Best for graphs with a natural top-to-bottom flow.
	CoreLayoutSugiyama
)

// TreePackMode picks how aggressively tree placement reclaims
// canvas area.
type TreePackMode int

const (
	// TreePackTight tucks each tree subgraph flush against its
	// attachment node's side. Best for dense diagrams.
	TreePackTight TreePackMode = iota
	// TreePackLoose leaves NodeSep between the tree's bounding box
	// and the core. Best when individual leaf labels are wide.
	TreePackLoose
)

// applyDefaults fills in zero-valued fields on o so callers can
// pass Options{} and still get a useful layout.
func (o *Options) applyDefaults() {
	if o.NodeSep <= 0 {
		o.NodeSep = 40
	}
	if o.RankSep <= 0 {
		o.RankSep = 60
	}
}

// sizeOf returns (W, H) for a node, falling back to the (80, 40)
// default when both are zero. Used everywhere a layout step needs
// dimensions; callers that omit W/H still get aligned columns.
func sizeOf(n Node) (int, int) {
	w, h := n.W, n.H
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 40
	}
	return w, h
}
