import request from "@liujitcn/kratos-admin-core/request";
import type { GetMetricTrendRequest, GetMetricTrendResponse, MetricsService } from "../../../../rpc/manager/admin/v1/metrics";

export const metricsService: MetricsService = {
  GetMetricTrend(params) {
    return request<GetMetricTrendRequest, GetMetricTrendResponse>({ url: "/v1/admin/manager/metrics/trend", method: "get", params });
  },
};
