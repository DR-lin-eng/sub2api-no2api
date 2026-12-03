//go:build unit

package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMapCompatClientError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity} {
		got, msg := mapCompatClientError(status, "bad input")
		require.Equal(t, status, got)
		require.Equal(t, "bad input", msg)
	}
	for _, status := range []int{http.StatusGone, http.StatusForbidden, http.StatusConflict, http.StatusInternalServerError} {
		got, msg := mapCompatClientError(status, "moved to https://new.example")
		require.Equal(t, http.StatusBadGateway, got)
		require.Equal(t, "Upstream request failed", msg)
	}
}
