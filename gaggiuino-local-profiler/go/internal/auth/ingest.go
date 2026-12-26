package auth

// IngestShotsPath is the one route a machine token reaches (#2602).
// RequireToken lets a POST to exactly this path through unauthenticated, and
// internal/ingest answers it only for a valid machine token.
const IngestShotsPath = "/api/ingest/v0/shots"
