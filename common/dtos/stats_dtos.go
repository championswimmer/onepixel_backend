package dtos

// EventRedirectCountView matches the JSON shape returned by GET /api/v1/stats
// (serialized from models.EventRedirectCountView, which has no explicit json tags).
type EventRedirectCountView struct {
	Redirects uint64
	ShortURL  string
}
