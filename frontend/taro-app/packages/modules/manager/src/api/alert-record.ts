import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { AlertRecordService } from '../rpc/manager/app/v1/alert_record'

export const alertRecordService: AlertRecordService = {
  ListAlert(request) {
    // Taro H5 会把未设置的枚举序列化成字符串 "undefined"，导致后端解码失败。
    const data = { ...request }
    if (data.severity === undefined) delete data.severity
    return http({ url: '/v1/app/manager/alerts', method: 'GET', data })
  },
  GetAlert(request) {
    return http({ url: `/v1/app/manager/alert/${encodeURIComponent(request.id)}`, method: 'GET', data: { view: request.view } })
  },
}
