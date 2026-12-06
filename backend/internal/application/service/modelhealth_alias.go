package service

import appmodelhealth "github.com/DR-lin-eng/sub2api-no2api/internal/application/modelhealth"

// Compatibility names retain the pre-migration application API.
var BuildPlazaHealthSnapshot = appmodelhealth.BuildPlazaHealthSnapshot

var FilterPlazaHealthSnapshot = appmodelhealth.FilterPlazaHealthSnapshot

type ModelPlazaHealthService = appmodelhealth.ModelPlazaHealthService

const PlazaHealthStatusDegraded = appmodelhealth.PlazaHealthStatusDegraded

const PlazaHealthStatusHealthy = appmodelhealth.PlazaHealthStatusHealthy

const PlazaHealthStatusIdle = appmodelhealth.PlazaHealthStatusIdle

const PlazaHealthStatusUnhealthy = appmodelhealth.PlazaHealthStatusUnhealthy

type PlazaMonitoringReader = appmodelhealth.PlazaMonitoringReader

type PlazaRuntimeReader = appmodelhealth.PlazaRuntimeReader

var ProvideModelPlazaHealthService = appmodelhealth.ProvideModelPlazaHealthService
