import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { MetricsService } from '../rpc/manager/app/v1/metrics'

export const metricsService: MetricsService = {
  GetMetricTrend(request) {
    return http({ url: '/v1/app/manager/metrics/trend', method: 'GET', data: { ...request } })
  },
}
