import { clusterCredentialService } from "../../api/manager/admin/v1/cluster_credential";
import type { TableConfig, Row } from "../shared/types";
import type { SaveClusterCredentialRequest } from "../../rpc/manager/admin/v1/cluster_credential";
import { clusterCredentialForm, clusterCredentialPayload } from "../shared/forms";

export const clusterCredentialTable: TableConfig = {
  title: "cluster_credential",
  fields: ["name", "tenant_id", "project_id", "credential_type", "status", "updated_at"],
  search: ["keyword"],
  page: async request => {
    const response = await clusterCredentialService.PageClusterCredential(request);
    return { items: (response.cluster_credentials ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await clusterCredentialService.GetClusterCredential({ id }) as unknown as Row,
  edit: {
    ...clusterCredentialForm,
    permission: "kube:cluster-credential",
    save: data => clusterCredentialService.SaveClusterCredential(clusterCredentialPayload(data) as unknown as SaveClusterCredentialRequest),
    remove: id => clusterCredentialService.DeleteClusterCredential({ id }),
  },
};
