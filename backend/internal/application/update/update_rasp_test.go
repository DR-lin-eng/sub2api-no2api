package update

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/stretchr/testify/require"
)

func TestRASPUpdateExtraction(t *testing.T) {
	before := rasp.Current()
	t.Cleanup(func() { rasp.Install(before) })
	for _, mode := range []rasp.Mode{rasp.Off, rasp.Audit, rasp.Block} {
		for _, name := range []string{"release/sub2api", "/release/sub2api", "../sub2api"} {
			rasp.Install(rasp.New(mode, false))
			dir := t.TempDir()
			archive := filepath.Join(dir, "test.tar")
			dest := filepath.Join(dir, "out")
			file, err := os.Create(archive)
			require.NoError(t, err)
			w := tar.NewWriter(file)
			require.NoError(t, w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: 4, Typeflag: tar.TypeReg}))
			_, err = w.Write([]byte("test"))
			require.NoError(t, err)
			require.NoError(t, w.Close())
			require.NoError(t, file.Close())
			err = (&UpdateService{}).extractBinary(t.Context(), archive, dest)
			switch {
			case mode == rasp.Block && name != "release/sub2api":
				require.ErrorIs(t, err, rasp.ErrBlocked)
				require.NoFileExists(t, dest)
			case name == "../sub2api":
				require.Error(t, err, "existing traversal checks must still apply")
				require.NoFileExists(t, dest)
			default:
				require.NoError(t, err)
				data, err := os.ReadFile(dest)
				require.NoError(t, err)
				require.Equal(t, "test", string(data))
			}
		}
	}
}
