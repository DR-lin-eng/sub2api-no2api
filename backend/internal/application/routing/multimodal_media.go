package routing

// DefaultMultimodalModelIDs returns an empty catalog. Relay capabilities come
// from account mappings and upstream snapshots. Official Ark accounts expose
// their regional models through the account catalog.
func DefaultMultimodalModelIDs() []string {
	return []string{}
}
