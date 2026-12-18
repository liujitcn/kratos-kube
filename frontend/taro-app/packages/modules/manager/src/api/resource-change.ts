import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { ResourceChangeService } from '../rpc/manager/app/v1/resource_change'

export const resourceChangeService: ResourceChangeService = {
  ListChange(request) {
    return http({ url: '/v1/app/manager/changes', method: 'GET', data: { ...request } })
  },
  GetChange(request) {
    return http({ url: `/v1/app/manager/change/${encodeURIComponent(request.id)}`, method: 'GET' })
  },
}
