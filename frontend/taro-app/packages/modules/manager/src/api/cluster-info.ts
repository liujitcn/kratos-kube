import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { ClusterInfoService } from '../rpc/manager/app/v1/cluster_info'

export const clusterInfoService: ClusterInfoService = {
  ListCluster(request) {
    return http({ url: '/v1/app/manager/clusters', method: 'GET', data: { ...request } })
  },
}
