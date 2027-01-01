// Package ingest is the open interface (#2602): any machine firmware sends its
// finished shots to GLP in one documented JSON format, instead of GLP reading
// every machine through an adapter of its own.
//
// format.go turns a request into a GLP shot or into the list of everything
// wrong with it, handlers.go serves the routes, token.go keeps one write-only
// token per machine. The format is described for firmware developers in
// docs/open-interface/README.md; every example shot in testdata/shots must
// keep passing.
package ingest
