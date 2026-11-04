// Package testdata exposes the bundled router test fixtures plus a
// canonical execution helper. Both the in-package tests and the
// avoid-gallery CLI use this so the SVG goldens stay in sync with
// what the unit tests assert against.
//
// **invariant:** every fixture in Fixtures has a unique Name, and
// every fixture's Build returns a router with at least one connector
// (otherwise the gallery would emit an empty SVG).
package testdata

import (
	"github.com/ricochet2200/ariadne/avoid"
)

// Fixture is one named routing scenario. Build constructs a fresh
// router for the scenario (the gallery and the tests call Build()
// independently so neither mutates the other's state). Notes is the
// short human-facing description shown in the gallery.
type Fixture struct {
	Name  string
	Notes string
	Build func() *avoid.Router
}

// Fixtures is the canonical list, in display order. New fixtures
// append at the bottom; reordering changes the gallery layout but
// not test selection (tests resolve by Name).
var Fixtures = []Fixture{
	{
		Name:  "01-straight-shot",
		Notes: "No obstacles; the cheapest orthogonal route is a single bend.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 0}),
				avoid.NewConnEnd(avoid.Point{X: 200, Y: 100}),
			)
			return r
		},
	},
	{
		Name:  "02-single-obstacle",
		Notes: "One obstacle directly between two endpoints; the route should detour.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddShape(avoid.NewRect(avoid.Point{X: 80, Y: 30}, avoid.Point{X: 140, Y: 90}))
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 60}),
				avoid.NewConnEnd(avoid.Point{X: 220, Y: 60}),
			)
			return r
		},
	},
	{
		Name:  "03-narrow-vs-wide-gap",
		Notes: "Two gaps between obstacles; routes should pick the wider one.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddShape(avoid.NewRect(avoid.Point{X: 80, Y: 0}, avoid.Point{X: 140, Y: 40}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 80, Y: 46}, avoid.Point{X: 140, Y: 80}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 80, Y: 130}, avoid.Point{X: 140, Y: 180}))
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 100}),
				avoid.NewConnEnd(avoid.Point{X: 220, Y: 100}),
			)
			return r
		},
	},
	{
		Name:  "04-direction-constraint",
		Notes: "Source must leave right; destination must be entered from the left.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: 0, Y: 0}, avoid.ConnDirRight),
				avoid.NewConnEndDir(avoid.Point{X: 200, Y: 100}, avoid.ConnDirLeft),
			)
			return r
		},
	},
	{
		Name:  "05-pin-to-shape-edges",
		Notes: "Both endpoints pin to specific shape sides; connector exits/enters those sides only.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			a := r.AddShape(avoid.NewRect(avoid.Point{X: 20, Y: 20}, avoid.Point{X: 100, Y: 80}))
			b := r.AddShape(avoid.NewRect(avoid.Point{X: 200, Y: 120}, avoid.Point{X: 280, Y: 180}))
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: a.Rect().Max.X, Y: 50}, avoid.ConnDirRight),
				avoid.NewConnEndDir(avoid.Point{X: b.Rect().Min.X, Y: 150}, avoid.ConnDirLeft),
			)
			return r
		},
	},
	{
		Name:  "06-three-tables-fan-in",
		Notes: "Three sources fan into one target (FK fan-in pattern).",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			target := r.AddShape(avoid.NewRect(avoid.Point{X: 240, Y: 80}, avoid.Point{X: 340, Y: 160}))
			sources := []avoid.Rect{
				avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 100, Y: 60}),
				avoid.NewRect(avoid.Point{X: 0, Y: 90}, avoid.Point{X: 100, Y: 150}),
				avoid.NewRect(avoid.Point{X: 0, Y: 180}, avoid.Point{X: 100, Y: 240}),
			}
			for _, sr := range sources {
				s := r.AddShape(sr)
				r.AddConnector(
					avoid.NewConnEndDir(avoid.Point{X: s.Rect().Max.X, Y: s.Rect().Center().Y}, avoid.ConnDirRight),
					avoid.NewConnEndDir(avoid.Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, avoid.ConnDirLeft),
				)
			}
			return r
		},
	},
	{
		Name:  "07-grid-layout",
		Notes: "3×3 grid of shapes with one connector across the diagonal — exercises detours through tight channels.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			for col := 0; col < 3; col++ {
				for row := 0; row < 3; row++ {
					x := 60 + col*100
					y := 60 + row*80
					r.AddShape(avoid.NewRect(avoid.Point{X: float64(x), Y: float64(y)},
						avoid.Point{X: float64(x + 60), Y: float64(y + 50)}))
				}
			}
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 0}),
				avoid.NewConnEnd(avoid.Point{X: 340, Y: 240}),
			)
			return r
		},
	},
	{
		Name:  "08-er-hierarchy",
		Notes: "ER-style hierarchy: Users / Groups → Memberships → Tickets — FK arrows fan downward.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			users := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 120, Y: 60}))
			groups := r.AddShape(avoid.NewRect(avoid.Point{X: 180, Y: 0}, avoid.Point{X: 300, Y: 60}))
			memb := r.AddShape(avoid.NewRect(avoid.Point{X: 60, Y: 140}, avoid.Point{X: 240, Y: 200}))
			tickets := r.AddShape(avoid.NewRect(avoid.Point{X: 60, Y: 280}, avoid.Point{X: 240, Y: 340}))

			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Center().X - 20, Y: memb.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: users.Rect().Center().X, Y: users.Rect().Max.Y}, avoid.ConnDirDown),
			)
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Center().X + 20, Y: memb.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: groups.Rect().Center().X, Y: groups.Rect().Max.Y}, avoid.ConnDirDown),
			)
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: tickets.Rect().Center().X, Y: tickets.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Center().X, Y: memb.Rect().Max.Y}, avoid.ConnDirDown),
			)
			return r
		},
	},
	{
		Name:  "09-self-loop",
		Notes: "Single shape, source and destination on opposite sides of the same shape.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			s := r.AddShape(avoid.NewRect(avoid.Point{X: 100, Y: 60}, avoid.Point{X: 220, Y: 140}))
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: s.Rect().Min.X, Y: s.Rect().Center().Y}, avoid.ConnDirLeft),
				avoid.NewConnEndDir(avoid.Point{X: s.Rect().Max.X, Y: s.Rect().Center().Y}, avoid.ConnDirRight),
			)
			return r
		},
	},
	{
		Name:  "10-overlap-near-miss",
		Notes: "Source and destination shapes nearly overlap — route must thread the narrow channel.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 120, Y: 80}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 140, Y: 0}, avoid.Point{X: 260, Y: 80}))
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 60, Y: 120}),
				avoid.NewConnEnd(avoid.Point{X: 200, Y: 120}),
			)
			return r
		},
	},
	{
		Name:  "11-libavoid-inline-port",
		Notes: "Direct port of libavoid's tests/inline.cpp — one obstacle, six radial connectors.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 100, Y: 100}))
			src := avoid.NewConnEnd(avoid.Point{X: 200, Y: 200})
			for _, dst := range []avoid.ConnEnd{
				avoid.NewConnEndDir(avoid.Point{X: 95, Y: 25}, avoid.ConnDirUp|avoid.ConnDirRight|avoid.ConnDirDown),
				avoid.NewConnEndDir(avoid.Point{X: 95, Y: 75}, avoid.ConnDirUp|avoid.ConnDirRight|avoid.ConnDirDown),
				avoid.NewConnEndDir(avoid.Point{X: 25, Y: 5}, avoid.ConnDirLeft|avoid.ConnDirRight|avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: 75, Y: 5}, avoid.ConnDirLeft|avoid.ConnDirRight|avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: 25, Y: 95}, avoid.ConnDirLeft|avoid.ConnDirRight|avoid.ConnDirDown),
				avoid.NewConnEndDir(avoid.Point{X: 75, Y: 95}, avoid.ConnDirLeft|avoid.ConnDirRight|avoid.ConnDirDown),
			} {
				r.AddConnector(src, dst)
			}
			return r
		},
	},
	{
		Name:  "12-two-component-graph",
		Notes: "Two clusters of shapes connected by a single edge — exercises long-haul routing.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			a1 := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 80, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 80}, avoid.Point{X: 80, Y: 140}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 160}, avoid.Point{X: 80, Y: 220}))
			b1 := r.AddShape(avoid.NewRect(avoid.Point{X: 320, Y: 0}, avoid.Point{X: 400, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 320, Y: 80}, avoid.Point{X: 400, Y: 140}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 320, Y: 160}, avoid.Point{X: 400, Y: 220}))
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: a1.Rect().Max.X, Y: a1.Rect().Center().Y}, avoid.ConnDirRight),
				avoid.NewConnEndDir(avoid.Point{X: b1.Rect().Min.X, Y: b1.Rect().Center().Y}, avoid.ConnDirLeft),
			)
			return r
		},
	},
	{
		Name:  "13-parallel-bundle",
		Notes: "Three parallel connectors between the same pair of shape columns — currently overlap (nudging fixes this).",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			left := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 60}, avoid.Point{X: 80, Y: 180}))
			right := r.AddShape(avoid.NewRect(avoid.Point{X: 220, Y: 60}, avoid.Point{X: 300, Y: 180}))
			for _, off := range []float64{80, 120, 160} {
				r.AddConnector(
					avoid.NewConnEndDir(avoid.Point{X: left.Rect().Max.X, Y: off}, avoid.ConnDirRight),
					avoid.NewConnEndDir(avoid.Point{X: right.Rect().Min.X, Y: off}, avoid.ConnDirLeft),
				)
			}
			return r
		},
	},
	{
		Name:  "14-l-shape-detour",
		Notes: "L-shaped obstacle cluster — route must wrap around two corners.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			r.AddShape(avoid.NewRect(avoid.Point{X: 60, Y: 0}, avoid.Point{X: 180, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 60, Y: 70}, avoid.Point{X: 120, Y: 200}))
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 0}),
				avoid.NewConnEnd(avoid.Point{X: 200, Y: 180}),
			)
			return r
		},
	},
	{
		Name:  "15-dense-er",
		Notes: "Realistic dense ER diagram — 6 tables in a hierarchy with cross-references.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			users := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 120, Y: 60}))
			groups := r.AddShape(avoid.NewRect(avoid.Point{X: 160, Y: 0}, avoid.Point{X: 280, Y: 60}))
			roles := r.AddShape(avoid.NewRect(avoid.Point{X: 320, Y: 0}, avoid.Point{X: 440, Y: 60}))
			memb := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 140}, avoid.Point{X: 160, Y: 200}))
			rolePerms := r.AddShape(avoid.NewRect(avoid.Point{X: 200, Y: 140}, avoid.Point{X: 380, Y: 200}))
			tickets := r.AddShape(avoid.NewRect(avoid.Point{X: 80, Y: 280}, avoid.Point{X: 280, Y: 340}))

			// memb -> users
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Min.X + 30, Y: memb.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: users.Rect().Center().X, Y: users.Rect().Max.Y}, avoid.ConnDirDown),
			)
			// memb -> groups
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Max.X - 30, Y: memb.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: groups.Rect().Center().X, Y: groups.Rect().Max.Y}, avoid.ConnDirDown),
			)
			// rolePerms -> roles
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: rolePerms.Rect().Max.X - 30, Y: rolePerms.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: roles.Rect().Center().X, Y: roles.Rect().Max.Y}, avoid.ConnDirDown),
			)
			// rolePerms -> groups
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: rolePerms.Rect().Min.X + 30, Y: rolePerms.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: groups.Rect().Center().X + 30, Y: groups.Rect().Max.Y}, avoid.ConnDirDown),
			)
			// tickets -> memb
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: tickets.Rect().Center().X, Y: tickets.Rect().Min.Y}, avoid.ConnDirUp),
				avoid.NewConnEndDir(avoid.Point{X: memb.Rect().Center().X, Y: memb.Rect().Max.Y}, avoid.ConnDirDown),
			)
			return r
		},
	},
	{
		Name:  "16-shape-buffer",
		Notes: "Long route past a row of shapes — checks the buffer keeps the route off shape boundaries.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			for i := 0; i < 5; i++ {
				x := float64(i * 80)
				r.AddShape(avoid.NewRect(avoid.Point{X: x + 20, Y: 60}, avoid.Point{X: x + 60, Y: 140}))
			}
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 100}),
				avoid.NewConnEnd(avoid.Point{X: 420, Y: 100}),
			)
			return r
		},
	},
	{
		Name:  "17-narrow-corridor",
		Notes: "Two walls of obstacles forming a corridor — route should follow the centre channel.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			for i := 0; i < 4; i++ {
				x := float64(80 + i*60)
				r.AddShape(avoid.NewRect(avoid.Point{X: x, Y: 0}, avoid.Point{X: x + 40, Y: 80}))
				r.AddShape(avoid.NewRect(avoid.Point{X: x, Y: 120}, avoid.Point{X: x + 40, Y: 200}))
			}
			r.AddConnector(
				avoid.NewConnEnd(avoid.Point{X: 0, Y: 100}),
				avoid.NewConnEnd(avoid.Point{X: 360, Y: 100}),
			)
			return r
		},
	},
	{
		Name:  "18-skip-rank",
		Notes: "Skip-rank edge: source on top row connects directly to bottom row past the middle row.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			top := r.AddShape(avoid.NewRect(avoid.Point{X: 100, Y: 0}, avoid.Point{X: 220, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 100, Y: 100}, avoid.Point{X: 220, Y: 160}))
			bot := r.AddShape(avoid.NewRect(avoid.Point{X: 100, Y: 200}, avoid.Point{X: 220, Y: 260}))
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: top.Rect().Center().X, Y: top.Rect().Max.Y}, avoid.ConnDirDown),
				avoid.NewConnEndDir(avoid.Point{X: bot.Rect().Center().X, Y: bot.Rect().Min.Y}, avoid.ConnDirUp),
			)
			return r
		},
	},
	{
		Name:  "19-source-inside-cluster",
		Notes: "Source pinned to a shape inside a cluster — route must escape the cluster.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			centre := r.AddShape(avoid.NewRect(avoid.Point{X: 140, Y: 90}, avoid.Point{X: 220, Y: 150}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 0}, avoid.Point{X: 80, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: 180}, avoid.Point{X: 80, Y: 240}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 280, Y: 0}, avoid.Point{X: 360, Y: 60}))
			r.AddShape(avoid.NewRect(avoid.Point{X: 280, Y: 180}, avoid.Point{X: 360, Y: 240}))
			r.AddConnector(
				avoid.NewConnEndDir(avoid.Point{X: centre.Rect().Max.X, Y: centre.Rect().Center().Y}, avoid.ConnDirRight),
				avoid.NewConnEnd(avoid.Point{X: 360, Y: 120}),
			)
			return r
		},
	},
	{
		Name:  "20-converging-fan",
		Notes: "Five separate connectors converging on one target — tests crossing minimisation.",
		Build: func() *avoid.Router {
			r := avoid.NewRouter(avoid.OrthogonalRouting)
			target := r.AddShape(avoid.NewRect(avoid.Point{X: 220, Y: 100}, avoid.Point{X: 320, Y: 180}))
			for i := 0; i < 5; i++ {
				y := float64(i * 60)
				s := r.AddShape(avoid.NewRect(avoid.Point{X: 0, Y: y}, avoid.Point{X: 80, Y: y + 40}))
				r.AddConnector(
					avoid.NewConnEndDir(avoid.Point{X: s.Rect().Max.X, Y: s.Rect().Center().Y}, avoid.ConnDirRight),
					avoid.NewConnEndDir(avoid.Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, avoid.ConnDirLeft),
				)
			}
			return r
		},
	},
}
