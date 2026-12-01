package middleware

import (
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
)

func TestIsMultimodalVideoTaskRead(t *testing.T) {
	for _, path := range []string{"/v1/videos/task_123", "/v1/videos/task_123/content", "/videos/task_123", "/videos/task_123/content"} {
		require.True(t, isMultimodalVideoTaskRead(http.MethodGet, path), path)
		require.False(t, isMultimodalVideoTaskRead(http.MethodPost, path), path)
	}
	for _, path := range []string{
		"/v1/videos", "/v1/videos/", "/v1/videos/task_123/", "/v1/videos/task_123/content/extra",
		"/v1/videos/task_123/metadata", "/v1/videos/generations", "/v1/videos/edits", "/v1/videos/extensions",
		"/v1/images/tasks/task_123",
	} {
		require.False(t, isMultimodalVideoTaskRead(http.MethodGet, path), path)
	}
}

func TestIsArkVideoTaskOwnerRequest(t *testing.T) {
	for _, path := range []string{"/api/v3/contents/generations/tasks/cgt-1", "/v1/contents/generations/tasks/cgt-1"} {
		require.True(t, isArkVideoTaskOwnerRequest(http.MethodGet, path), path)
		require.True(t, isArkVideoTaskOwnerRequest(http.MethodDelete, path), path)
		require.False(t, isArkVideoTaskOwnerRequest(http.MethodPost, path), path)
	}
	for _, path := range []string{"/api/v3/contents/generations/tasks", "/api/v3/contents/generations/tasks/", "/v1/contents/generations/tasks/a/b", "/v1/videos/x"} {
		require.False(t, isArkVideoTaskOwnerRequest(http.MethodDelete, path), path)
	}
}
