-- 集群列表统一读取已授权的租户项目目录、集群归属及命名空间选项。
UPDATE `base_menu`
SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/system.admin.v1.BaseTenantProjectService/TreeBaseTenantProject')
WHERE `type` = 2 AND `component` LIKE 'manager/kube/%' AND `deleted_at` = 0
  AND NOT JSON_CONTAINS(`api`, '"/system.admin.v1.BaseTenantProjectService/TreeBaseTenantProject"');

UPDATE `base_menu`
SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/system.admin.v1.BaseTenantProjectService/OptionBaseTenantProject')
WHERE `type` = 2 AND `component` LIKE 'manager/kube/%' AND `deleted_at` = 0
  AND NOT JSON_CONTAINS(`api`, '"/system.admin.v1.BaseTenantProjectService/OptionBaseTenantProject"');

UPDATE `base_menu`
SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterInfoService/OptionClusterInfo')
WHERE `type` = 2 AND `component` LIKE 'manager/kube/%' AND `deleted_at` = 0
  AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterInfoService/OptionClusterInfo"');

UPDATE `base_menu`
SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ResourceInfoService/OptionResourceNamespace')
WHERE `type` = 2 AND `component` LIKE 'manager/kube/%' AND `deleted_at` = 0
  AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ResourceInfoService/OptionResourceNamespace"');
