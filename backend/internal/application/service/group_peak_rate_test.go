package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

func init() {
	// 测试固定全局时区为 UTC，确保判定可复现。
	_ = timezone.Init("UTC")
}
