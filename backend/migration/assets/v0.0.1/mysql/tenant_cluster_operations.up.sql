-- 将底座集群管理目录提升为一级菜单，保留项目列表和原有角色授权。
UPDATE `base_menu` SET `parent_id` = 0, `sort` = 31, `meta` = JSON_SET(`meta`, '$.title', '集群管理'), `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 20050000 AND `deleted_at` = 0;
UPDATE `base_menu` SET `sort` = 32, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 80300000 AND `sort` <= 31 AND `deleted_at` = 0;
UPDATE `base_menu` SET `meta` = JSON_SET(`meta`, '$.title', '集群列表'), `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 20050100 AND `deleted_at` = 0;
UPDATE `base_menu` SET `status` = 2, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 80200000 AND `deleted_at` = 0;

-- 集群列表的操作列仅保留接入配置，沿用已有读写权限 ID。
UPDATE `base_menu` SET `parent_id` = 20050100, `type` = 3, `path` = 'kube:cluster:connection', `name` = '', `component` = '', `redirect` = '', `meta` = JSON_OBJECT('title', '集群接入配置'), `sort` = 10, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 80201000 AND `deleted_at` = 0;
UPDATE `base_menu` SET `parent_id` = 20050100, `sort` = `sort` + 20, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` IN (80201011, 80201012, 80201013, 80201021, 80201022, 80201031, 80201032) AND `parent_id` = 80201000 AND `deleted_at` = 0;

-- 命名空间、节点和运行状态使用独立页面，保留原菜单授权及筛选接口。
UPDATE `base_menu` SET `parent_id` = 20050000, `type` = 2, `path` = 'manager/namespaces', `name` = 'KubeNamespaces', `component` = 'manager/namespaces/index', `meta` = JSON_OBJECT('icon', 'Connection', 'title', '命名空间', 'keep_alive', true), `sort` = 2, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 80202000 AND `deleted_at` = 0;
UPDATE `base_menu` SET `parent_id` = 20050000, `type` = 2, `path` = 'manager/nodes', `name` = 'KubeNodes', `component` = 'manager/nodes/index', `meta` = JSON_OBJECT('icon', 'Connection', 'title', '节点管理', 'keep_alive', true), `sort` = 3, `updated_by` = 1, `updated_at` = NOW(3) WHERE `id` = 80203000 AND `deleted_at` = 0;
INSERT INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80201040, 20050000, 1, '', '', 'Layout', '', '{"icon":"Connection","title":"集群监控","always_show":true}', '[]', 4, 1, 1, 1, NOW(3), NOW(3), 0)
ON DUPLICATE KEY UPDATE `parent_id` = VALUES(`parent_id`), `type` = VALUES(`type`), `path` = VALUES(`path`), `name` = VALUES(`name`), `component` = VALUES(`component`), `meta` = VALUES(`meta`), `api` = VALUES(`api`), `sort` = VALUES(`sort`), `updated_by` = 1, `updated_at` = NOW(3);
INSERT INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80201041, 80201040, 2, 'manager/cluster-status', 'KubeClusterStatus', 'manager/clusters/index', '', '{"icon":"Connection","title":"运行状态","keep_alive":true}', '["/manager.admin.v1.ClusterStatusService/PageClusterStatus","/manager.admin.v1.ClusterStatusService/GetClusterStatus","/system.admin.v1.BaseTenantProjectService/TreeBaseTenantProject","/system.admin.v1.BaseTenantProjectService/OptionBaseTenantProject","/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/manager.admin.v1.ResourceInfoService/OptionResourceNamespace"]', 1, 1, 1, 1, NOW(3), NOW(3), 0)
ON DUPLICATE KEY UPDATE `parent_id` = VALUES(`parent_id`), `type` = VALUES(`type`), `path` = VALUES(`path`), `name` = VALUES(`name`), `component` = VALUES(`component`), `meta` = VALUES(`meta`), `api` = VALUES(`api`), `sort` = VALUES(`sort`), `updated_by` = 1, `updated_at` = NOW(3);
INSERT INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80201042, 80201040, 2, 'manager/resource-collection', 'KubeResourceCollection', 'manager/clusters/resource-collection/index', '', '{"icon":"Connection","title":"采集范围","keep_alive":true}', '["/manager.admin.v1.ResourceCollectionService/PageResourceCollection","/manager.admin.v1.ResourceCollectionService/GetResourceCollection","/system.admin.v1.BaseTenantProjectService/TreeBaseTenantProject","/system.admin.v1.BaseTenantProjectService/OptionBaseTenantProject","/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/manager.admin.v1.ResourceInfoService/OptionResourceNamespace"]', 2, 1, 1, 1, NOW(3), NOW(3), 0)
ON DUPLICATE KEY UPDATE `parent_id` = VALUES(`parent_id`), `type` = VALUES(`type`), `path` = VALUES(`path`), `name` = VALUES(`name`), `component` = VALUES(`component`), `meta` = VALUES(`meta`), `api` = VALUES(`api`), `sort` = VALUES(`sort`), `updated_by` = 1, `updated_at` = NOW(3);
UPDATE `base_role` SET `menus` = JSON_ARRAY_APPEND(`menus`, '$', 80201040) WHERE `deleted_at` = 0 AND JSON_CONTAINS(`menus`, CAST(80201000 AS JSON)) AND NOT JSON_CONTAINS(`menus`, CAST(80201040 AS JSON));
UPDATE `base_role` SET `menus` = JSON_ARRAY_APPEND(`menus`, '$', 80201041) WHERE `deleted_at` = 0 AND JSON_OVERLAPS(`menus`, JSON_ARRAY(80201000, 80201040)) AND NOT JSON_CONTAINS(`menus`, CAST(80201041 AS JSON));
UPDATE `base_role` SET `menus` = JSON_ARRAY_APPEND(`menus`, '$', 80201042) WHERE `deleted_at` = 0 AND JSON_OVERLAPS(`menus`, JSON_ARRAY(80201000, 80201040)) AND NOT JSON_CONTAINS(`menus`, CAST(80201042 AS JSON));

-- 为已有集群功能授权的角色补充独立目录，接入配置需要集群列表页面权限。
UPDATE `base_role` SET `menus` = JSON_ARRAY_APPEND(`menus`, '$', 20050000) WHERE `deleted_at` = 0 AND JSON_OVERLAPS(`menus`, JSON_ARRAY(20050100, 80200000, 80201000, 80202000, 80203000, 80201040, 80201041, 80201042)) AND NOT JSON_CONTAINS(`menus`, CAST(20050000 AS JSON));
UPDATE `base_role` SET `menus` = JSON_ARRAY_APPEND(`menus`, '$', 20050100) WHERE `deleted_at` = 0 AND JSON_CONTAINS(`menus`, CAST(80201000 AS JSON)) AND NOT JSON_CONTAINS(`menus`, CAST(20050100 AS JSON));

-- 更新集群列表、接入配置及运行状态的多语言名称。
INSERT INTO `base_i18n` (`target_key`, `target_id`, `locale`, `name`) VALUES
  ('base_menu.meta.title', 20050100, 'zh-CN', '集群列表'),
  ('base_menu.meta.title', 20050100, 'en-US', 'Cluster list'),
  ('base_menu.meta.title', 20050100, 'ja-JP', 'クラスター一覧'),
  ('base_menu.meta.title', 20050100, 'zh-TW', '叢集列表'),
  ('base_menu.meta.title', 80201000, 'zh-CN', '集群接入配置'),
  ('base_menu.meta.title', 80201000, 'en-US', 'Cluster connection'),
  ('base_menu.meta.title', 80201000, 'ja-JP', 'クラスター接続設定'),
  ('base_menu.meta.title', 80201000, 'zh-TW', '叢集接入配置'),
  ('base_menu.meta.title', 80201040, 'zh-CN', '集群监控'),
  ('base_menu.meta.title', 80201040, 'en-US', 'Cluster monitoring'),
  ('base_menu.meta.title', 80201040, 'ja-JP', 'クラスター監視'),
  ('base_menu.meta.title', 80201040, 'zh-TW', '叢集監控'),
  ('base_menu.meta.title', 80201041, 'zh-CN', '运行状态'),
  ('base_menu.meta.title', 80201041, 'en-US', 'Cluster status'),
  ('base_menu.meta.title', 80201041, 'ja-JP', '稼働状態'),
  ('base_menu.meta.title', 80201041, 'zh-TW', '執行狀態'),
  ('base_menu.meta.title', 80201042, 'zh-CN', '采集范围'),
  ('base_menu.meta.title', 80201042, 'en-US', 'Collection scope'),
  ('base_menu.meta.title', 80201042, 'ja-JP', '収集範囲'),
  ('base_menu.meta.title', 80201042, 'zh-TW', '採集範圍')
ON DUPLICATE KEY UPDATE `name` = VALUES(`name`);
