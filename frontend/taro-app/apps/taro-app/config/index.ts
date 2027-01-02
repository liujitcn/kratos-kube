import { createRequire } from 'node:module'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { defineConfig, type UserConfigExport } from '@tarojs/cli'
import { dotenvParse } from '@tarojs/helper'
import TsconfigPathsPlugin from 'tsconfig-paths-webpack-plugin'
import { KratosWeixinPackagePlugin, runnerMessage } from '@liujitcn/kratos-taro-app-core/build'
import devConfig from './dev'
import prodConfig from './prod'

const packageNames = [
  "@liujitcn/kratos-taro-app-core",
  "@liujitcn/kratos-taro-app-ui",
  "@liujitcn/kratos-taro-app-system",
  "@manager/taro-app-module"
]
const hostRequire = createRequire(resolve(__dirname, '../package.json'))
const workspaceRoot = resolve(__dirname, '../../..')

function resolveHttpsOptions(env: Record<string, string>, root: string) {
  if (env.VITE_APP_HTTPS !== 'true') return undefined
  const keyPath = resolve(root, env.VITE_APP_HTTPS_KEY || '../../certs/dev-key.pem')
  const certPath = resolve(root, env.VITE_APP_HTTPS_CERT || '../../certs/dev-cert.pem')
  if (!existsSync(keyPath) || !existsSync(certPath)) {
    throw new Error(runnerMessage('https_certificate_missing', { keyPath, certPath }))
  }
  return { key: readFileSync(keyPath), cert: readFileSync(certPath) }
}

function resolveEnv(mode: string, platform: string): Record<string, string> {
  const shellEnv = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => key.startsWith('VITE_APP_')),
  ) as Record<string, string>
  const parseEnv = (envMode: string) => {
    const savedEnv = Object.fromEntries(
      Object.entries(process.env).filter(([key]) => key.startsWith('VITE_APP_')),
    ) as Record<string, string>
    try {
      Object.keys(process.env)
        .filter((key) => key.startsWith('VITE_APP_'))
        .forEach((key) => delete process.env[key])
      return dotenvParse(workspaceRoot, 'VITE_APP_', envMode)
    } finally {
      Object.keys(process.env)
        .filter((key) => key.startsWith('VITE_APP_'))
        .forEach((key) => delete process.env[key])
      Object.assign(process.env, savedEnv)
    }
  }
  const baseEnv = parseEnv(mode)
  const platformEnv =
    platform === 'h5' ? parseEnv(`${mode}-${platform}`) : {}
  return { ...baseEnv, ...platformEnv, ...shellEnv }
}

export default defineConfig<'webpack5'>(async (merge) => {
  const mode = process.env.NODE_ENV || 'production'
  const platform = process.env.TARO_ENV || ''
  const env = resolveEnv(mode, platform)
  const outputMode = mode === 'development' ? 'dev' : 'build'
  const outputRoot =
    process.env.KRATOS_TARO_OUTPUT_ROOT ||
    'dist/' + outputMode + '/' + (platform === 'weapp' ? 'mp-weixin' : platform || 'h5')
  const publicPath = env.VITE_APP_BASE_PATH ?? '/'
  const apiBasePath = env.VITE_APP_BASE_API ?? '/api'
  const apiTargetUrl = env.VITE_APP_API_URL ?? 'http://127.0.0.1:7001'
  const apiProxyOptions = apiTargetUrl.startsWith('https://') ? { secure: false } : {}
  const staticApi = env.VITE_APP_STATIC_API ?? ''
  const staticUrl = env.VITE_APP_STATIC_URL ?? apiTargetUrl
  const httpsOptions = resolveHttpsOptions(env, workspaceRoot)
  const packageRoots = Object.fromEntries(
    packageNames.map((name) => [name, dirname(hostRequire.resolve(`${name}/package.json`))]),
  )
  const sourceRoots = Object.values(packageRoots).map((root) => resolve(root, 'src'))
  const aliases = Object.fromEntries([
    ...packageNames.map((name) => [`${name}/static`, resolve(__dirname, '../src/static')]),
    ...Object.entries(packageRoots).map(([name, root]) => [name, resolve(root, 'src')]),
  ])
  const configureWebpack = (chain: any) => {
    chain.resolve.plugin('tsconfig-paths').use(TsconfigPathsPlugin)
    chain.merge({ resolve: { fallback: { crypto: false } } })
    sourceRoots.forEach((root) => chain.module.rule('script').include.add(root))
  }
  const baseConfig: UserConfigExport<'webpack5'> = {
    projectName: "taro-app",
    date: "2026-12-31",
    designWidth: 750,
    deviceRatio: { 375: 2, 640: 2.34 / 2, 750: 1, 828: 1.81 / 2 },
    sourceRoot: 'src',
    outputRoot,
    framework: 'react',
    compiler: {
      type: 'webpack5',
      prebundle: { enable: false },
    },
    compile: { include: sourceRoots },
    cache: {
      enable: true,
      // pnpm 补丁会改变源码路径，版本号不变时也要让 webpack 重新解析依赖。
      buildDependencies: { lockfile: [resolve(workspaceRoot, 'pnpm-lock.yaml')] },
    },
    copy: {
      patterns: [
        {
          from: resolve(__dirname, '../src/static'),
          to: resolve(__dirname, '..', outputRoot, 'static'),
        },
      ],
      options: {},
    },
    defineConstants: {
      'process.env.VITE_APP_PORT': JSON.stringify(env.VITE_APP_PORT ?? ''),
      'process.env.VITE_APP_BASE_PATH': JSON.stringify(publicPath),
      'process.env.VITE_APP_BASE_API': JSON.stringify(apiBasePath),
      'process.env.VITE_APP_API_URL': JSON.stringify(apiTargetUrl),
      'process.env.VITE_APP_STATIC_API': JSON.stringify(staticApi),
      'process.env.VITE_APP_STATIC_URL': JSON.stringify(staticUrl),
    },
    alias: aliases,
    mini: {
      postcss: { pxtransform: { enable: true, config: {} }, cssModules: { enable: false } },
      optimizeMainPackage: { enable: true },
      webpackChain(chain) {
        configureWebpack(chain)
        if (platform === 'weapp') chain.plugin('kratos-weixin').use(KratosWeixinPackagePlugin)
      },
    },
    h5: {
      // Taro 默认跳过 node_modules 样式，已装配源码包需要进行 px 到 rem 转换。
      esnextModules: sourceRoots,
      publicPath,
      staticDirectory: 'static',
      router: { mode: 'hash' },
      devServer: {
        port: Number(env.VITE_APP_PORT || 5002),
        host: '0.0.0.0',
        https: httpsOptions,
        proxy: {
          [apiBasePath || '/api']: { target: apiTargetUrl || 'http://127.0.0.1:7001', changeOrigin: true, ...apiProxyOptions },
          '/events': { target: apiTargetUrl || 'http://127.0.0.1:7001', changeOrigin: true, ...apiProxyOptions },
        },
      },
      output: {
        filename: 'assets/[name].[contenthash:8].js',
        chunkFilename: 'assets/[name].[contenthash:8].js',
      },
      miniCssExtractPluginOption: {
        ignoreOrder: true,
        filename: 'assets/[name].[contenthash:8].css',
        chunkFilename: 'assets/[name].[contenthash:8].css',
      },
      postcss: { autoprefixer: { enable: true, config: {} }, cssModules: { enable: false } },
      webpackChain: configureWebpack,
    },
  }
  return process.env.NODE_ENV === 'development'
    ? merge({}, baseConfig, devConfig)
    : merge({}, baseConfig, prodConfig)
})
