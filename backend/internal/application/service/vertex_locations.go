package service

import "fmt"

// vertexAPIHost maps a Vertex AI location to its API host. "global" uses the
// global endpoint, the "us"/"eu" multi-regions use the regional-endpoint
// (rep) hosts, and single regions use "{location}-aiplatform.googleapis.com".
// The location is only taken from explicit account configuration; there is no
// automatic multi-region fallback and pricing is unaffected.
func vertexAPIHost(location string) string {
	switch location {
	case "global":
		return "aiplatform.googleapis.com"
	case "us", "eu":
		return "aiplatform." + location + ".rep.googleapis.com"
	default:
		return fmt.Sprintf("%s-aiplatform.googleapis.com", location)
	}
}
