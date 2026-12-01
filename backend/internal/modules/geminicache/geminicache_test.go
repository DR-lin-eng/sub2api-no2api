//go:build unit

package geminicache

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestPublicIDRoundTrip(t *testing.T) {
	id, err := NewPublicID()
	require.NoError(t, err)
	require.Len(t, id, 40)
	got, ok := ParsePublicID(NamePrefix + id)
	require.True(t, ok)
	require.Equal(t, id, got)
	_, ok = ParsePublicID("cachedContents/UPPER")
	require.False(t, ok)
	_, ok = ParsePublicID("cachedContents/../x")
	require.False(t, ok)
	require.Equal(t, "gcache:create:"+id, CreateUsageRequestID(id))
}

func TestFindAndRewriteReference(t *testing.T) {
	body := []byte(`{"cachedContent":"cachedContents/abc","contents":[]}`)
	ref, err := FindReference(body)
	require.NoError(t, err)
	require.Equal(t, "cachedContents/abc", ref.Name)
	out, err := RewriteReference(body, ref, "projects/p/locations/us-central1/cachedContents/9")
	require.NoError(t, err)
	require.Equal(t, "projects/p/locations/us-central1/cachedContents/9", gjson.GetBytes(out, "cachedContent").String())

	nested := []byte(`{"generateContentRequest":{"cachedContent":"cachedContents/abc"}}`)
	ref, err = FindReference(nested)
	require.NoError(t, err)
	require.Equal(t, []string{"generateContentRequest.cachedContent"}, ref.Paths)

	ref, err = FindReference([]byte(`{"contents":[{"parts":[{"text":"hi"}]}]}`))
	require.NoError(t, err)
	require.Nil(t, ref)
}

func TestFindReferenceRejectsAmbiguousBodies(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate":  `{"cachedContent":"cachedContents/a","cachedContent":"cachedContents/b"}`,
		"snake":      `{"cached_content":"cachedContents/a"}`,
		"conflict":   `{"cachedContent":"cachedContents/a","generateContentRequest":{"cachedContent":"cachedContents/b"}}`,
		"non_string": `{"cachedContent":1}`,
	} {
		_, err := FindReference([]byte(body))
		require.Error(t, err, name)
	}
}

func TestParseCreateRequest(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	req, err := ParseCreateRequest([]byte(`{"model":"models/gemini-2.5-flash","contents":[{"role":"user","parts":[{"text":"x"}]}],"display_name":"d"}`), now, 24*time.Hour, nil)
	require.NoError(t, err)
	require.Equal(t, "gemini-2.5-flash", req.Model)
	require.Equal(t, DefaultTTL, req.TTL)
	require.False(t, req.TTLExplicit)
	require.Equal(t, "d", req.DisplayName)
	body, err := req.UpstreamBody("models/up", "pid", 30*time.Minute)
	require.NoError(t, err)
	require.Equal(t, "models/up", gjson.GetBytes(body, "model").String())
	require.Equal(t, "1800s", gjson.GetBytes(body, "ttl").String())
	require.Equal(t, "s2a-pid", gjson.GetBytes(body, "displayName").String())
	require.True(t, gjson.GetBytes(body, "contents").Exists())

	ttl, ok := req.TTLForLimit(10 * time.Minute)
	require.True(t, ok)
	require.Equal(t, 10*time.Minute, ttl)

	req, err = ParseCreateRequest([]byte(`{"model":"m","ttl":"7200s"}`), now, 24*time.Hour, nil)
	require.NoError(t, err)
	require.True(t, req.TTLExplicit)
	_, ok = req.TTLForLimit(time.Hour)
	require.False(t, ok)

	req, err = ParseCreateRequest([]byte(`{"model":"m","expireTime":"2026-01-01T00:30:00Z"}`), now, 24*time.Hour, nil)
	require.NoError(t, err)
	require.Equal(t, 30*time.Minute, req.TTL)

	for _, bad := range []string{
		`{"ttl":"10s"}`,
		`{"model":"m","ttl":"90000s"}`,
		`{"model":"m","ttl":"10s","expireTime":"2026-01-01T00:30:00Z"}`,
		`{"model":"m","ttl":"-1s"}`,
		`{"model":"m","displayName":"` + strings.Repeat("x", 129) + `"}`,
		`{"model":"m","displayName":"a","display_name":"b"}`,
		`[1]`,
		`{"model":"m"} {}`,
	} {
		_, err := ParseCreateRequest([]byte(bad), now, 24*time.Hour, nil)
		require.Error(t, err, bad)
	}
}

func TestParsePatchRequest(t *testing.T) {
	now := time.Now()
	ttl, err := ParsePatchRequest([]byte(`{"ttl":"600s"}`), "ttl", now, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 10*time.Minute, ttl)
	_, err = ParsePatchRequest([]byte(`{"ttl":"600s","model":"x"}`), "", now, time.Hour)
	require.Error(t, err)
	_, err = ParsePatchRequest([]byte(`{"ttl":"600s"}`), "displayName", now, time.Hour)
	require.Error(t, err)
	_, err = ParsePatchRequest([]byte(`{}`), "", now, time.Hour)
	require.Error(t, err)
	_, err = ParsePatchRequest([]byte(`{"ttl":"7200s"}`), "", now, time.Hour)
	require.Error(t, err)
}

func TestUpstreamNamesAndMeta(t *testing.T) {
	require.True(t, ValidUpstreamName("cachedContents/abc-1"))
	loc, ok := VertexUpstreamLocation("projects/p/locations/global/cachedContents/1")
	require.True(t, ok)
	require.Equal(t, "global", loc)
	require.False(t, ValidUpstreamName("cachedContents/../../x"))
	require.False(t, ValidUpstreamName("https://evil/cachedContents/1"))

	meta := ParseUpstreamMeta([]byte(`{"name":"cachedContents/x","usageMetadata":{"totalTokenCount":4096},"expireTime":"2026-01-01T01:00:00Z"}`))
	require.Equal(t, int64(4096), meta.TotalTokenCount)
	limit := time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC)
	require.Equal(t, limit, ClampExpire(meta.ExpireTime, limit))
	require.True(t, IsNotFound(404, nil))
	require.True(t, IsNotFound(403, []byte(`{"error":{"message":"CachedContent not found (or permission denied)"}}`)))
	require.False(t, IsNotFound(403, []byte(`{"error":{"message":"quota"}}`)))
}

func BenchmarkFindReferenceNoCache(b *testing.B) {
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"` + strings.Repeat("hello ", 4096) + `"}]}]}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = FindReference(body)
	}
}

func BenchmarkFindReferenceWithCache(b *testing.B) {
	body := []byte(`{"cachedContent":"cachedContents/abc","contents":[{"role":"user","parts":[{"text":"` + strings.Repeat("hello ", 4096) + `"}]}]}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = FindReference(body)
	}
}
