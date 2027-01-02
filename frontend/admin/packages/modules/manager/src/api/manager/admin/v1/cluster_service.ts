import request from '@liujitcn/kratos-admin-core/request';
import type { ClusterServiceService } from '../../../../rpc/manager/admin/v1/cluster_service';

const url = '/v1/admin/manager/application';

export const clusterServiceService: ClusterServiceService = {
  PageClusterService(params) { return request({ url, method: 'get', params }); },
  GetClusterService(params) { return request({ url: `${url}/${encodeURIComponent(params.id)}`, method: 'get' }); },
  RegisterDiscoveredClusterService(data) { return request({ url: `${url}/discovered/register`, method: 'post', data }); },
  SyncDiscoveredClusterService(data) { return request({ url: `${url}/${encodeURIComponent(data.id)}/sync`, method: 'post', data }); },
  SaveClusterService(data) { return request({ url: `${url}/save`, method: 'post', data }); },
  DeleteClusterService(params) { return request({ url: `${url}/${encodeURIComponent(params.id)}`, method: 'delete' }); },
  PreviewClusterServiceManifest(data) { return request({ url: `${url}/manifest/preview`, method: 'post', data }); },
  SaveClusterServiceVersion(data) { return request({ url: `${url}/version/save`, method: 'post', data }); },
  GetClusterServiceVersion(params) { return request({ url: `${url}/version/${encodeURIComponent(params.id)}`, method: 'get', params: { expected_digest: params.expected_digest } }); },
  PublishClusterServiceVersion(data) { return request({ url: `${url}/version/${encodeURIComponent(data.id)}/publish`, method: 'post', data }); },
  CompareClusterServiceVersion(params) { return request({ url: `${url}/version/compare`, method: 'get', params }); },
  PreviewClusterServiceRelease(data) { return request({ url: `${url}/release/preview`, method: 'post', data }); },
  RunClusterServiceRelease(data) { return request({ url: `${url}/release/run`, method: 'post', data }); },
  ListClusterServiceReleases(params) { return request({ url: `${url}/release`, method: 'get', params }); },
};
