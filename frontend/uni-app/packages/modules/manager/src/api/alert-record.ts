import { http } from '@liujitcn/kratos-uni-app-core/utils/http'
import type { AlertRecordService } from '../rpc/manager/app/v1/alert_record'

export const alertRecordService: AlertRecordService = {
  ListAlert(request) {
    return http({
      url: '/v1/app/manager/alerts',
      method: 'GET',
      data: { ...request },
    })
  },
  GetAlert(request) {
    return http({
      url: `/v1/app/manager/alert/${encodeURIComponent(request.id)}`,
      method: 'GET',
      data: { view: request.view },
    })
  },
}
