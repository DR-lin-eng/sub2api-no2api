# Backend Scripts

| 文件 | 作用 |
| --- | --- |
| `resolve-version.sh` | 解析构建版本 |
| `check-source-layout.sh` | 检查目录边界和超长文件基线 |
| `run-go-tests.sh` | 按测试模式动态筛选含测试文件的 Go 包（跳过 `[no test files]` 包与重复单元测试），并对大型单元测试包做进程级分片并行执行 |
| [test-rasp.sh](test-rasp.sh) | 资源受限的 RASP、PostgreSQL 和备份往返测试，见 [运行说明](../../docs/RASP.md) |
| `finalize-ingress-reject-cleanup.sql` | 入口拒绝日志清理收尾 SQL |
| `test-responses-image-ssrf.sh`, `responses-image-ssrf-baseline-overlay.json` | 在无外部出口的 Docker 网络中对照复现修复前后的 Responses 图片编辑 SSRF；固定基线 ref，保留测试日志并自动清理容器/网络 |

脚本必须支持从任意工作目录调用，并在失败时返回非零状态。

从仓库根目录执行 `bash backend/scripts/test-responses-image-ssrf.sh`。测试依赖已缓存的 `golang:1.26.11-bookworm` 镜像、Go 模块及构建缓存；默认使用 `sub2api-go-mod-cache` 和 `sub2api-go-build-cache` Docker 卷，可通过 `SUB2API_SSRF_GOMOD_VOLUME` / `SUB2API_SSRF_GOBUILD_VOLUME` 指定。`SUB2API_SSRF_BASELINE_REF` 可替换已确认含漏洞的基线提交。测试使用 `ssrf_docker` tag，与 PostgreSQL/Redis Testcontainers 的 `integration` 入口独立。

`check-service-arch.sh` 运行 `servicearch`，按 Go 导入声明检查兼容包水位和跨层依赖。应用层检查包含装配文件和带标签的测试。
