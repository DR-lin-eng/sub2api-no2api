package media

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/google/wire"
	"go.uber.org/zap"
)

// ProvideImageStorageSettingService 构造异步生图对象存储的后台设置服务。
//
// config.yaml 里的 image_storage 作为回落：后台从未保存过设置时沿用它，
// 使升级前已通过配置文件开启该功能的部署不被打断。
func ProvideImageStorageSettingService(
	settingRepo ports.SettingRepository,
	encryptor ports.SecretEncryptor,
	backup ImageStorageBackup,
	factory ports.ImageStorageFactory,
	cfg *config.Config,
	upstream ports.HTTPUpstream,
) *ImageStorageSettingService {
	if cfg.ImageStorage.Enabled && !cfg.ImageStorage.Active() {
		// 列出具体缺失的键。若这些键其实已在环境变量里设过，说明它们没被读进来，
		// 请确认 setDefaults 中已为其注册默认值（见 config.setEnvReachableDefaults）。
		logger.L().Warn("image_storage.enabled is true in config but object storage is not fully configured; configure it in the admin UI or complete the config file",
			zap.Strings("missing_keys", cfg.ImageStorage.MissingCredentialKeys()))
	}
	svc := NewImageStorageSettingService(settingRepo, encryptor, backup, factory, cfg.ImageStorage)
	svc.upstream = upstream
	svc.allowHTTP = cfg.Security.URLAllowlist.AllowInsecureHTTP
	return svc
}

// ProvideImageTaskService 构造异步图片任务服务。
//
// 对象存储是异步图片任务的启用前提：仅当开关打开且凭证齐全时功能才可用，否则整体禁用
// （handler 返回 404，不创建任务、不写 Redis），从而避免大 base64 结果撑爆 Redis。
// 启用状态由 settings 服务在运行时解析，因此后台改开关后无需重启即可生效。
func ProvideImageTaskService(store ports.ImageTaskStore, settings *ImageStorageSettingService, cfg *config.Config) *ImageTaskService {
	svc := NewImageTaskServiceWithResolver(store, settings.Resolver(), defaultImageTaskTTL, defaultImageTaskExecutionTimeout)
	if seconds := cfg.ImageTaskResultTTLSeconds; seconds > 0 && int64(seconds) <= int64((1<<63-1)/time.Second) {
		svc.resultTTL = time.Duration(seconds) * time.Second
	}
	svc.setMaxInFlight(cfg.ImageStorage.MaxInFlight)
	return svc
}

var ProviderSet = wire.NewSet(ProvideMediaStudioService, ProvideImageStorageSettingService, ProvideImageTaskService)
