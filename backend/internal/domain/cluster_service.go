package domain

import (
	"errors"
	"time"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const (
	ClusterInstanceStatusOnline  = "online"
	ClusterInstanceStatusStale   = "stale"
	ClusterInstanceStatusStopped = "stopped"

	ClusterTaskStatusRunning   = "running"
	ClusterTaskStatusSucceeded = "succeeded"
	ClusterTaskStatusFailed    = "failed"
	ClusterTaskStatusLost      = "lost"
)

var (
	ErrClusterTaskLeaseLost    = errors.New("cluster task lease lost")
	ErrClusterNodeNotFound     = infraerrors.NotFound("CLUSTER_NODE_NOT_FOUND", "cluster node not found")
	ErrClusterNodeNameConflict = infraerrors.Conflict("CLUSTER_NODE_NAME_CONFLICT", "cluster node name is already in use")
	ErrClusterNodeNameInvalid  = infraerrors.BadRequest("CLUSTER_NODE_NAME_INVALID", "cluster node name is invalid")
)

type ClusterInstance struct {
	NodeID         string               `json:"node_id"`
	RunnerID       string               `json:"runner_id"`
	NodeName       string               `json:"node_name"`
	DeploymentMode string               `json:"deployment_mode"`
	WorkerMode     string               `json:"worker_mode"`
	WorkerEnabled  bool                 `json:"worker_enabled"`
	Version        string               `json:"version"`
	Hostname       string               `json:"hostname"`
	ProcessID      int                  `json:"process_id"`
	DatabaseOK     bool                 `json:"database_ok"`
	RedisOK        bool                 `json:"redis_ok"`
	StartedAt      time.Time            `json:"started_at"`
	LastSeenAt     time.Time            `json:"last_seen_at"`
	StoppedAt      *time.Time           `json:"stopped_at,omitempty"`
	Status         string               `json:"status"`
	Current        bool                 `json:"current"`
	Load           *ClusterInstanceLoad `json:"load,omitempty"`
}

type ClusterTaskRun struct {
	ID           int64          `json:"id"`
	RunID        string         `json:"run_id"`
	TaskKey      string         `json:"task_key"`
	Status       string         `json:"status"`
	NodeName     string         `json:"node_name"`
	RunnerID     string         `json:"runner_id"`
	Metadata     map[string]any `json:"metadata"`
	Result       map[string]any `json:"result"`
	ErrorMessage string         `json:"error_message"`
	StartedAt    time.Time      `json:"started_at"`
	HeartbeatAt  time.Time      `json:"heartbeat_at"`
	LeaseUntil   time.Time      `json:"lease_until"`
	FinishedAt   *time.Time     `json:"finished_at,omitempty"`
}

type ClusterDeploymentStatus struct {
	Mode                       string `json:"mode"`
	NodeID                     string `json:"node_id"`
	NodeName                   string `json:"node_name"`
	RunnerID                   string `json:"runner_id"`
	WorkerMode                 string `json:"worker_mode"`
	WorkerEnabled              bool   `json:"worker_enabled"`
	FrontendEnabled            bool   `json:"frontend_enabled"`
	HeartbeatIntervalSeconds   int    `json:"heartbeat_interval_seconds"`
	StaleAfterSeconds          int    `json:"stale_after_seconds"`
	TaskLeaseSeconds           int    `json:"task_lease_seconds"`
	UpdateDriver               string `json:"update_driver"`
	RolloutPollSeconds         int    `json:"rollout_poll_seconds"`
	RolloutDrainGraceSeconds   int    `json:"rollout_drain_grace_seconds"`
	RolloutDrainTimeoutSeconds int    `json:"rollout_drain_timeout_seconds"`
	RolloutVerifyHeartbeats    int    `json:"rollout_verify_heartbeats"`
}

type ClusterSummary struct {
	OnlineNodes    int `json:"online_nodes"`
	StaleNodes     int `json:"stale_nodes"`
	StoppedNodes   int `json:"stopped_nodes"`
	WorkerNodes    int `json:"worker_nodes"`
	ActiveTasks    int `json:"active_tasks"`
	UnhealthyNodes int `json:"unhealthy_nodes"`
}

type ClusterStatus struct {
	Deployment ClusterDeploymentStatus `json:"deployment"`
	Summary    ClusterSummary          `json:"summary"`
	Instances  []ClusterInstance       `json:"instances"`
	Tasks      []ClusterTaskRun        `json:"tasks"`
	Release    *ClusterReleaseOverview `json:"release,omitempty"`
	ObservedAt time.Time               `json:"observed_at"`
}
