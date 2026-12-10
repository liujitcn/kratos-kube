import { http } from '@liujitcn/kratos-uni-app-core/utils/http'
import type { ResourceInfoService } from '../rpc/manager/app/v1/resource_info'

export const resourceInfoService: ResourceInfoService = {
  ListResource(request) {
    return http({ url: '/v1/app/kube/resources', method: 'GET', data: { ...request } })
  },
  GetResource(request) {
    return http({
      url: `/v1/app/kube/resource/${encodeURIComponent(request.id)}`,
      method: 'GET',
      data: { view: request.view },
    })
  },
  ReadPodLog(request) {
    return http({
      url: `/v1/app/kube/pod/${encodeURIComponent(request.id)}/logs`,
      method: 'GET',
      data: { container: request.container, previous: request.previous },
    })
  },
}
