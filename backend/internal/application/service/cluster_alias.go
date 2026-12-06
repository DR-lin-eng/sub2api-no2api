package service

import cluster "github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"

// Compatibility names retain the pre-migration application API.
type ClusterHealthChecker = cluster.ClusterHealthChecker

type ClusterLoadSampler = cluster.ClusterLoadSampler

type ClusterReleaseService = cluster.ClusterReleaseService

type ClusterReleaseUpdater = cluster.ClusterReleaseUpdater

type ClusterService = cluster.ClusterService

var NewClusterLoadSampler = cluster.NewClusterLoadSampler

var NewClusterReleaseService = cluster.NewClusterReleaseService

var NewClusterService = cluster.NewClusterService

var ProvideClusterReleaseService = cluster.ProvideClusterReleaseService

var ProvideClusterService = cluster.ProvideClusterService
