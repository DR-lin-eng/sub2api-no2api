//go:build unit

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/stretchr/testify/require"
)

func TestRASPConfig(t *testing.T) {
	for _, tc := range []struct {
		name, file, env string
		want            rasp.Mode
	}{
		{"default observes", "", "", rasp.Audit},
		{"config only", "block", "", rasp.Block},
		{"env only", "", " BLOCK ", rasp.Block},
		{"env overrides file", "block", "off", rasp.Off},
		{"invalid env", "audit", "blok", ""},
		{"invalid file", "enabled", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetViperWithJWTSecret(t)
			t.Setenv("SECURITY_RASP_MODE", tc.env)
			if tc.file != "" {
				path := filepath.Join(t.TempDir(), "config.yaml")
				require.NoError(t, os.WriteFile(path, []byte("security:\n  rasp:\n    mode: "+tc.file+"\n"), 0600))
				t.Setenv("SUB2API_CONFIG_FILE", path)
			}
			cfg, err := LoadForBootstrap()
			if tc.want == "" {
				require.ErrorContains(t, err, "security.rasp.mode")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.Security.RASP.Mode)
		})
	}
}
