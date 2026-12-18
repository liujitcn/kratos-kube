import { http } from '@liujitcn/kratos-uni-app-core/utils/http'
import type { ResourceInfoService } from '../rpc/manager/app/v1/resource_info'

export const resourceInfoService: ResourceInfoService = {
  ListResource(request) {
    return http({ url: '/v1/app/manager/resources', method: 'GET', data: { ...request } })
  },
  GetResource(request) {
    return http({
      url: `/v1/app/manager/resource/${encodeURIComponent(request.id)}`,
      method: 'GET',
      data: { view: request.view },
    })
  },
  ReadPodLog(request) {
    return http({
      url: `/v1/app/manager/pod/${encodeURIComponent(request.id)}/logs`,
      method: 'GET',
      data: { container: request.container, previous: request.previous },
    })
  },
}
