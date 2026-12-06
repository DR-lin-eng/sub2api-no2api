package content

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func TestContentModerationServiceUsesConfiguredWorkersAndStops(t *testing.T) {
	cfg := DefaultContentModerationConfig()
	cfg.WorkerCount = 2
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := NewContentModerationService(
		&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
			domain.SettingKeyContentModerationConfig: string(raw),
		}},
		&testutil.ContentModerationTestRepo{},
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	service.workerMu.Lock()
	workerCount := len(service.workerCancels)
	service.workerMu.Unlock()
	if workerCount != 2 {
		t.Fatalf("expected 2 configured workers, got %d", workerCount)
	}

	service.Stop()
	service.Stop()
	service.workerMu.Lock()
	workerCount = len(service.workerCancels)
	service.workerMu.Unlock()
	if workerCount != 0 {
		t.Fatalf("expected all workers to stop, got %d", workerCount)
	}
	if !service.stopped.Load() {
		t.Fatal("service did not record stopped lifecycle state")
	}
}

func TestContentModerationServicePrunesRemovedAPIKeyHealth(t *testing.T) {
	service := &ContentModerationService{keyHealth: make(map[string]*contentModerationKeyHealth)}
	service.beginModerationAPIKeyCall("keep")
	service.beginModerationAPIKeyCall("remove")
	service.pruneAPIKeyHealth([]string{"keep"})

	service.keyHealthMu.Lock()
	defer service.keyHealthMu.Unlock()
	if len(service.keyHealth) != 1 || service.keyHealth[moderationAPIKeyHash("keep")] == nil {
		t.Fatalf("unexpected retained key health: %#v", service.keyHealth)
	}
}
