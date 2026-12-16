package hola

import (
	"fmt"
	"io"
	"strings"
)

// WriteSVG renders the given layout plus the original edges to w as
// a self-contained SVG document, with one rectangle per node and
// one straight line per edge connecting the source rectangle's
// centre to the destination rectangle's centre. Straight lines are
// the simplest renderer; for orthogonal arrow routing, pair hola
// with an external connector router (github.com/ricochet2200/ariadne/avoid is the
// intended companion) and call that router's renderer instead.
//
// The function is deterministic — same layout and edge list, same
// SVG bytes — so the output can be golden-compared in CI.
func WriteSVG(w io.Writer, layout LayoutResult, edges []Edge) error {
	minX, minY, maxX, maxY := layoutBounds(layout)
	const margin = 24
	minX -= margin
	minY -= margin
	maxX += margin
	maxY += margin
	width := maxX - minX
	height := maxY - minY

	posByID := make(map[string]NodePos, len(layout.Nodes))
	for _, n := range layout.Nodes {
		posByID[n.ID] = n
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%d %d %d %d" width="%d" height="%d">`,
		minX, minY, width, height, width, height)
	b.WriteString("\n")
	b.WriteString(`<style>
.node{fill:#e7eaf3;stroke:#3f4f6b;stroke-width:1.4}
.edge{fill:none;stroke:#3a6ea5;stroke-width:1.6;stroke-linecap:round}
.label{font-family:ui-monospace,Menlo,monospace;font-size:11px;fill:#1d2330;dominant-baseline:middle;text-anchor:middle}
</style>` + "\n")

	for _, e := range edges {
		from, fok := posByID[e.From]
		to, tok := posByID[e.To]
		if !fok || !tok {
			continue
		}
		fx, fy := from.X+from.W/2, from.Y+from.H/2
		tx, ty := to.X+to.W/2, to.Y+to.H/2
		fmt.Fprintf(&b, `<line class="edge" x1="%d" y1="%d" x2="%d" y2="%d"/>`+"\n", fx, fy, tx, ty)
	}
	for _, n := range layout.Nodes {
		fmt.Fprintf(&b, `<rect class="node" x="%d" y="%d" width="%d" height="%d"/>`+"\n",
			n.X, n.Y, n.W, n.H)
		fmt.Fprintf(&b, `<text class="label" x="%d" y="%d">%s</text>`+"\n",
			n.X+n.W/2, n.Y+n.H/2, n.ID)
	}
	b.WriteString("</svg>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func layoutBounds(layout LayoutResult) (minX, minY, maxX, maxY int) {
	if len(layout.Nodes) == 0 {
		return 0, 0, 100, 100
	}
	n0 := layout.Nodes[0]
	minX, minY = n0.X, n0.Y
	maxX, maxY = n0.X+n0.W, n0.Y+n0.H
	for _, n := range layout.Nodes[1:] {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+n.W > maxX {
			maxX = n.X + n.W
		}
		if n.Y+n.H > maxY {
			maxY = n.Y + n.H
		}
	}
	return
}
