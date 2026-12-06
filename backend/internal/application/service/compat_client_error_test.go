//go:build unit

package service

import (
	"net/http"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/stretchr/testify/require"
)

func TestMapCompatClientError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity} {
		got, msg := gatewaycore.MapCompatClientError(status, "bad input")
		require.Equal(t, status, got)
		require.Equal(t, "bad input", msg)
	}
	for _, status := range []int{http.StatusGone, http.StatusForbidden, http.StatusConflict, http.StatusInternalServerError} {
		got, msg := gatewaycore.MapCompatClientError(status, "moved to https://new.example")
		require.Equal(t, http.StatusBadGateway, got)
		require.Equal(t, "Upstream request failed", msg)
	}
}
