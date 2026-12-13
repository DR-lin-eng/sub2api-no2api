// Command servicearch enforces the shrinking service facade and dependency direction.
package main

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type baseline struct {
	MaxRootFiles         int            `json:"max_root_files"`
	MaxFacadeImportFiles map[string]int `json:"max_facade_import_files"`
	LegacyFiles          []string       `json:"legacy_files"`
}

func check(root string) error {
	data, err := os.ReadFile(filepath.Join(root, ".service-arch-baseline.json"))
	if err != nil {
		return err
	}
	var limit baseline
	if err := json.Unmarshal(data, &limit); err != nil {
		return err
	}
	allowed := make(map[string]bool, len(limit.LegacyFiles))
	for _, name := range limit.LegacyFiles {
		allowed[name] = true
	}
	const module = "github.com/DR-lin-eng/sub2api-no2api/"
	const facade = module + "internal/application/service"
	for layer, maxFiles := range limit.MaxFacadeImportFiles {
		layerDir := filepath.Join(root, "internal", layer)
		importingFiles := 0
		err := filepath.WalkDir(layerDir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				value, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if value == facade {
					importingFiles++
					break
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if importingFiles > maxFiles {
			return fmt.Errorf("internal/%s has %d service facade imports; cap is %d", layer, importingFiles, maxFiles)
		}
	}
	serviceDir := filepath.Join(root, "internal/application/service")
	entries, err := os.ReadDir(serviceDir)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		count++
		if !allowed[name] && !strings.HasSuffix(name, "_alias.go") {
			return fmt.Errorf("new service implementation %s: create an application subpackage or module", name)
		}
	}
	if count > limit.MaxRootFiles {
		return fmt.Errorf("service has %d production files; cap is %d", count, limit.MaxRootFiles)
	}
	for _, dir := range []string{"internal/domain", "internal/ports", "internal/application", "internal/modules/payment/usecase", "internal/modules/activitycenter/usecase", "internal/testutil"} {
		path := filepath.Join(root, dir)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				value, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if value == facade && filepath.Dir(path) != serviceDir {
					return fmt.Errorf("%s imports the service facade", path)
				}
				if dir == "internal/application" && (value == "github.com/redis/go-redis/v9" || strings.HasPrefix(value, "github.com/redis/go-redis/v9/")) {
					return fmt.Errorf("%s imports the Redis client directly", path)
				}
				forbidden := []string{}
				switch dir {
				case "internal/application":
					forbidden = []string{"internal/infrastructure", "internal/transport"}
				case "internal/domain":
					forbidden = []string{"internal/ports", "internal/application", "internal/infrastructure", "internal/transport", "internal/platform/config"}
				case "internal/ports":
					forbidden = []string{"internal/application", "internal/infrastructure", "internal/transport"}
				case "internal/testutil":
					forbidden = []string{"internal/application", "internal/infrastructure", "internal/transport"}
				}
				for _, prefix := range forbidden {
					if value == module+prefix || strings.HasPrefix(value, module+prefix+"/") {
						return fmt.Errorf("%s violates %s dependency direction: %s", path, dir, value)
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	fmt.Printf("service architecture OK: %d/%d root files; no reverse imports\n", count, limit.MaxRootFiles)
	return nil
}

func main() {
	if err := check("."); err != nil {
		fmt.Fprintln(os.Stderr, "service architecture:", err)
		os.Exit(1)
	}
}
