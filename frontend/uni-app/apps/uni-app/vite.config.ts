import { dirname, resolve } from 'node:path'
import { cpSync, existsSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import {
  createKratosUniPlugin,
  defineConfig,
  loadEnv,
  viteMessage,
  type ConfigEnv,
  type UserConfig,
} from '@liujitcn/kratos-uni-app-core/vite'
const appRoot = dirname(fileURLToPath(import.meta.url))
const workspaceRoot = resolve(appRoot, '../..')
const coreRoot = resolve(appRoot, 'node_modules/@liujitcn/kratos-uni-app-core')
const systemRoot = resolve(appRoot, 'node_modules/@liujitcn/kratos-uni-app-system')

function resolveHttpsOptions(env: Record<string, string>, root: string) {
  if (env.VITE_APP_HTTPS !== 'true') return undefined
  const keyPath = resolve(root, env.VITE_APP_HTTPS_KEY || '../../certs/dev-key.pem')
  const certPath = resolve(root, env.VITE_APP_HTTPS_CERT || '../../certs/dev-cert.pem')
  if (!existsSync(keyPath) || !existsSync(certPath)) {
    throw new Error(viteMessage('https_certificate_missing', { keyPath, certPath }))
  }
  return { key: readFileSync(keyPath), cert: readFileSync(certPath) }
}

function resolveEnv(mode: string) {
  const modeEnv = loadEnv(mode, workspaceRoot, '')
  if (mode === 'development-h5') return { ...loadEnv('development', workspaceRoot, ''), ...modeEnv }
  if (mode === 'production-h5') return { ...loadEnv('production', workspaceRoot, ''), ...modeEnv }
  return modeEnv
}

export default defineConfig(({ mode }: ConfigEnv): UserConfig => {
  const env = resolveEnv(mode)
  const devEnv = mode === 'development-h5' ? loadEnv('development', workspaceRoot, '') : env
  const base = env.VITE_APP_BASE_PATH || (mode === 'production-h5' ? '/uni-app/' : '/')
  const httpsOptions = resolveHttpsOptions(env, workspaceRoot)
  const apiProxyOptions = devEnv.VITE_APP_API_URL?.startsWith('https://') ? { secure: false } : {}
  return {
    base,
    envDir: workspaceRoot,
    resolve: {
      preserveSymlinks: true,
      // pnpm 可能按 peer 依赖安装多个底座实例，导航菜单、语言包和会话必须由宿主共享。
      dedupe: ['@liujitcn/kratos-uni-app-core', '@liujitcn/kratos-uni-app-system', 'vue', 'pinia'],
      alias: [
        // 与页面共用安装后的模块源码，避免预打包入口内嵌的旧译文覆盖补丁。
        {
          find: '@liujitcn/kratos-uni-app-core/module',
          replacement: resolve(coreRoot, 'src/module.ts'),
        },
        {
          find: '@liujitcn/kratos-uni-app-system/module',
          replacement: resolve(systemRoot, 'src/module.ts'),
        },
        { find: '@', replacement: resolve(coreRoot, 'src') },
        { find: '@system', replacement: resolve(systemRoot, 'src') },
      ],
    },
    optimizeDeps: {
      // 包内的 .uvue 源码需要交给 uni-app x 编译器处理。
      exclude: ['@liujitcn/kratos-uni-app-core', '@liujitcn/kratos-uni-app-system'],
    },
    define: {
      process: JSON.stringify({ env: {} }),
      global: 'globalThis',
      'import.meta.env.VITE_APP_PORT': JSON.stringify(env.VITE_APP_PORT || ''),
      'import.meta.env.VITE_APP_BASE_PATH': JSON.stringify(base),
      'import.meta.env.VITE_APP_BASE_API': JSON.stringify(env.VITE_APP_BASE_API || ''),
      'import.meta.env.VITE_APP_API_URL': JSON.stringify(env.VITE_APP_API_URL || ''),
      'import.meta.env.VITE_APP_STATIC_API': JSON.stringify(env.VITE_APP_STATIC_API || ''),
      'import.meta.env.VITE_APP_STATIC_URL': JSON.stringify(env.VITE_APP_STATIC_URL || ''),
    },
    server: {
      host: '0.0.0.0',
      port: Number(env.VITE_APP_PORT || 5004),
      https: httpsOptions,
      proxy: {
        [env.VITE_APP_BASE_API || '/api']: {
          changeOrigin: true,
          target: devEnv.VITE_APP_API_URL,
          ...apiProxyOptions,
        },
        '/events': { changeOrigin: true, target: devEnv.VITE_APP_API_URL, ...apiProxyOptions },
      },
    },
    build: {
      ...(process.env.UNI_OUTPUT_DIR
        ? { outDir: process.env.UNI_OUTPUT_DIR, emptyOutDir: true }
        : {}),
      sourcemap: process.env.NODE_ENV === 'development',
    },
    plugins: [
      createKratosUniPlugin(),
      ...(mode === 'production-h5'
        ? [
            {
              name: 'kratos-h5-static-assets',
              writeBundle({ dir }: { dir?: string }) {
                if (dir)
                  cpSync(resolve(appRoot, 'static'), resolve(dir, 'static'), {
                    recursive: true,
                    force: false,
                  })
              },
            },
          ]
        : []),
    ],
  }
})
