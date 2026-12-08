import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineKratosTaroBuildModule } from '@liujitcn/kratos-taro-app-core/build'
import { managerPages } from './pages'

const packageRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')

/** manager 构建期模块描述。 */
export const buildModule = defineKratosTaroBuildModule({
  name: '@manager/taro-app-module',
  root: packageRoot,
  pages: managerPages,
})
