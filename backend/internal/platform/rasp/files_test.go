package rasp

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenRegularPolicy(t *testing.T) {
	base := t.TempDir()
	original := filepath.Join(base, "page.md")
	require.NoError(t, os.WriteFile(original, []byte("original"), 0600))
	g := New(Block, false)
	f, err := g.OpenRegular(t.Context(), base, original)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	require.NoError(t, os.Rename(original, filepath.Join(base, "moved.md")))
	require.NoError(t, os.WriteFile(original, []byte("replacement"), 0600))
	content, err := io.ReadAll(f)
	require.NoError(t, err)
	require.Equal(t, "original", string(content))

	_, err = g.OpenRegular(t.Context(), base, filepath.Join(base, "missing"))
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Zero(t, g.rules[fileBoundary].hits.Load())
	_, err = g.OpenRegular(t.Context(), base, base)
	require.ErrorIs(t, err, ErrBlocked)
	require.EqualValues(t, 1, g.rules[fileType].hits.Load())

	outside := t.TempDir()
	target := filepath.Join(outside, "fixture.md")
	require.NoError(t, os.WriteFile(target, []byte("benign fixture"), 0600))
	require.NoError(t, os.Symlink(target, filepath.Join(base, "link")))
	require.NoError(t, os.Symlink(outside, filepath.Join(base, "outside")))
	for _, name := range []string{target, filepath.Join(base, "link"), filepath.Join(base, "outside", "fixture.md")} {
		for _, mode := range []Mode{Off, Audit, Block} {
			guard := New(mode, false)
			file, err := guard.OpenRegular(t.Context(), base, name)
			if mode == Block {
				require.ErrorIs(t, err, ErrBlocked)
				require.Nil(t, file)
			} else {
				require.NoError(t, err)
				require.NoError(t, file.Close())
			}
			if mode != Off {
				require.EqualValues(t, 1, guard.rules[fileBoundary].hits.Load())
			}
		}
	}
}

func TestArchivePolicy(t *testing.T) {
	g := New(Block, false)
	require.NoError(t, g.CheckArchiveEntry(t.Context(), "./release/sub2api", false))
	require.NoError(t, g.CheckArchiveEntry(t.Context(), "release/", false))
	for _, entry := range []string{"/abs/file", "../other", "folder/../file", "C:\\outside", "bad\x00name"} {
		require.ErrorIs(t, g.CheckArchiveEntry(t.Context(), entry, false), ErrBlocked)
		require.NoError(t, New(Audit, false).CheckArchiveEntry(t.Context(), entry, false))
	}
	require.ErrorIs(t, g.CheckArchiveEntry(t.Context(), "link", true), ErrBlocked)
}
