import { defineConfig, loadEnv, Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import checker from 'vite-plugin-checker'
import { resolve } from 'path'
import { createHash } from 'node:crypto'
import { readFile, writeFile } from 'node:fs/promises'

// Hash the final bytes on disk. Both the Go binary and Pages publisher use
// SHA-256 of this exact file as the namespace for a single immutable build.
function frontendAssetManifest(): Plugin {
  return {
    name: 'frontend-asset-manifest',
    apply: 'build',
    enforce: 'post',
    async writeBundle(options, bundle) {
      if (!options.dir) throw new Error('Frontend assets require an output directory')
      const files: Record<string, string> = {}
      for (const name of Object.keys(bundle).filter(name => name.startsWith('assets/')).sort()) {
        if (!/^assets\/[\w.-]+-[\w-]{8}\.(?:js|css|woff2?|png|jpe?g|gif|webp|avif|svg|ico|wasm)$/.test(name)) {
          throw new Error(`Unexpected asset filename: ${name}`)
        }
        const bytes = await readFile(resolve(options.dir, name))
        files[name] = 'sha384-' + createHash('sha384').update(bytes).digest('base64')
      }
      await writeFile(resolve(options.dir, 'frontend-assets.json'), JSON.stringify(files))
    },
  }
}

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  })[character] || character)
}

function isSafeImageUrl(value: string): boolean {
  const trimmed = value.trim()
  if ((trimmed.startsWith('/') && !trimmed.startsWith('//')) || /^data:image\//i.test(trimmed)) {
    return true
  }
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

function injectBranding(html: string, config: { site_name?: string; site_logo?: string }): string {
  let brandedHtml = html
  const siteName = config.site_name?.trim()
  if (siteName) {
    brandedHtml = brandedHtml.replace(
      /<title>[^<]*<\/title>/i,
      `<title>${escapeHtml(siteName)} - AI API Gateway</title>`,
    )
  }

  const siteLogo = config.site_logo?.trim()
  if (siteLogo && isSafeImageUrl(siteLogo)) {
    const escapedLogo = escapeHtml(siteLogo)
    brandedHtml = brandedHtml.replace(
      /<link\s+rel=["']icon["'][^>]*>/i,
      `<link rel="icon" href="${escapedLogo}" />`,
    )
    brandedHtml = brandedHtml.replace(
      /<link\s+id=["']app-logo-preload["'][^>]*>/i,
      `<link id="app-logo-preload" rel="preload" as="image" href="${escapedLogo}" fetchpriority="high" />`,
    )
  }
  return brandedHtml
}

/**
 * Vite 插件：开发模式下注入公开配置到 index.html
 * 与生产模式的后端注入行为保持一致，消除闪烁
 */
function injectPublicSettings(backendUrl: string): Plugin {
  return {
    name: 'inject-public-settings',
    apply: 'serve',
    transformIndexHtml: {
      order: 'pre',
      async handler(html) {
        try {
          const response = await fetch(`${backendUrl}/api/v1/settings/public`, {
            signal: AbortSignal.timeout(2000)
          })
          if (response.ok) {
            const data = await response.json()
            if (data.code === 0 && data.data) {
              const script = `<script>window.__APP_CONFIG__=${JSON.stringify(data.data)};</script>`
              return injectBranding(html, data.data).replace('</head>', `${script}\n</head>`)
            }
          }
        } catch (e) {
          console.warn('[vite] 无法获取公开配置，将回退到 API 调用:', (e as Error).message)
        }
        return html
      }
    }
  }
}

export default defineConfig(({ mode }) => {
  // 加载环境变量
  const env = loadEnv(mode, process.cwd(), '')
  const backendUrl = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8080'
  const devPort = Number(env.VITE_DEV_PORT || 3000)

  return {
    plugins: [
      vue(),
      checker({
        vueTsc: true,
        enableBuild: false
      }),
      injectPublicSettings(backendUrl),
      frontendAssetManifest()
    ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      // 使用 vue-i18n 运行时版本，避免 CSP unsafe-eval 问题；
      // v10 起 JIT 编译恒开启，消息编译为 AST 对象，无需额外构建开关
      'vue-i18n': 'vue-i18n/dist/vue-i18n.runtime.esm-bundler.js'
    }
  },
  // Keep Vue Router and public/ rooted at the application origin. A chunk's
  // own imports, CSS and modulepreloads must follow the selected entry URL.
  experimental: {
    renderBuiltUrl(_file, { hostType, type }) {
      if (type === 'asset' && hostType !== 'html') return { relative: true }
    }
  },
  build: {
    modulePreload: {
      resolveDependencies(_file, deps, { hostType }) {
        // A nested import can point back to the running entry. Preloading
        // that entry again duplicates its transfer on WebKit.
        return hostType === 'js'
          ? deps.filter(dep => !/^assets\/s2a-app-[\w-]{8}\.js$/.test(dep))
          : deps
      }
    },
    outDir: '../backend/internal/transport/webassets/dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        entryFileNames: 'assets/s2a-app-[hash].js',
        /**
         * 手动分包配置
         * 分离第三方库并按功能合并应用代码，避免循环依赖
         */
        manualChunks(id: string) {
          if (id.includes('node_modules')) {
            // Vue 核心库
            if (
              id.includes('/vue/') ||
              id.includes('/vue-router/') ||
              id.includes('/pinia/') ||
              id.includes('/@vue/')
            ) {
              return 'vendor-vue'
            }

            // VueUse 被多个页面静态引用；保持为独立公共 chunk。
            if (id.includes('/@vueuse/')) {
              return 'vendor-vueuse'
            }

            // 文档解压和表格读写按需加载，不随页面预加载。
            if (id.includes('/fflate/')) {
              return 'vendor-fflate'
            }

            if (id.includes('/xlsx/')) {
              return 'vendor-xlsx'
            }

            // 图表库
            if (id.includes('/chart.js/') || id.includes('/vue-chartjs/')) {
              return 'vendor-chart'
            }

            // 国际化
            if (id.includes('/vue-i18n/') || id.includes('/@intlify/')) {
              return 'vendor-i18n'
            }

            // 全局 HTTP 客户端保持轻量，不能与低频工具库绑定进首屏。
            if (id.includes('/axios/')) {
              return 'vendor-http'
            }

            if (id.includes('/marked/') || id.includes('/dompurify/')) {
              return 'vendor-markdown'
            }

            if (id.includes('/qrcode/') || id.includes('/dijkstrajs/')) {
              return 'vendor-qrcode'
            }

            if (id.includes('/@tanstack/vue-virtual/')) {
              return 'vendor-table'
            }

            if (id.includes('/driver.js/')) {
              return 'vendor-onboarding'
            }

            if (id.includes('/@airwallex/components-sdk/')) {
              return 'vendor-airwallex'
            }

            if (id.includes('/vue-draggable-plus/')) {
              return 'vendor-dragdrop'
            }

            if (id.includes('/file-saver/')) {
              return 'vendor-export'
            }

            // HTTP IP-and-port auth fallback only; secure origins use Web Crypto.
            if (id.includes('/node-forge/')) {
              return 'vendor-credential-crypto'
            }

            // cap-widget starts a WASM download on import. Keep it behind
            // the verification widget's explicit, on-demand import.
            if (id.includes('/cap-widget/')) {
              return 'vendor-cap-widget'
            }

            // Stripe 仅在支付流程中按需加载，避免进入首页公共依赖。
            if (id.includes('/@stripe/stripe-js/')) {
              return 'vendor-stripe'
            }

            // 其他小型第三方库合并
            return 'vendor-misc'
          }

          // 应用代码：按入口点自动分包，不手动干预
          // 这样可以避免循环依赖，同时保持合理的 chunk 数量
        }
      }
    }
  },
    server: {
      host: '0.0.0.0',
      port: devPort,
      proxy: {
        '/api': {
          target: backendUrl,
          changeOrigin: true,
          ws: true
        },
        '/v1': {
          target: backendUrl,
          changeOrigin: true,
          ws: true
        },
        '/setup': {
          target: backendUrl,
          changeOrigin: true,
          ws: true
        }
      }
    }
  }
})
