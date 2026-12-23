import { defineConfig } from 'vitepress'

// This site is served from a custom domain at the origin root.
// Keep local builds aligned with the production DOCS_BASE set by the workflow.
const base = normalizeBase(process.env.DOCS_BASE ?? '/')
const repo = 'https://github.com/DR-lin-eng/sub2api-no2api'

function normalizeBase(value: string): string {
  const trimmed = value.trim().replace(/^\/+|\/+$/g, '')
  return trimmed ? `/${trimmed}/` : '/'
}

const adminSidebar = [
  {
    text: '站点起步',
    items: [
      { text: '按功能查找', link: '/guide/directory' },
      { text: '管理员入门', link: '/admin/start' },
      { text: 'Docker 部署与升级', link: '/admin/deploy' },
      { text: '安装向导与其他部署方式', link: '/admin/install' },
      { text: '反向代理与静态加速', link: '/admin/proxy' },
      { text: '站点、注册与邮件', link: '/admin/settings' },
      { text: '登录方式与身份源', link: '/admin/identity' },
      { text: '功能开关与自定义页面', link: '/admin/features' }
    ]
  },
  {
    text: '配置网关',
    collapsed: true,
    items: [
      { text: '分组与访问范围', link: '/admin/groups' },
      { text: '上游账号与模型同步', link: '/admin/accounts' },
      { text: '账号批量操作与定时测试', link: '/admin/account-operations' },
      { text: '网关调度与容量', link: '/admin/scheduling' },
      { text: '代理与 IPv6 出口', link: '/admin/egress' },
      { text: '渠道配置与模型映射', link: '/admin/channels' },
      { text: '自定义模型与请求模板', link: '/admin/custom-models' },
      { text: '价格、倍率与对账', link: '/admin/billing' },
      { text: '组合分组与路由', link: '/admin/composite' }
    ]
  },
  {
    text: '厂商接入',
    collapsed: true,
    items: [
      { text: '按厂商查找', link: '/admin/providers/' },
      { text: 'OpenAI 与兼容中转', link: '/admin/providers/openai' },
      { text: 'Anthropic、Bedrock 与 Vertex', link: '/admin/providers/anthropic' },
      { text: 'Gemini 与 Antigravity', link: '/admin/providers/google' },
      { text: 'DeepSeek、Kimi、智谱、MiniMax', link: '/admin/providers/domestic' },
      { text: 'Grok 与 Ollama Cloud', link: '/admin/providers/grok' },
      { text: 'OpenCode、Command Code、Cline', link: '/admin/providers/aggregators' },
      { text: 'TypeSafe / Jev', link: '/admin/providers/typesafe' },
      { text: '多模态与媒体工坊', link: '/admin/providers/media' }
    ]
  },
  {
    text: '用户与运营',
    collapsed: true,
    items: [
      { text: '用户与员工权限', link: '/admin/access' },
      { text: '额度与订阅变更', link: '/admin/quotas' },
      { text: '公告与活动中心', link: '/admin/campaigns' },
      { text: '在线客服与收件箱', link: '/admin/support' },
      { text: '卡密、邀请码与优惠码', link: '/admin/codes' },
      { text: '邀请返利与提取', link: '/admin/affiliates' },
      { text: '支付渠道与回调', link: '/admin/payments' },
      { text: '钱包、交易所与收银台', link: '/admin/crypto' },
      { text: '商务概览、套餐与退款', link: '/admin/orders' }
    ]
  },
  {
    text: '运维与安全',
    collapsed: true,
    items: [
      { text: '仪表盘、用量与成本', link: '/admin/usage' },
      { text: '账号巡检与额度', link: '/admin/inspection' },
      { text: '账号质量监控与 State 诊断', link: '/admin/quality' },
      { text: '渠道监控与通知', link: '/admin/monitor' },
      { text: '运维监控、日志与告警', link: '/admin/ops' },
      { text: '内容风控与入口拒绝', link: '/admin/risk' },
      { text: 'Prompt 审计与操作审计', link: '/admin/audit' },
      { text: '数据库、Redis 与结算队列', link: '/admin/capacity' },
      { text: '多机部署与滚动发布', link: '/admin/cluster' },
      { text: '备份、迁移与恢复', link: '/admin/maintenance' },
      { text: '网关故障排查', link: '/admin/troubleshooting' },
      { text: 'Admin API', link: '/admin/' },
      { text: '集成与二次开发', link: '/develop/' }
    ]
  }
]

const guides = [
  {
    text: '开始使用',
    items: [
      { text: '概览', link: '/guide/overview' },
      { text: '按功能查找', link: '/guide/directory' },
      { text: '注册、登录与账号保护', link: '/guide/account' },
      { text: '模型广场、渠道与状态', link: '/guide/models' },
      { text: '创建与管理密钥', link: '/guide/keys' },
      { text: '快速开始', link: '/guide/quickstart' },
      { text: '认证', link: '/guide/authentication' },
      { text: '流式响应', link: '/guide/streaming' },
      { text: '错误处理', link: '/guide/errors' }
    ]
  },
  {
    text: '用户控制台',
    collapsed: true,
    items: [
      { text: '仪表盘与使用记录', link: '/guide/usage' },
      { text: '充值、套餐与订单', link: '/guide/orders' },
      { text: '兑换、订阅与额度', link: '/guide/subscriptions' },
      { text: '媒体工坊', link: '/guide/studio' },
      { text: '批量生图与下载', link: '/guide/batch' },
      { text: '活动中心与邀请返利', link: '/guide/rewards' },
      { text: '公告与在线客服', link: '/guide/support' }
    ]
  },
  {
    text: '文本 API',
    collapsed: true,
    items: [
      { text: '端点总览', link: '/api/' },
      { text: 'Chat Completions', link: '/api/chat-completions' },
      { text: 'Responses', link: '/api/responses' },
      { text: 'Messages（Anthropic）', link: '/api/messages' },
      { text: 'Gemini 原生接口', link: '/api/gemini' },
      { text: 'Interactions 与上下文缓存', link: '/api/gemini-context' },
      { text: '搜索与检索', link: '/api/search' },
      { text: 'Embeddings', link: '/api/embeddings' },
      { text: '决策与分类', link: '/api/decisions' },
      { text: '模型列表', link: '/api/models' }
    ]
  },
  {
    text: '图片、视频与语音 API',
    collapsed: true,
    items: [
      { text: '图片生成与编辑', link: '/api/images' },
      { text: '异步图片任务', link: '/api/images-async' },
      { text: '批量图片', link: '/api/images-batch' },
      { text: '视频生成', link: '/api/videos' },
      { text: '方舟 Seedance 任务', link: '/api/ark' },
      { text: '视频理解与文件管理', link: '/api/video-input' },
      { text: 'Codex 实时语音', link: '/api/voice' }
    ]
  },
  {
    text: 'Key 与用量',
    collapsed: true,
    items: [
      { text: '用量、计费与分组查询', link: '/api/usage' },
      { text: '查询站点公告', link: '/api/announcements' }
    ]
  },
  {
    text: '客户端接入',
    collapsed: true,
    items: [
      { text: 'Claude Code', link: '/clients/claude-code' },
      { text: 'Codex CLI', link: '/clients/codex' },
      { text: 'Gemini CLI', link: '/clients/gemini-cli' },
      { text: '桌面客户端、IDE 与 OpenCode', link: '/clients/tools' },
      { text: '官方 SDK', link: '/clients/sdks' },
      { text: '管理 MCP', link: '/develop/mcp' }
    ]
  }
]

const developerSidebar = [
  {
    text: '应用集成',
    items: [
      { text: '选择接口与凭据', link: '/develop/' },
      { text: 'Admin API', link: '/admin/' },
      { text: 'OAuth2 对外授权', link: '/develop/oauth2' },
      { text: '管理 MCP', link: '/develop/mcp' },
      { text: '外部支付与余额入账', link: '/develop/payments' },
      { text: '自定义页面与权限验证', link: '/develop/embed' }
    ]
  },
  {
    text: '二次开发',
    items: [
      { text: '架构与请求链路', link: '/develop/architecture' },
      { text: '本地运行与测试', link: '/develop/local' },
      { text: '新增功能与数据迁移', link: '/develop/changes' },
      { text: '构建、发布与回退', link: '/develop/release' }
    ]
  }
]

export default defineConfig({
  lang: 'zh-CN',
  title: 'Sub2API 文档',
  description: 'Sub2API 中文文档，涵盖用户控制台、媒体创作、部署运维、厂商与渠道、计费运营、网关 API、客户端接入和二次开发。',
  base,
  cleanUrls: true,
  srcExclude: ['README.md'],
  lastUpdated: true,
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}logo.svg` }]],
  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'Sub2API 文档',
    nav: [
      { text: '使用指南', link: '/guide/overview', activeMatch: '^/guide/' },
      { text: '管理员手册', link: '/admin/start', activeMatch: '^/admin/' },
      { text: 'API 参考', link: '/api/', activeMatch: '^/api/' },
      { text: '客户端接入', link: '/clients/claude-code', activeMatch: '^/clients/' },
      { text: '集成与开发', link: '/develop/', activeMatch: '^/develop/' }
    ],
    sidebar: { '/admin/': adminSidebar, '/develop/': developerSidebar, '/': guides },
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: {
      pattern: `${repo}/edit/main/docs-site/:path`,
      text: '在 GitHub 上编辑此页'
    },
    search: {
      provider: 'local',
      options: {
        // Keep the tokenizer self-contained. VitePress also runs it in the browser.
        miniSearch: {
          options: {
            tokenize: (text: string) => {
              const words = text.split(/[\s\p{P}\p{S}]+/u).filter(Boolean)
              if (typeof Intl.Segmenter !== 'function' || !/\p{Script=Han}/u.test(text)) return words
              const segmenter = new Intl.Segmenter('zh-CN', { granularity: 'word' })
              return words.flatMap(word => /\p{Script=Han}/u.test(word)
                ? Array.from(segmenter.segment(word), part => part.segment)
                : [word])
            }
          },
          searchOptions: { combineWith: 'AND', boost: { title: 6, text: 1, titles: 2 } }
        },
        translations: {
          button: { buttonText: '搜索文档', buttonAriaLabel: '搜索文档' },
          modal: {
            noResultsText: '没有找到相关结果',
            resetButtonTitle: '清除查询',
            footer: { selectText: '选择', navigateText: '切换', closeText: '关闭' }
          }
        }
      }
    },
    outline: { level: [2, 3], label: '本页内容' },
    docFooter: { prev: '上一页', next: '下一页' },
    lastUpdated: { text: '最后更新' },
    skipToContentLabel: '跳至正文',
    darkModeSwitchLabel: '外观',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
    sidebarMenuLabel: '目录',
    returnToTopLabel: '返回顶部',
    footer: {
      message: '调用前请替换示例中的网关地址和密钥。',
      copyright: 'Sub2API'
    }
  }
})
