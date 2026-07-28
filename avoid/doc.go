// Package avoid is a pure-Go port of the libavoid orthogonal connector
// routing algorithm (Wybrow, Marriott & Stuckey 2010), originally
// implemented in C++ as part of the Adaptagrams project.
//
// The library takes a set of axis-aligned rectangular obstacles plus a
// set of point-to-point connections and produces orthogonal polyline
// routes that avoid the obstacles. Routes minimise total length and
// number of bends, parallel routes are separated by post-processing
// nudging, and crossings are kept to the minimum possible for each
// edge's chosen rank.
//
// The port is paper-driven rather than transliterated: it follows the
// algorithm as described in the published work but does not mirror the
// C++ source's class layout or function names. The C++ source remains
// available at https://github.com/mjwybrow/adaptagrams as a reference
// and as a differential-testing oracle when needed.
//
// # Scope
//
// The port covers orthogonal routing of point-to-point connections
// between rectangular obstacles, with optional per-endpoint allowed
// directions (so a connector can be constrained to enter/exit a
// specific side). Hyperedges, junctions, connection pins, and
// poly-line (non-orthogonal) routing are deliberately out of scope for
// v1 and will be added later if needed.
//
// **invariant:** Router.Run is deterministic — calling it twice on the
// same Router state produces byte-identical routes.
//
// **invariant:** Every produced route is a sequence of axis-aligned
// segments (each pair of consecutive points shares either an X or Y
// coordinate); a route never passes through the interior of an
// obstacle other than at a permitted endpoint.
package avoid
