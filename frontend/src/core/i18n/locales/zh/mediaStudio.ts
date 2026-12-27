export default {
  mediaStudio: {
    title: '媒体工坊',
    description: '选择创作类型，输入描述，再按需要调整比例、清晰度和生成数量，或直接与模型对话。',
    tabs: {
      studio: '创作',
      gallery: '作品库'
    },
    modeItems: {
      image: {
        title: '图片生成',
        shortTitle: '图片',
        short: '提示词、参考图、比例和风格'
      },
      video: {
        title: '视频生成',
        shortTitle: '视频',
        short: '首帧、运动描述、时长和比例'
      },
      chat: {
        title: '模型对话',
        shortTitle: '对话',
        short: '上传、拖入或粘贴图片和文件，围绕内容连续提问'
      },
      disabled: '不可用'
    },
    starters: {
      image: {
        a: {
          title: '极简产品摄影',
          prompt: '一只磨砂青瓷茶杯置于晨光洒入的原木桌面上，极简北欧工作室灯光，浅景深微距摄影，高清质感'
        },
        b: {
          title: '赛博雨夜街景',
          prompt: '未来感赛博朋克雨夜东京小巷，青蓝色与霓虹琥珀倒映在湿润石板路上，电影级广角构图'
        },
        c: {
          title: '3D 玻璃拟态图标',
          prompt: '一组悬浮在柔和浅色背景上的半透明磨砂玻璃 3D 创意图标，青色渐变高光，C4D Octane 渲染风格'
        }
      },
      video: {
        a: {
          title: '山谷云海航拍',
          prompt: '无人机缓慢向前推进，清晨金色阳光穿透云海洒在青翠山脊上，云雾缓缓流动，电影感 24fps'
        },
        b: {
          title: '咖啡拉花微距',
          prompt: '特写镜头缓慢推进，热牛奶缓缓倒入浓缩咖啡形成精致郁金香拉花，温润自然光，慢动作丝滑质感'
        },
        c: {
          title: '霓虹雨滴延时',
          prompt: '透过城市高楼雨夜玻璃窗向外拍摄，晶莹雨滴滑落，背景城市车流与霓虹虚化光斑缓缓流动'
        }
      },
      chat: {
        a: {
          title: '提炼文档要点',
          prompt: '请概括附件的核心观点，列出关键数据和待确认的问题，并标明对应的文件名。'
        },
        b: {
          title: '图片内容解析',
          prompt: '请分析我附上的图片：概括画面主题、构图配色亮点，并给出 3 条可进一步优化的建议。'
        },
        c: {
          title: '快速代码评审',
          prompt: '请帮我总结编写高性能 Vue 3 列表组件时最容易踩的 5 个响应式与渲染性能坑，并给出简短示例。'
        }
      }
    },
    chat: {
      greeting: '你好，想聊点什么？',
      placeholder: '输入消息或附加文件，Enter 发送，Shift + Enter 换行',
      send: '发送消息',
      stop: '停止生成',
      thinking: '正在思考…',
      reasoningTitle: '思考过程',
      copy: '复制',
      copied: '已复制',
      regenerate: '重新生成',
      addFiles: '添加图片或文件',
      uploadHint: '支持图片、PDF、DOCX、XLS/XLSX、PPTX、文本和代码。最多 {count} 个，合计 {total} MB，单个 {size} MB（纯文本 1 MB），提取文字合计 10 万字以内。',
      reading: '读取中…',
      original: 'PDF 原件',
      textOnly: '仅发送文字',
      preview: '预览「{name}」的文字',
      previewText: '预览文字',
      previewHint: '将发送下方 {count} 个字符。图片和排版不会随文字发送。',
      removeFile: '移除文件「{name}」',
      pdfHint: 'PDF 将以原件发送，请选择支持 PDF 的模型。',
      multiTurn: '多轮上下文',
      multiTurnCount: '多轮 · {count} 轮',
      singleTurn: '单轮问答',
      includeHistory: '携带历史上下文',
      includeHistoryHint: '开启后会向所选模型发送最近的对话和附件，可能增加用量。',
      systemPrompt: '系统提示词（System Prompt）',
      systemPromptPlaceholder: '例如：你是一位资深视觉设计师，回答简洁专业…',
      temperature: '采样温度（Temperature）',
      maxTokens: '最大输出 Token',
      defaultValue: '默认',
      reasoningEffort: '推理强度',
      reasoningLevels: {
        default: '默认',
        low: '低 (low)',
        medium: '中 (medium)',
        high: '高 (high)',
        xhigh: '极高 (xhigh)',
        max: '最大 (max)'
      }
    },
    lightbox: {
      prev: '上一张',
      next: '下一张',
      zoomIn: '放大',
      zoomOut: '还原尺寸'
    },
    composer: {
      appImageBillingModel: '计费模型',
      appImagesHint: '所选模型名用于路由和计价，实际图像模型与尺寸由 ChatGPT 自动选择。',
      greeting: '你好，想创作什么？',
      placeholder: '描述你想生成的图片，按 Ctrl/⌘ + Enter 开始生成。',
      videoPlaceholder: '描述画面、镜头运动和氛围，按 Ctrl/⌘ + Enter 开始生成视频。',
      model: '模型',
      selectModel: '选择模型',
      searchModels: '搜索模型…',
      noMatchingModels: '没有匹配的模型',
      autoSwitchModeHint: '选择图片、视频或对话模型时将自动切换对应模式与分组',
      rateRange: '倍率 {range}',
      rateDetail: '倍率 {rate}',
      perImageSuffix: '/张',
      groupCount: '{count} 个分组',
      selectGroupForModel: '选择该模型使用的分组与倍率',
      modelLockedHint: '当前分组已由管理员锁定模型',
      modelLockedEmpty: '当前分组已锁定模型白名单，但暂无可用模型。',
      advancedParams: '高级参数',
      modelAttributes: '模型扩展参数',
      applyModel: '应用',
      resolution: '分辨率',
      quality: '质量',
      complexity: '复杂度',
      complexityLevels: { low: '低', medium: '中', high: '高' },
      count: '数量',
      duration: '时长',
      durationIncrease: '增加时长',
      durationDecrease: '减少时长',
      customWidth: '自定义宽度',
      customHeight: '自定义高度',
      aspectRatio: '比例',
      customAspectRatio: {
        option: '自定义比例',
        title: '添加自定义比例',
        width: '横向比例',
        height: '纵向比例',
        hint: '比例值需为正整数，长边与短边的比例不能超过 3:1。',
        invalid: '请输入符合比例约束的数值。',
        add: '添加'
      },
      selectGroup: '选择媒体分组',
      loadingGroups: '加载媒体分组…',
      loadingModels: '加载模型…',
      noGroups: '当前账号暂无可用的分组。',
      manualModelHint: '当前分组未返回当前类型的模型。',
      reload: '重试',
      shortHint: '默认开放当前账号可用的分组，选择模型即可创作或对话；历史记录仅保存在当前浏览器中。',
      unit: '张',
      countValue: '{count} 张',
      durationValue: '{count} 秒',
      send: '开始生成',
      imageEdit: {
        attachHint: '拖拽或粘贴参考图片，最多 9 张',
        attachCount: '已添加 {count}/{limit} 张',
        remove: '移除图片'
      },
      attachmentType: {
        image: '图片',
        video: '视频',
        audio: '音频',
        chat: '图片'
      },
      link: {
        kind: '参考素材类型',
        placeholder: '粘贴公网素材链接',
        add: '添加链接',
        remove: '移除参考素材',
        hint: '请使用可公开访问的文件直链。链接会随提示词发送给供应商。',
        wrongFormat: '链接中的文件格式与所选素材类型或模型限制不符。',
        minimum: '至少 {count}',
        total: '合计最多 {count} 个',
        inlineTotal: '文件合计 ≤ {size} MiB',
        promptCounter: '提示词 {used}/{limit}',
        required: '请至少添加 {count} 个{kind}素材。',
        conflict: '必需的素材超出当前模型限制，请切换模型或联系管理员。',
        visualRequired: '参考音频需搭配参考图片或视频。',
        invalidResolution: '此型号要求的分辨率暂不支持，请选择其他型号。',
        hosting: '推荐图床 · file.sang.pub',
        hostingHint: '仅上传可公开的图片或视频，再将文件直链粘贴到上方。',
        invalid: '请使用不含账号密码的公网 HTTP 或 HTTPS 链接。',
        duplicate: '已添加该链接。',
        minImages: '该模型至少需要 {count} 张参考图片。',
        incompatible: '已有素材不符合当前模型的来源、类型、大小或数量限制，请移除不兼容的素材。',
        invalidDuration: '模型时长与分组限制不兼容，请切换模型。',
        promptTooLong: '当前模型的提示词最多 {limit} 个字符。'
      },
      upload: {
        addHint: '添加参考素材（图片 / 视频 / 音频）',
        arkHint: '添加图片或 WAV、MP3 音频。参考视频请通过 API 传入 HTTPS 地址。',
        dropHint: '拖入参考素材（单个 20 MB，合计 32 MB）',
        disabled: '当前模型不允许上传文件',
        noTypes: '当前模型未开放任何可上传的文件类型',
        storageUnavailable: '浏览器暂时无法准备参考素材',
        retry: '重试上传',
        rejections: {
          type: '「{name}」的文件类型不被当前模型支持',
          size: '「{name}」超过单文件大小上限（{limit} MB）',
          count: '「{name}」超出数量上限（最多 {limit} 个）',
          total: '「{name}」导致总大小超过上限（{limit} MB）',
          empty: '「{name}」没有可读取的内容。扫描件或纯图片文档请转为 PDF。',
          unreadable: '无法读取「{name}」。请检查格式和加密状态，文本可另存为 UTF-8。',
          characters: '添加「{name}」后文本超过 {limit} 个字符，请拆分文件。',
          complex: '「{name}」解压后过大或内容过多，请拆分后重试。',
          missing: '本机找不到「{name}」，请重新添加文件后发送。',
          history: '历史附件「{name}」已失效或超过上下文限制，本轮未携带。'
        }
      },
      estimate: {
        imagePriceMissing: '该模型和当前尺寸尚未配置图片价格，请联系管理员在分组或渠道的模型定价中配置后再生成。',
        videoPriceMissing: '该模型和当前分辨率尚未配置视频价格，请联系管理员在分组或渠道的模型定价中配置后再生成。',
        reservation: '预计预留 {amount}',
        loading: '正在预估消耗…',
        value: '预估 {amount}',
        failed: '预估不可用：{message}'
      }
    },
    session: {
      localHint: '会话和图片结果保存在当前浏览器中',
      new: '新建对话',
      sessions: '历史对话',
      sessionsEmpty: '还没有历史对话',
      untitled: '新对话',
      deleteConversation: '删除对话',
      deleteConfirm: '确定要删除这个对话吗？',
      messageCount: '{count} 条消息',
      clear: '清空',
      select: '选择',
      selectAll: '全选',
      deselectAll: '取消全选',
      deleteSelected: '删除所选',
      cancelSelect: '取消选择',
      selectMessage: '选择消息',
      selectedCount: '已选择 {count} 条',
      backToBottom: '回到底部',
      reuseParams: '复用提示词与参数',
      you: '你',
      studio: '媒体工坊',
      failed: '生成失败',
      retry: '重试',
      enlargeImage: '放大图片',
      elapsed: '耗时 {time}',
      cost: '扣费 {amount}',
      costHeld: '预冻结 {amount}',
      editImage: '基于此图继续修改',
      noImageResult: '任务已完成，但没有返回可预览图片。',
      resumePolling: '继续查询',
      loadingVideo: '视频已生成，正在加载预览…',
      previewUnavailable: '视频已生成，暂时无法预览。重新取片不会重复生成或扣费。',
      reloadVideo: '重新取片',
      openVideo: '打开供应商原片',
      noVideoResult: '任务已完成，但没有返回可预览视频。'
    },
    jobs: {
      title: '生成任务',
      activeCount: '{count} 个进行中',
      toggle: '展开或收起任务列表',
      status: {
        queued: '排队中',
        processing: '生成中',
        completed: '已完成',
        failed: '已失败'
      },
      elapsed: '已耗时 {time}',
      cost: '扣费 {amount}',
      costHeld: '预冻结 {amount}',
      retry: '重试',
      focus: '定位',
      dismiss: '删除',
      errorCodes: {
        insufficient_quota: '额度不足，请充值后再试',
        unauthorized: '当前会话无权访问该模型',
        rate_limited: '请求过于频繁，请稍后重试',
        content_policy: '提示词或素材未通过内容审核',
        timeout: '上游生成超时，请重试',
        upstream: '上游服务异常，请稍后重试',
        network: '网络连接中断，请检查网络后重试',
        unknown: '生成失败，请重试'
      }
    },
    gallery: {
      title: '作品库',
      subtitle: '仅缓存在当前浏览器的本账号下，最多保留 100 个作品、512 MB；外部链接有效期取决于上游。',
      loading: '正在读取作品…',
      empty: '还没有作品，生成完成后会自动出现在这里。',
      emptyFiltered: '没有符合当前筛选条件的作品。',
      untitled: '未命名作品',
      mediaMissing: '素材已不可用',
      removeConfirm: '确定要删除这件作品吗？',
      clearConfirm: '确定要清空作品库吗？此操作不可撤销。',
      storageUnavailable: '当前浏览器不支持本地存储，作品库暂不可用。',
      clear: '清空作品库',
      filters: {
        all: '全部',
        image: '图片',
        video: '视频',
        favoriteOnly: '只看收藏',
        search: '搜索提示词或模型',
        count: '{count} 件作品'
      },
      actions: {
        edit: '继续编辑',
        download: '下载',
        favorite: '收藏',
        unfavorite: '取消收藏',
        remove: '删除'
      }
    },
  }
}
