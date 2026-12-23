# 构建、发布与回退

文档站与应用前端各有构建产物。文档站在域名根路径提供教程、搜索索引和截图；应用的 JS、CSS 默认由 Go 服务内嵌，也可按版本在文档站的 `/s2a/` 路径分发。

<ol class="steps">
  <li><strong>文档构建</strong><br>Markdown 与本地搜索</li>
  <li><strong>应用构建</strong><br>Vite 分包与完整性清单</li>
  <li><strong>组装站点</strong><br>保留文档，加入版本目录</li>
  <li><strong>验证入口</strong><br>主站可回退到内嵌资源</li>
</ol>

## 先在本地复现构建

在有 Git 历史的检出目录从仓库根目录执行。安装 Node.js 24 和仓库指定的 pnpm。每次在同一工作区做第二次构建前，先保留需要的上一份产物。

```bash
git rev-parse HEAD
make check-docs check-repository-hygiene
pnpm --dir docs-site install --frozen-lockfile
DOCS_BASE=/ pnpm --dir docs-site run build
python3 docs-site/.vitepress/check_site.py --base / --project .
pnpm --dir docs-site run preview
```

打开终端给出的地址。检查首页、目录、搜索、示例地址替换、放大图、暗色模式和手机导航。停止预览后，子目录部署可用 `DOCS_BASE=/manual-demo/` 分别运行 build 和 preview。链接、图标、脚本和样式都要带此前缀。正式自定义域名根路径构建用 `/`，不要带项目仓库名。

## 本地组合预览

需要同时验收应用分包时，在根目录执行下列命令。`frontend-export` 输出与当前源码构建相符的前端，组装工具要求**全新的输出目录**。它不上传文件。

```bash
CHECK_DIR=$(mktemp -d)
DOCS_BASE=/ pnpm --dir docs-site run build
node --test tools/assemble-pages.test.mjs
docker build --target frontend-export --output "type=local,dest=$CHECK_DIR/frontend" .
node tools/assemble-pages.mjs docs-site/.vitepress/dist "$CHECK_DIR/frontend" "$CHECK_DIR/preview"
```

组装结果位于 `preview/site/`。检查 `index.html`、`manual/` 与 `s2a/<buildId>/ready.txt`。`buildId` 来源于应用清单，文件逐个核对摘要。`preview/history/` 是后续构建复用的历史，不能当成公共站点根目录。不要把文档页面放在保留目录 `s2a`。

## 仓库工作流如何选择产物

| 触发方式 | 需要确认 |
| --- | --- |
| Pull request | 构建、校验路径与组合预览，不对外发布 |
| 普通 main 更新 | 成功的镜像流程将同一应用构建交给文档流程，更新 GitHub Pages |
| 正式 Release | 复用该发行版的 `frontend-dist`。配置好中国站项目时更新 GitHub Pages 和 EdgeOne |
| 手动重建文档 | 普通重建不填发布编号，只更新 GitHub Pages。标签发布由默认分支的发布衔接流程处理 |

维护者查看 [Docs Site 工作流](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/.github/workflows/docs-site.yml) 和 [Release documentation](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/.github/workflows/release-docs.yml)。对外发布前核对目标仓库、分支、运行编号、产物来源和站点。合并脚本保留有限的历史版本供旧标签页与回退使用。

## 出现白屏或版本不一致

1. 对照部署记录、入口 HTML 与应用构建指纹，检查网页是从哪一个区域加载 JS 和 CSS。文档首页正常不能证明目标应用分包已存在。
2. 业务站可从 `/admin/settings?__asset_try=local` 临时使用内嵌前端，按[区域加速设置](/admin/proxy#assets)切回本站。保留已发布版本目录，复核缓存与 CSP。
3. 文档改动回退使用已验证的源码和相匹配的资源历史。应用回退还需核对数据库、未完成的支付与媒体任务及[节点版本锁](/admin/cluster)。不要为修正文档路径回滚业务数据库。
