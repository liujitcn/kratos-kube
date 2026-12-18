import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { ResourceEventService } from '../rpc/manager/app/v1/resource_event'

export const resourceEventService: ResourceEventService = {
  ListEvent(request) {
    return http({ url: '/v1/app/manager/events', method: 'GET', data: { ...request } })
  },
  GetEvent(request) {
    return http({ url: `/v1/app/manager/event/${encodeURIComponent(request.id)}`, method: 'GET' })
  },
}
