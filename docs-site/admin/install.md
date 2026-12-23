# 安装向导与其他部署方式

第一次搭建且服务器已有 Docker，请从 [Docker 部署与升级](/admin/deploy) 开始。本页帮助你判断数据放在哪里、何时需要网页安装，以及某些菜单为什么没有出现。

## 选择部署方式

| 使用环境 | 入口 | 首次安装与数据 |
| --- | --- | --- |
| Linux 上希望方便备份目录 | `deploy/docker-compose.local.yml` | 自动初始化，应用和 PostgreSQL 用宿主目录 |
| 习惯使用 Docker 命名卷 | `deploy/docker-compose.yml` | 自动初始化，迁机前定位并备份相应卷 |
| 已有 PostgreSQL、Redis 和 systemd | `deploy/install.sh` 或发行版二进制 | 首次启动可用网页向导，服务账号需要写入数据目录 |
| Apple 芯片 Mac 本地使用 | `deploy/apple-container.sh` | 脚本按顺序启动三个服务，持久化到独立卷 |

原地更新时沿用**原 Compose 文件、项目名、数据库和数据卷**。若启动后突然出现全新向导或空账号，先停止新写入，检查目录和实际挂载，避免误初始化到空数据库。恢复和换机另见[备份与迁移](/admin/maintenance)。

## 用网页向导安装 {#wizard}

仅适用于尚未安装、未走自动初始化的实例。先限制安装入口只对操作人员开放。准备一份空 PostgreSQL 数据库、具备建表和迁移权限的应用账号和可用 Redis。首次打开站点的 `/setup`。

<DocShot name="setup" width="704" height="900" narrow caption="安装向导的四步进度。PostgreSQL 使用下方的 SSL 模式，标着「连接 Redis 时使用 TLS」的开关控制 Redis。" />

1. **数据库配置**　填应用进程能访问的主机、端口、用户名、密码和库名，按实际证书要求选择 SSL 模式。点 **测试连接**。容器里的 `localhost` 指当前容器，同一 Compose 网络的数据库通常填服务名。
2. **Redis 配置**　填主机、端口和数据库编号，使用 ACL 时加用户名和密码。启用 TLS 时核对域名和证书。连接不通先查网络和认证，不要通过公开数据库端口解决。
3. **管理员账户**　填写可用邮箱和独立密码。当前向导按 UTF-8 校验 8 至 72 **字节**，中文等字符会占多个字节。两次输入一致才可继续。
4. **准备安装**　逐项确认目标库、Redis 和管理员邮箱，再提交一次。等待服务完成迁移和重启。安装后登录并按页面要求阅读首次运行提示，继续[创建第一个分组](/admin/start)。

在应用宿主机执行以下只读检查，示例假设本机端口为 8080。

```bash
curl -fsS http://127.0.0.1:8080/setup/status
curl -fsS http://127.0.0.1:8080/health
curl -fsS http://127.0.0.1:8080/ready
```

正常模式下第一条返回 `data.needs_setup=false`，后两条分别应有 `status=ok` 和 `ready=true`。若安装后反复出现向导，检查应用数据目录的写入权限、配置文件和安装标记是否随进程重建保留。已有库不要靠清除标记重置管理员。

## Linux 二进制与 systemd

在全新服务器准备好依赖，从已核实版本的仓库 **deploy/** 目录检查安装脚本和服务文件。以下安装步骤会修改系统并注册服务，仅在准备安装的主机执行。

```bash
less install.sh
less sub2api.service
sudo bash ./install.sh
sudo systemctl status sub2api --no-pager
sudo journalctl -u sub2api -n 60 --no-pager
```

核对实际的 `ExecStart`、`WorkingDirectory`、监听地址和数据目录。检查日志时注意首次凭据，分享前脱敏。仅启动了二进制却打不开页面时，核实是否用带嵌入前端的发行版。源码本地调试见[本地运行](/develop/local)。

## Apple container

仓库脚本面向 Apple 芯片、macOS 26 及以上、`container` 1.1.0 及以上。在一份独立项目的 **deploy/** 目录中执行。首次初始化后先审核 `.env`，再启动。

```bash
container --version
./apple-container.sh init
# 在编辑器中检查 .env 的端口、口令和绑定地址
./apple-container.sh up
./apple-container.sh status
```

使用字面值 `KEY=value`，不要把 Compose 插值复制过来。重启主机后需要再次执行 `up`。检查失败可用 `./apple-container.sh logs app`。停止并保留数据用 `./apple-container.sh down`。详见[脚本与升级说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/APPLE_CONTAINER.md)。

## 分清三类设置 {#modes}

- **运行模式**　`RUN_MODE=standard` 提供完整用户和计费流程。`simple` 用于内部场景，跳过通常的余额检查且隐藏多项商业化和用户菜单。默认分组补齐、分组隔离和 Key 窗口限制另有简易模式选项。生产计费站点请核实为 standard。
- **Backend 模式**　在系统设置中控制用户注册、自助访问和后台使用。部分登录、授权、查量和支付结果页有各自的访问规则。误开后用有权限的管理员会话恢复。
- **部署模式**　`DEPLOYMENT_MODE` 决定单机或[多实例](/admin/cluster)运行。切换部署拓扑不会自动配置共享数据库、Redis 或负载均衡。
