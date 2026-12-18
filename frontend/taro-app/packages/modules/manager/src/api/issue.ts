import { http } from '@liujitcn/kratos-taro-app-core/utils/http'
import type { IssueService } from '../rpc/manager/app/v1/issue'

export const issueService: IssueService = {
  ListIssue(request) {
    return http({ url: '/v1/app/manager/issues', method: 'GET', data: { ...request } })
  },
  GetIssue(request) {
    return http({ url: `/v1/app/manager/issue/${encodeURIComponent(request.id)}`, method: 'GET' })
  },
}
