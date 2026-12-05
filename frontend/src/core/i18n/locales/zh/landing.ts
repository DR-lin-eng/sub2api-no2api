export default {
  batchImageGuide: {
    title: '图片批量生成',
    description: '一次提交多条提示词，任务完成后可统一下载图片结果'
  },
  // Home Page
  home: {
    viewOnGithub: '在 GitHub 上查看',
    viewDocs: '查看文档',
    docs: '文档',
    switchToLight: '切换到浅色模式',
    switchToDark: '切换到深色模式',
    dashboard: '控制台',
    login: '登录',
    getStarted: '立即开始',
    goToDashboard: '进入控制台',
    customContentFrameTitle: '自定义首页内容',
    // 新增：面向用户的价值主张
    heroSubtitle: '一个密钥，畅用多个 AI 模型',
    heroDescription: '无需管理多个订阅账号，一站式接入 Claude、GPT、Gemini 等主流 AI 服务',
    tags: {
      subscriptionToApi: '订阅转 API',
      stickySession: '会话保持',
      realtimeBilling: '按量计费'
    },
    // 用户痛点区块
    painPoints: {
      title: '你是否也遇到这些问题？',
      items: {
        expensive: {
          title: '订阅费用高',
          desc: '每个 AI 服务都要单独订阅，每月支出越来越多'
        },
        complex: {
          title: '多账号难管理',
          desc: '不同平台的账号、密钥分散各处，管理起来很麻烦'
        },
        unstable: {
          title: '服务不稳定',
          desc: '单一账号容易触发限制，影响正常使用'
        },
        noControl: {
          title: '用量无法控制',
          desc: '不知道钱花在哪了，也无法限制团队成员的使用'
        }
      }
    },
    // 解决方案区块
    solutions: {
      title: '我们帮你解决',
      subtitle: '简单三步，开始省心使用 AI'
    },
    features: {
      unifiedGateway: '一键接入',
      unifiedGatewayDesc: '获取一个 API 密钥，即可调用所有已接入的 AI 模型，无需分别申请。',
      multiAccount: '稳定可靠',
      multiAccountDesc: '智能调度多个上游账号，自动切换和负载均衡，告别频繁报错。',
      balanceQuota: '用多少付多少',
      balanceQuotaDesc: '按实际使用量计费，支持设置配额上限，团队用量一目了然。'
    },
    // 优势对比
    comparison: {
      title: '为什么选择我们？',
      headers: {
        feature: '对比项',
        official: '官方订阅',
        us: '本平台'
      },
      items: {
        pricing: {
          feature: '付费方式',
          official: '固定月费，用不完也付',
          us: '按量付费，用多少付多少'
        },
        models: {
          feature: '模型选择',
          official: '单一服务商',
          us: '多模型随意切换'
        },
        management: {
          feature: '账号管理',
          official: '每个服务单独管理',
          us: '统一密钥，一站管理'
        },
        stability: {
          feature: '服务稳定性',
          official: '单账号易触发限制',
          us: '多账号池，自动切换'
        },
        control: {
          feature: '用量控制',
          official: '无法限制',
          us: '可设配额、查明细'
        }
      }
    },
    providers: {
      title: '已支持的 AI 模型',
      description: '一个 API，多种选择',
      supported: '已支持',
      soon: '即将推出',
      claude: 'Claude',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      more: '更多'
    },
    // CTA 区块
    cta: {
      title: '准备好开始了吗？',
      description: '注册即可获得免费试用额度，体验一站式 AI 服务',
      button: '免费注册'
    },
    footer: {
      allRightsReserved: '保留所有权利。'
    },
    landing: {
      promoBadge: '开箱即用',
      promoText: '无需海外卡，按量付费余额永久有效 · 支持微信 / 支付宝便捷自助充值',
      promoTextNoPayment: '一个密钥统一调度全系顶尖 AI 模型 · 多号池容灾高可用',
      promoCtaRegister: '立即注册',
      promoCtaLogin: '立即登录',
      closeBanner: '关闭公告',
      nav: {
        models: '模型与价格',
        quickstart: '快速接入',
        comparison: '优势对比',
        status: '服务状态',
        statusOnline: '服务状态（实时正常）',
        keyUsage: '额度查询',
        keyUsageNoLogin: '免登录额度查询',
        registerFree: '免费注册',
        loginPrompt: '已有账号？去登录',
        openMenu: '打开菜单',
      },
      hero: {
        statusNormal: '全链路运行正常 · 实时状态监控',
        viewMonitor: '查看监控',
        titlePrefix: '一个 Key 畅用',
        titleHighlight: '全系顶尖 AI',
        description: '稳定直连 Claude、GPT、Gemini 与生图/视频 API。多号池自动容灾不限流，支持 Claude Code / Codex / Cursor 无缝接入，按量付费余额永久有效。',
        primaryCtaRegister: '免费注册立即使用',
        primaryCtaLogin: '立即登录开始使用',
        secondaryCtaModels: '查看模型与价格',
        frictionPayment: '微信 / 支付宝便捷充值',
        frictionPayAsYouGo: '按量付费，用多少付多少',
        frictionOAuth: '支持快捷一键登录',
        frictionFastSignup: '10 秒极速开启控制台',
        frictionNeverExpire: '余额永久不过期',
      },
      codePreview: {
        tabs: {
          claude: 'Claude Code',
          codex: 'Codex CLI',
          python: 'Python SDK',
          image: '生图 API',
        },
        copy: '复制',
        copied: '已复制',
        footnotes: {
          claude: '只需配置 2 行环境变量，Claude Code 直接满血运行',
          codex: '兼容 Codex CLI 与 Responses API，长上下文不断连',
          python: '100% 兼容官方 OpenAI SDK，零代码重构成本',
          image: '同一把 Key 直接调用生图/视频 API，或使用网页工作台',
        },
        statusReady: '多号池自动容灾 · 200 OK',
      },
      ecosystem: {
        label: '即插即用 · 全面兼容主流 AI 客户端',
        mediaStudio: '内置网页媒体工作台',
      },
      models: {
        eyebrow: '透明计费 · 模型广场',
        title: '热门模型实时可用，按量扣费更划算',
        subtitle: '无固定月费绑架，用多少扣多少，支持按模型独立查看实时费率与延迟。',
        tryNow: '去调用',
        viewAllPlaza: '前往模型广场查看全部模型与实时倍率',
        viewAllStart: '注册登录开启全部模型与实时费率',
        filters: {
          all: '全部热门',
          coding: '编程主力',
          media: '生图与视频',
          fast: '高性价比',
        },
        items: {
          claude: {
            name: 'Claude Sonnet / Opus',
            provider: 'Anthropic',
            badge: '编程首选',
            price: '按量计费 · 低倍率优惠',
            desc: 'Claude Code 深度兼容，支持超长上下文与 Prompt 缓存，代码生成质量顶尖。',
          },
          gpt: {
            name: 'GPT / Codex 系列',
            provider: 'OpenAI',
            badge: '全能主力',
            price: '按量计费 · 多号池高并发',
            desc: '支持 Codex CLI 与 Responses 协议，复杂逻辑推理与日常问答一步到位。',
          },
          gemini: {
            name: 'Gemini Pro / Flash',
            provider: 'Google',
            badge: '超大上下文',
            price: '超低费率 · 极速响应',
            desc: '百万级长文本解析与多模态理解，论文阅读、长代码库分析性价比极高。',
          },
          image: {
            name: 'ChatGPT Images / 生图',
            provider: '多模态生图',
            badge: '爆款生图',
            price: '按张透明扣费 · 保活稳定',
            desc: '支持文生图、图像编辑与批量生图任务，也可直接在站内媒体工作台操作。',
          },
          video: {
            name: 'Grok / 视频生成通道',
            provider: '多模态视频',
            badge: '视频成片',
            price: '异步任务 · 成品直下',
            desc: '统一网关 Key 提交视频生成任务并查询进度，无需单独购买海外视频会员。',
          },
          fast: {
            name: '高性价比极速模型',
            provider: '多平台聚合',
            badge: '极速省钱',
            price: '极低单价 / 万 Token',
            desc: '适合翻译、摘要、日常高频对话与自动化脚本，成本可控不心疼。',
          },
        },
      },
      advantages: {
        eyebrow: '核心优势',
        title: '为什么开发者与重度用户都选这里？',
        items: {
          coding: {
            title: '编程工具深度适配',
            desc: '针对 Claude Code、Codex 与 Cursor 专门优化流式传输与会话保持，上下文更稳不断连。',
          },
          multimodal: {
            title: '生图与视频多模态',
            desc: '不仅支持文本对话，还内置生图/视频 API 与网页媒体工作台，不写代码也能批量出图。',
          },
          failover: {
            title: '多号池动态容灾',
            desc: '后台智能负载均衡，单账号限流自动毫秒级切换，彻底告别官方单号 429 报错。',
          },
          billing: {
            title: '透明计费精细配额',
            desc: '精确到每次请求的 Token 与费用明细，支持为子 Key 设定独立限额、并发与 IP 白名单。',
          },
        },
      },
      steps: {
        title: '简单三步，1 分钟开始使用',
        subtitle: '无论你是重度开发者还是普通 AI 用户，都能零门槛上手',
        step1: {
          title: '10 秒快速登录/注册',
          desc: '支持邮箱或平台快捷登录，零繁琐配置，进入即开专属控制台。',
        },
        step2: {
          title: '创建专属 API Key',
          desc: '在控制台一键生成密钥，按需分配分组路由、总额度与周期限流规则。',
        },
        step3: {
          title: '填入工具即刻畅用',
          desc: '将接口地址和 Key 填入 Claude Code、Cursor、Cherry Studio，或直接在网页生图。',
        },
      },
      comparison: {
        eyebrow: '算一笔明白账',
        title: '官方多平台订阅 vs 本平台',
        subtitle: '不用同时开 Claude Pro + ChatGPT Plus + Gemini，省下重复月费支出',
        recommended: '本平台（推荐）',
        headers: {
          dimension: '对比维度',
          official: '官方单独订阅',
          platform: '本平台（推荐）',
        },
        rows: {
          pricing: {
            dimension: '付费方式',
            official: '固定月费绑定，需海外卡，用不完作废',
            platform: '按量付费，用多少付多少，余额永久有效',
          },
          models: {
            dimension: '模型覆盖',
            official: '单一服务商，换模型需另开会员',
            platform: 'Claude / GPT / Gemini / 生图一键切换',
          },
          stability: {
            dimension: '账号与风控',
            official: '单账号易触发地区限制、封号或 429 限流',
            platform: '多账号池自动切换，粘性会话稳定不断连',
          },
          control: {
            dimension: '用量控制',
            official: '无法拆分团队配额，无明细账单',
            platform: '支持独立 Key 限额、实时账单与免登录查余额',
          },
        },
      },
      closing: {
        title: '准备好开始省心使用 AI 了吗？',
        description: '立即开始体验按量透明扣费与高稳多号池调度，10 秒拿到属于你的全能 API Key。',
        primaryRegister: '免费注册开始使用',
        primaryLogin: '登录进入控制台',
        secondaryKeyUsage: '已有 Key？免登录查余额',
      },
      footer: {
        description: '稳定、透明的一站式 AI 模型 API 聚合服务，为个人开发者与团队提供高可用多模型调用、媒体生成与精细化配额管理。',
        quickLinks: '快速入口',
        supportLegal: '支持与合规',
        modelsPricing: '模型广场与费率',
        publicStatus: '公开服务状态监控',
        keyUsage: 'API Key 额度查询',
        supportCenter: '在线客服 / 支持中心',
        docs: '使用文档',
        contact: '联系我们',
      },
      seo: {
        title: '一站式 Claude / GPT / Gemini AI API 网关',
        description: '企业级 AI API 网关平台，一站式兼容 Claude、GPT、Gemini 与 OpenAI / Anthropic 协议，提供高可用多节点调度、透明按量计费与实时状态监控。',
      },
    }
  },

  // Key Usage Query Page
  keyUsage: {
    title: 'API Key 用量查询',
    subtitle: '输入您的 API Key 以查看实时消费金额与使用状态',
    placeholder: 'sk-ant-mirror-xxxxxxxxxxxx',
    query: '查询',
    querying: '查询中...',
    privacyNote: '您的 Key 仅在浏览器本地处理，不会被存储',
    dateRange: '统计范围:',
    dateRangeToday: '今日',
    dateRange7d: '7 天',
    dateRange30d: '30 天',
    dateRange90d: '90 天',
    dateRangeCustom: '自定义',
    apply: '应用',
    used: '已使用',
    detailInfo: '详细信息',
    tokenStats: 'Token 统计',
    dailyDetail: '按日明细',
    modelStats: '模型用量统计',
    // Table headers
    date: '日期',
    model: '模型',
    requests: '请求数',
    inputTokens: '输入 Tokens',
    outputTokens: '输出 Tokens',
    cacheCreationTokens: '缓存创建',
    cacheReadTokens: '缓存读取',
    cacheWriteTokens: '缓存写入',
    totalTokens: '总 Tokens',
    cost: '费用',
    // Status
    quotaMode: 'Key 限额模式',
    walletBalance: '钱包余额',
    // Ring card titles
    totalQuota: '总额度',
    limit5h: '5 小时限额',
    limitDaily: '日限额',
    limit7d: '7 天限额',
    limitWeekly: '周限额',
    limitMonthly: '月限额',
    // Detail rows
    remainingQuota: '剩余额度',
    expiresAt: '过期时间',
    todayExpires: '(今日到期)',
    daysLeft: '({days} 天)',
    usedQuota: '已用额度',
    resetNow: '即将重置',
    subscriptionType: '订阅类型',
    subscriptionExpires: '订阅到期',
    // Usage stat cells
    todayRequests: '今日请求',
    todayInputTokens: '今日输入',
    todayOutputTokens: '今日输出',
    todayTokens: '今日 Tokens',
    todayCacheCreation: '今日缓存创建',
    todayCacheRead: '今日缓存读取',
    todayCost: '今日费用',
    rpmTpm: 'RPM / TPM',
    totalRequests: '累计请求',
    totalInputTokens: '累计输入',
    totalOutputTokens: '累计输出',
    totalTokensLabel: '累计 Tokens',
    totalCacheCreation: '累计缓存创建',
    totalCacheRead: '累计缓存读取',
    totalCost: '累计费用',
    avgDuration: '平均耗时',
    // Messages
    enterApiKey: '请输入 API Key',
    querySuccess: '查询成功',
    queryFailed: '查询失败',
    queryFailedRetry: '查询失败，请稍后重试',
    noDailyUsage: '暂无按日用量数据',
  },

  // Setup Wizard
  setup: {
    title: 'Sub2API 安装向导',
    description: '配置您的 Sub2API 实例',
    database: {
      title: '数据库配置',
      description: '连接到您的 PostgreSQL 数据库',
      host: '主机',
      port: '端口',
      username: '用户名',
      password: '密码',
      databaseName: '数据库名称',
      sslMode: 'SSL 模式',
      passwordPlaceholder: '密码',
      ssl: {
        disable: '禁用',
        require: '要求',
        verifyCa: '验证 CA',
        verifyFull: '完全验证'
      }
    },
    redis: {
      title: 'Redis 配置',
      description: '连接到您的 Redis 服务器',
      host: '主机',
      port: '端口',
      username: '用户名（可选）',
      password: '密码（可选）',
      database: '数据库',
      usernamePlaceholder: '默认用户留空',
      passwordPlaceholder: '密码',
      enableTls: '启用 TLS',
      enableTlsHint: '连接 Redis 时使用 TLS（公共 CA 证书）'
    },
    admin: {
      title: '管理员账户',
      description: '创建您的管理员账户',
      email: '邮箱',
      password: '密码',
      confirmPassword: '确认密码',
      passwordPlaceholder: '8–72 字节（UTF-8）',
      confirmPasswordPlaceholder: '确认密码',
      passwordMismatch: '密码不匹配'
    },
    ready: {
      title: '准备安装',
      description: '检查您的配置并完成安装',
      database: '数据库',
      redis: 'Redis',
      adminEmail: '管理员邮箱'
    },
    status: {
      testing: '测试中...',
      success: '连接成功',
      testConnection: '测试连接',
      installing: '安装中...',
      completeInstallation: '完成安装',
      completed: '安装完成！',
      redirecting: '正在跳转到登录页面...',
      restarting: '服务正在重启，请稍候...',
      timeout: '服务重启时间超出预期，请手动刷新页面。'
    }
  },

  // Common
}
