package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".service-arch-baseline.json", `{"max_root_files":2,"legacy_files":["legacy.go"]}`)
	put(t, root, "internal/application/service/legacy.go", "package service\n")
	return root
}

func put(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCompatibilityAliasAndCommentsAllowed(t *testing.T) {
	root := fixture(t)
	put(t, root, "internal/application/service/backup_alias.go", "package service\n")
	put(t, root, "internal/application/backup/service.go", "package backup\n// github.com/DR-lin-eng/sub2api-no2api/internal/application/service\n")
	if err := check(root); err != nil {
		t.Fatal(err)
	}
}

func TestNewImplementationRejectedBelowCap(t *testing.T) {
	root := fixture(t)
	put(t, root, "internal/application/service/new_business.go", "package service\n")
	if err := check(root); err == nil || !strings.Contains(err.Error(), "new service implementation") {
		t.Fatalf("got %v", err)
	}
}

func TestAliasCannotExceedWatermark(t *testing.T) {
	root := fixture(t)
	put(t, root, "internal/application/service/a_alias.go", "package service\n")
	put(t, root, "internal/application/service/b_alias.go", "package service\n")
	if err := check(root); err == nil || !strings.Contains(err.Error(), "cap is 2") {
		t.Fatalf("got %v", err)
	}
}

func TestFacadeImportWatermarkRejectsAddedImport(t *testing.T) {
	root := fixture(t)
	put(t, root, ".service-arch-baseline.json", `{"max_root_files":2,"legacy_files":["legacy.go"],"max_facade_import_files":{"infrastructure":1}}`)
	put(t, root, "internal/infrastructure/one.go", `package infrastructure; import _ "github.com/DR-lin-eng/sub2api-no2api/internal/application/service"`)
	if err := check(root); err != nil {
		t.Fatal(err)
	}
	put(t, root, "internal/infrastructure/two.go", `package infrastructure; import _ "github.com/DR-lin-eng/sub2api-no2api/internal/application/service"`)
	if err := check(root); err == nil || !strings.Contains(err.Error(), "imports; cap is 1") {
		t.Fatalf("got %v", err)
	}
}

func TestReverseImportRejectedInEveryLayer(t *testing.T) {
	for _, dir := range []string{"domain", "ports", "application/backup", "application/upstream/grok", "modules/payment/usecase", "modules/activitycenter/usecase", "testutil"} {
		t.Run(dir, func(t *testing.T) {
			root := fixture(t)
			put(t, root, "internal/"+dir+"/reverse_test.go", "package test\nimport (\n facade `github.com/DR-lin-eng/sub2api-no2api/internal/application/service`\n)\n")
			if err := check(root); err == nil || !strings.Contains(err.Error(), "imports the service facade") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestLowerLayersRejectImplementationDependencies(t *testing.T) {
	cases := []struct{ dir, dependency string }{
		{"domain", "ports"}, {"domain", "application/settings"}, {"domain", "platform/config"},
		{"ports", "application/gateway"}, {"ports", "infrastructure/repository"},
		{"application/ops", "infrastructure/repository"}, {"application/service/subpackage", "transport/http"},
		{"testutil", "application/settings"}, {"testutil", "transport/http/handler"},
	}
	for _, tc := range cases {
		t.Run(tc.dir+"/"+tc.dependency, func(t *testing.T) {
			root := fixture(t)
			put(t, root, "internal/"+tc.dir+"/dependency.go", "package sample\nimport _ "+strconv.Quote("github.com/DR-lin-eng/sub2api-no2api/internal/"+tc.dependency)+"\n")
			if err := check(root); err == nil || !strings.Contains(err.Error(), "dependency direction") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestApplicationGuardIncludesWiringAndTaggedTests(t *testing.T) {
	for _, file := range []string{"ops/wire.go", "service/wire.go", "identity/cache_test.go"} {
		t.Run(file, func(t *testing.T) {
			root := fixture(t)
			put(t, root, ".service-arch-baseline.json", `{"max_root_files":2,"legacy_files":["legacy.go","wire.go"]}`)
			put(t, root, "internal/application/"+file, "//go:build unit\n\npackage sample\nimport _ \"github.com/redis/go-redis/v9\"\n")
			if err := check(root); err == nil || !strings.Contains(err.Error(), "Redis client") {
				t.Fatalf("got %v", err)
			}
		})
	}
}
