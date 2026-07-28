package avoid

import (
	"fmt"
	"io"
	"math"
	"strings"
)

// WriteSVG renders the router's current state — every shape, every
// computed route, and every endpoint marker — to w as a self-contained
// SVG document. Routes that haven't been Run yet are drawn as dashed
// straight lines so the diagram makes sense even when the search
// hasn't run; once Run is called the routes show as solid orthogonal
// polylines.
//
// The SVG is sized to a tight bounding box around all shapes and
// routes, plus a small margin. Output is deterministic for the same
// router state so PNG/SVG goldens can be byte-compared in CI.
func (r *Router) WriteSVG(w io.Writer) error {
	minX, minY, maxX, maxY := r.bounds()
	const margin = 20.0
	minX -= margin
	minY -= margin
	maxX += margin
	maxY += margin
	width := maxX - minX
	height := maxY - minY

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%g %g %g %g" width="%g" height="%g">`,
		minX, minY, width, height, width, height)
	b.WriteString("\n")
	b.WriteString(`<style>
.shape{fill:#e7eaf3;stroke:#3f4f6b;stroke-width:1.2}
.route{fill:none;stroke:#3a6ea5;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
.route-pending{stroke-dasharray:4 3;opacity:0.55}
.endpoint{fill:#3a6ea5}
.endpoint-src{fill:#2f9159}
.label{font-family:ui-monospace,Menlo,monospace;font-size:10px;fill:#1d2330}
</style>` + "\n")

	for _, s := range r.Shapes() {
		fmt.Fprintf(&b, `<rect class="shape" x="%g" y="%g" width="%g" height="%g"/>`+"\n",
			s.rect.Min.X, s.rect.Min.Y, s.rect.Width(), s.rect.Height())
		fmt.Fprintf(&b, `<text class="label" x="%g" y="%g">%s</text>`+"\n",
			s.rect.Min.X+4, s.rect.Min.Y+12, fmt.Sprintf("s%d", s.id))
	}

	for _, c := range r.Connectors() {
		route := c.route
		class := "route"
		if route.Empty() {
			route = PolyLine{Ps: []Point{c.src.Pt, c.dst.Pt}}
			class = "route route-pending"
		}
		var d strings.Builder
		for i, p := range route.Ps {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&d, "%s%g %g ", cmd, p.X, p.Y)
		}
		fmt.Fprintf(&b, `<path class="%s" d="%s"/>`+"\n", class, strings.TrimSpace(d.String()))
		fmt.Fprintf(&b, `<circle class="endpoint endpoint-src" cx="%g" cy="%g" r="3"/>`+"\n", c.src.Pt.X, c.src.Pt.Y)
		fmt.Fprintf(&b, `<circle class="endpoint" cx="%g" cy="%g" r="3"/>`+"\n", c.dst.Pt.X, c.dst.Pt.Y)
	}

	b.WriteString("</svg>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// bounds returns the axis-aligned bounding box of every shape and
// route + endpoint currently registered. When nothing's registered,
// returns the unit square so the SVG still renders.
func (r *Router) bounds() (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	any := false
	for _, s := range r.shapes {
		minX = math.Min(minX, s.rect.Min.X)
		minY = math.Min(minY, s.rect.Min.Y)
		maxX = math.Max(maxX, s.rect.Max.X)
		maxY = math.Max(maxY, s.rect.Max.Y)
		any = true
	}
	for _, c := range r.conns {
		for _, p := range []Point{c.src.Pt, c.dst.Pt} {
			minX = math.Min(minX, p.X)
			minY = math.Min(minY, p.Y)
			maxX = math.Max(maxX, p.X)
			maxY = math.Max(maxY, p.Y)
			any = true
		}
		for _, p := range c.route.Ps {
			minX = math.Min(minX, p.X)
			minY = math.Min(minY, p.Y)
			maxX = math.Max(maxX, p.X)
			maxY = math.Max(maxY, p.Y)
		}
	}
	if !any {
		return 0, 0, 100, 100
	}
	return
}
