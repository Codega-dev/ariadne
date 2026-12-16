package layered

import (
	"fmt"
	"io"
	"strings"
)

// WriteSVG renders the given nodes, edges, and layout to w as a
// self-contained SVG document, with one rectangle per node and one
// straight line per edge connecting the source rectangle's centre to
// the destination rectangle's centre. Straight lines are the simplest
// renderer; for orthogonal arrow routing, pair layered with an
// external connector router (github.com/ricochet2200/ariadne/avoid is the
// intended companion) and call that router's renderer instead.
//
// Sizes come from nodes (Arrange floors them the same way), so the
// caller passes the original input slice alongside the layout.
//
// The function is deterministic — same inputs, same SVG bytes — so
// the output can be golden-compared in CI.
func WriteSVG(w io.Writer, nodes []Node, edges []Edge, layout Layout) error {
	sizeByID := make(map[string][2]int, len(nodes))
	for _, n := range nodes {
		w, h := n.W, n.H
		if w <= 0 {
			w = 80
		}
		if h <= 0 {
			h = 40
		}
		sizeByID[n.ID] = [2]int{w, h}
	}
	posByID := make(map[string]NodePos, len(layout.Nodes))
	for _, n := range layout.Nodes {
		posByID[n.ID] = n
	}
	minX, minY, maxX, maxY := 0, 0, 100, 100
	first := true
	for _, n := range layout.Nodes {
		sz := sizeByID[n.ID]
		if first {
			minX, minY, maxX, maxY = n.X, n.Y, n.X+sz[0], n.Y+sz[1]
			first = false
			continue
		}
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+sz[0] > maxX {
			maxX = n.X + sz[0]
		}
		if n.Y+sz[1] > maxY {
			maxY = n.Y + sz[1]
		}
	}
	const margin = 24
	minX -= margin
	minY -= margin
	maxX += margin
	maxY += margin
	width := maxX - minX
	height := maxY - minY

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
		fs, ts := sizeByID[e.From], sizeByID[e.To]
		fx, fy := from.X+fs[0]/2, from.Y+fs[1]/2
		tx, ty := to.X+ts[0]/2, to.Y+ts[1]/2
		fmt.Fprintf(&b, `<line class="edge" x1="%d" y1="%d" x2="%d" y2="%d"/>`+"\n", fx, fy, tx, ty)
	}
	for _, n := range layout.Nodes {
		sz := sizeByID[n.ID]
		fmt.Fprintf(&b, `<rect class="node" x="%d" y="%d" width="%d" height="%d"/>`+"\n",
			n.X, n.Y, sz[0], sz[1])
		fmt.Fprintf(&b, `<text class="label" x="%d" y="%d">%s</text>`+"\n",
			n.X+sz[0]/2, n.Y+sz[1]/2, n.ID)
	}
	b.WriteString("</svg>\n")
	_, err := io.WriteString(w, b.String())
	return err
}
