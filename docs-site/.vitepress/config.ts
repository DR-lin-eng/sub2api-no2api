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
      { text: '管理员入门', link: '/admin/start' },
      { text: 'Docker 部署与升级', link: '/admin/deploy' },
      { text: '站点、注册与邮件', link: '/admin/settings' }
    ]
  },
  {
    text: '配置网关',
    items: [
      { text: '分组与访问范围', link: '/admin/groups' },
      { text: '上游账号与模型同步', link: '/admin/accounts' },
      { text: '渠道配置与模型映射', link: '/admin/channels' },
      { text: '价格、倍率与对账', link: '/admin/billing' },
      { text: '组合分组与路由', link: '/admin/composite' }
    ]
  },
  {
    text: '厂商接入',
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
    items: [
      { text: '用户、订阅与员工权限', link: '/admin/access' },
      { text: '支付渠道与订单', link: '/admin/payments' },
      { text: '渠道监控与通知', link: '/admin/monitor' },
      { text: '备份、迁移与恢复', link: '/admin/maintenance' },
      { text: '网关故障排查', link: '/admin/troubleshooting' },
      { text: 'Admin API', link: '/admin/' }
    ]
  }
]

const guides = [
  {
    text: '开始使用',
    items: [
      { text: '概览', link: '/guide/overview' },
      { text: '创建与管理密钥', link: '/guide/keys' },
      { text: '快速开始', link: '/guide/quickstart' },
      { text: '认证', link: '/guide/authentication' },
      { text: '流式响应', link: '/guide/streaming' },
      { text: '错误处理', link: '/guide/errors' }
    ]
  },
  {
    text: '文本 API',
    items: [
      { text: '端点总览', link: '/api/' },
      { text: 'Chat Completions', link: '/api/chat-completions' },
      { text: 'Responses', link: '/api/responses' },
      { text: 'Messages（Anthropic）', link: '/api/messages' },
      { text: 'Gemini 原生接口', link: '/api/gemini' },
      { text: 'Embeddings', link: '/api/embeddings' },
      { text: '决策与分类', link: '/api/decisions' },
      { text: '模型列表', link: '/api/models' }
    ]
  },
  {
    text: '图片与视频 API',
    items: [
      { text: '图片生成与编辑', link: '/api/images' },
      { text: '异步图片任务', link: '/api/images-async' },
      { text: '批量图片', link: '/api/images-batch' },
      { text: '视频生成', link: '/api/videos' }
    ]
  },
  {
    text: 'Key 与用量',
    items: [{ text: '用量、计费与分组查询', link: '/api/usage' }]
  },
  {
    text: '客户端接入',
    items: [
      { text: 'Claude Code', link: '/clients/claude-code' },
      { text: 'Codex CLI', link: '/clients/codex' },
      { text: 'Gemini CLI', link: '/clients/gemini-cli' },
      { text: '桌面客户端、IDE 与 OpenCode', link: '/clients/tools' },
      { text: '官方 SDK', link: '/clients/sdks' }
    ]
  }
]

export default defineConfig({
  lang: 'zh-CN',
  title: 'Sub2API 文档',
  description: 'Sub2API 中文文档，涵盖站点部署、上游账号、渠道定价、分组路由、日常运维、网关 API 与客户端接入。',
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
      { text: '客户端接入', link: '/clients/claude-code', activeMatch: '^/clients/' }
    ],
    sidebar: { '/admin/': adminSidebar, '/': guides },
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
    darkModeSwitchLabel: '外观',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
    sidebarMenuLabel: '目录',
    returnToTopLabel: '返回顶部',
    footer: {
      message: '示例使用占位凭据。请在自己的站点中完成配置。',
      copyright: 'Sub2API'
    }
  }
})
