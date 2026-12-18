-- 更新 kratos-admin 已初始化的系统配置、移动端首页及默认角色。

-- base_config（Core 已插入的基础配置）
UPDATE `base_config` SET `value` = 'Copyright © 2025 - 2030 Kratos Kube All Rights Reserved.', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1100 AND `site` = 2 AND `key` = 'copyright' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1110 AND `site` = 2 AND `key` = 'icp' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '云原生集群管理平台', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1120 AND `site` = 2 AND `key` = 'sysName' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = 'Kratos Kube', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1140 AND `site` = 2 AND `key` = 'watermark' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '云原生集群管理平台', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1200 AND `site` = 3 AND `key` = 'mainTitle' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '云原生集群管理平台', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1210 AND `site` = 3 AND `key` = 'subTitle' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1220 AND `site` = 3 AND `key` = 'appLogo' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '<h2>Kratos Kube 隐私政策</h2><p>感谢您使用 Kratos Kube。我们重视并保护您的个人信息，仅在提供账号登录、集群运维和告警通知所必需的范围内处理相关信息。</p><h3>一、信息使用</h3><p>我们会按照法律法规和本协议约定使用您的信息，不会将其用于无关目的。</p><h3>二、您的权利</h3><p>您可以依法查询、更正、删除个人信息，或通过应用内公布的渠道联系我们。</p>', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1230 AND `site` = 3 AND `key` = 'privacyProtocol' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = '<h2>Kratos Kube 服务条款</h2><p>欢迎使用 Kratos Kube。使用本应用前，请您阅读并理解本协议。您开始使用应用服务，即表示同意遵守本协议及相关规则。</p><h3>一、服务使用</h3><p>请您依法、合规并按照页面提示使用各项功能，不得利用本应用从事违法或损害他人权益的活动。</p><h3>二、协议变更</h3><p>我们会根据业务和法律法规变化更新本协议，并在应用内向您展示更新后的内容。</p>', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1240 AND `site` = 3 AND `key` = 'serviceProtocol' AND `deleted_at` = 0;
UPDATE `base_config` SET `value` = 'digit', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1250 AND `site` = 3 AND `key` = 'captchaType' AND `deleted_at` = 0;

-- 复用底座首页目录和 /dashboard 路由。
UPDATE `base_menu` SET `meta` = JSON_SET(`meta`, '$.always_show', true), `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 10000000 AND `deleted_at` = 0;
UPDATE `base_menu` SET `name` = 'KubeOverview', `component` = 'manager/overview/index', `meta` = JSON_SET(`meta`, '$.title', '运维总览', '$.icon', 'Odometer'), `api` = '["/manager.admin.v1.ClusterStatusService/PageClusterStatus","/manager.admin.v1.ClusterStatusService/GetClusterStatus","/manager.admin.v1.MetricsService/GetMetricTrend","/manager.admin.v1.ClusterInfoService/ListClusterOverview","/manager.admin.v1.AlertRecordService/PageAlertRecord","/manager.admin.v1.ResourceInfoService/PageResourceInfo","/manager.admin.v1.ResourceInfoService/GetResourceInfo","/manager.admin.v1.AlertRecordService/GetAlertRecord","/manager.admin.v1.ResourceInfoService/GetNamespaceStatistics","/manager.admin.v1.ResourceInfoService/ReadResourceManifest"]', `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 10010000 AND `deleted_at` = 0;

-- 更新底座移动端首页的接口权限。
UPDATE `base_menu` SET `api` = '["/manager.app.v1.ClusterInfoService/ListCluster", "/manager.app.v1.ResourceInfoService/ListResource", "/manager.app.v1.ResourceInfoService/GetResource", "/manager.app.v1.ResourceInfoService/ReadPodLog", "/manager.app.v1.ResourceEventService/ListEvent", "/manager.app.v1.ResourceEventService/GetEvent", "/manager.app.v1.ResourceChangeService/ListChange", "/manager.app.v1.ResourceChangeService/GetChange", "/manager.app.v1.AlertRecordService/ListAlert", "/manager.app.v1.AlertRecordService/GetAlert", "/manager.app.v1.MetricsService/GetMetricTrend"]', `meta` = JSON_SET(`meta`, '$.app.access', 'AUTHENTICATED') WHERE `id`=99010000 AND `name`='AppHome' AND `deleted_at`=0;

-- 移动端独立 Issue 摘要查询权限。
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.app.v1.IssueService/ListIssue') WHERE `id`=99020070 AND NOT JSON_CONTAINS(`api`, '"/manager.app.v1.IssueService/ListIssue"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.app.v1.IssueService/GetIssue') WHERE `id`=99020070 AND NOT JSON_CONTAINS(`api`, '"/manager.app.v1.IssueService/GetIssue"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.app.v1.IssueService/ListIssue') WHERE `id`=99020080 AND NOT JSON_CONTAINS(`api`, '"/manager.app.v1.IssueService/ListIssue"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.app.v1.IssueService/GetIssue') WHERE `id`=99020080 AND NOT JSON_CONTAINS(`api`, '"/manager.app.v1.IssueService/GetIssue"');

-- 集群洞察异常项 只读入口及查询权限。
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80101000, 10000000, 2, 'manager/issues', '异常项', 'manager/issues/index', '', '{"icon": "Warning", "title": "异常项", "keep_alive": true}', '["/manager.admin.v1.IssueService/PageIssue","/manager.admin.v1.IssueService/GetIssue","/manager.admin.v1.IssueService/GetIssueContext","/manager.admin.v1.IssueService/ExportIssueContext","/manager.admin.v1.IssueService/UpdateIssueHandling"]', 1, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.IssueService/ExportIssueContext') WHERE `id`=80101000 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.IssueService/ExportIssueContext"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.IssueService/UpdateIssueHandling') WHERE `id`=80101000 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.IssueService/UpdateIssueHandling"');

-- 集群洞察 可选数据源洞察只读入口及查询权限。
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80308000, 80300000, 1, '', '', 'Layout', '', '{"icon": "DataAnalysis", "title": "集群洞察", "always_show": true}', '[]', 8, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80308001, 80308000, 2, 'manager/insights', 'InsightTraffic', 'manager/insights/index', '', '{"icon": "DataAnalysis", "title": "服务流量", "keep_alive": true}', '["/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/manager.admin.v1.ClusterInsightService/PageTrafficEdge"]', 1, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80308002, 80308000, 2, 'manager/insights/vulnerabilities', 'InsightVulnerabilities', 'manager/insights/index', '', '{"icon": "DataAnalysis", "title": "漏洞扫描", "keep_alive": true}', '["/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/manager.admin.v1.ClusterInsightService/PageVulnerability"]', 2, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80308003, 80308000, 2, 'manager/insights/drift', 'InsightDeliveryDrift', 'manager/insights/index', '', '{"icon": "DataAnalysis", "title": "交付漂移", "keep_alive": true}', '["/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/manager.admin.v1.ClusterInsightService/PageDeliveryDrift"]', 3, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);

-- 资源监控拆分为指标趋势和集群状态两个三级页面，避免趋势卡片挤压状态表搜索区。
UPDATE `base_menu` SET `meta` = JSON_SET(`meta`, '$.title', '指标趋势'), `sort` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 80501000 AND `deleted_at` = 0;
UPDATE `base_menu` SET `sort` = CASE `id` WHEN 80502000 THEN 3 WHEN 80503000 THEN 4 WHEN 80504000 THEN 5 WHEN 80505000 THEN 6 WHEN 80506000 THEN 7 ELSE `sort` END, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` IN (80502000, 80503000, 80504000, 80505000, 80506000) AND `parent_id` = 80500000 AND `deleted_at` = 0;
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80501010, 80500000, 2, 'manager/monitor/status', 'KubeMonitorStatus', 'manager/monitor/status/index', '', '{"icon": "Connection", "title": "集群状态", "keep_alive": true}', '["/manager.admin.v1.ClusterStatusService/PageClusterStatus","/manager.admin.v1.ClusterStatusService/GetClusterStatus","/manager.admin.v1.ClusterInfoService/OptionClusterInfo","/system.admin.v1.BaseTenantProjectService/TreeBaseTenantProject","/system.admin.v1.BaseTenantProjectService/OptionBaseTenantProject"]', 2, 1, 1, 1, CURRENT_TIMESTAMP(3), CURRENT_TIMESTAMP(3), 0);
INSERT INTO `base_i18n` (`target_key`, `target_id`, `locale`, `name`) VALUES
  ('base_menu.meta.title', 80501000, 'zh-CN', '指标趋势'),
  ('base_menu.meta.title', 80501000, 'en-US', 'Metric trends'),
  ('base_menu.meta.title', 80501000, 'ja-JP', 'メトリクス推移'),
  ('base_menu.meta.title', 80501000, 'zh-TW', '指標趨勢'),
  ('base_menu.meta.title', 80501010, 'zh-CN', '集群状态'),
  ('base_menu.meta.title', 80501010, 'en-US', 'Cluster status'),
  ('base_menu.meta.title', 80501010, 'ja-JP', 'クラスター状態'),
  ('base_menu.meta.title', 80501010, 'zh-TW', '叢集狀態')
ON DUPLICATE KEY UPDATE `name` = VALUES(`name`);

-- 初始化租户管理员和管理岗位菜单授权。
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020010) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020010 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020020) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020020 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020030) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020030 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020040) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020040 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020050) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020050 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020060) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020060 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020070) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020070 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020080) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020080 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020090) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020090 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020100) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020100 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020110) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020110 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020120) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020120 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020130) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020130 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020140) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020140 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020150) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020150 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020160) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020160 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020170) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020170 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020180) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020180 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020190) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020190 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 99020200) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(99020200 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80101000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80101000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80102000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80102000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80200000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80200000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80202000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80202000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80203000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80203000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80300000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80300000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80301000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80301000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80302000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80302000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80303000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80303000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80304000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80304000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80305000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80305000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80306000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80306000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80307000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80307000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80308000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80308000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80308001) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80308001 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80308002) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80308002 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80308003) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80308003 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80400000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80400000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401001) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401001 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401051) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401051 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80500000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80500000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80501000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80501000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80501010) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80501010 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80502000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80502000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80503000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80503000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80504000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80504000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505001) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505001 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505002) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505002 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505003) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505003 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80506000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80506000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80600000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80600000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80601000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80601000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80602000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80602000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80602001) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80602001 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80602002) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80602002 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80603000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80603000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201011) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201011 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201012) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201012 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201021) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201021 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201022) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201022 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201031) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201031 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201032) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201032 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505011) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505011 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505012) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505012 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80505021) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80505021 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80201013) WHERE `code`='tenant' AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80201013 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80301011) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80301011 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80602011) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80602011 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80301012) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80301012 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80301013) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80301013 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401011) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401011 AS JSON));

-- 平台应用、版本及多资源发布管理权限。
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/PageClusterService') WHERE `id`=80401001 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/PageClusterService"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/GetClusterService') WHERE `id`=80401001 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/GetClusterService"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/GetClusterServiceVersion') WHERE `id`=80401001 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/GetClusterServiceVersion"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/CompareClusterServiceVersion') WHERE `id`=80401001 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/CompareClusterServiceVersion"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/ListClusterServiceReleases') WHERE `id`=80401001 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/ListClusterServiceReleases"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/PreviewClusterServiceRelease') WHERE `id`=80401011 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/PreviewClusterServiceRelease"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/RunClusterServiceRelease') WHERE `id`=80401011 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/RunClusterServiceRelease"');
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80401012,80401001,3,'kube:application:save','','','','{"title": "保存应用"}','["/manager.admin.v1.ClusterServiceService/SaveClusterService", "/manager.admin.v1.ClusterServiceService/PreviewClusterServiceManifest"]',2,1,1,1,CURRENT_TIMESTAMP(3),CURRENT_TIMESTAMP(3),0);
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401012) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401012 AS JSON));
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80401013,80401001,3,'kube:application:delete','','','','{"title": "删除应用"}','["/manager.admin.v1.ClusterServiceService/DeleteClusterService"]',3,1,1,1,CURRENT_TIMESTAMP(3),CURRENT_TIMESTAMP(3),0);
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401013) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401013 AS JSON));
INSERT IGNORE INTO `base_menu` (`id`,`parent_id`,`type`,`path`,`name`,`component`,`redirect`,`meta`,`api`,`sort`,`status`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (80401014,80401001,3,'kube:application:version','','','','{"title": "维护应用版本"}','["/manager.admin.v1.ClusterServiceService/SaveClusterServiceVersion", "/manager.admin.v1.ClusterServiceService/PublishClusterServiceVersion", "/manager.admin.v1.ClusterServiceService/PreviewClusterServiceManifest"]',4,1,1,1,CURRENT_TIMESTAMP(3),CURRENT_TIMESTAMP(3),0);
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401014) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401014 AS JSON));

UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/RegisterDiscoveredClusterService') WHERE `id`=80401012 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/RegisterDiscoveredClusterService"');
UPDATE `base_menu` SET `api` = JSON_ARRAY_APPEND(`api`, '$', '/manager.admin.v1.ClusterServiceService/SyncDiscoveredClusterService') WHERE `id`=80401014 AND NOT JSON_CONTAINS(`api`, '"/manager.admin.v1.ClusterServiceService/SyncDiscoveredClusterService"');
-- 集群洞察 长期 collector 与轮询任务分离；通过任务参数提供独立实时采集开关。
INSERT IGNORE INTO `base_job` (`id`,`name`,`invoke_target`,`args`,`cron_expression`,`status`,`entry_id`,`created_by`,`updated_by`,`created_at`,`updated_at`,`deleted_at`) VALUES (1902,'集群实时采集','manager.kube.Collector','[{"key":"enabled","value":"true"}]','0 * * * * *',1,0,1,1,CURRENT_TIMESTAMP(3),CURRENT_TIMESTAMP(3),0);
UPDATE `base_job` SET `invoke_target` = 'manager.kube.Collector', `args` = '[{"key":"enabled","value":"true"}]', `cron_expression` = '0 * * * * *', `status` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3) WHERE `id` = 1902 AND `deleted_at` = 0;

-- Collector checkpoint 的资源范围必须唯一，否则 GORM OnConflict 无法安全推进 resourceVersion。
ALTER TABLE `collector_checkpoint`
  DROP INDEX `uk_collector_checkpoint`,
  ADD UNIQUE KEY `uk_collector_checkpoint` (`tenant_id`,`project_id`,`cluster_id`,`api_group`,`api_version`,`kind`,`namespace`);

-- resource_edge 的自然键必须唯一；先保留每组自然键中 id 最大的最新记录，避免历史重复数据阻断索引升级。
DELETE older
FROM `resource_edge` AS older
INNER JOIN `resource_edge` AS newer
  ON newer.`tenant_id` = older.`tenant_id`
 AND newer.`project_id` = older.`project_id`
 AND newer.`cluster_id` = older.`cluster_id`
 AND newer.`from_uid` = older.`from_uid`
 AND newer.`to_uid` = older.`to_uid`
 AND newer.`relation_type` = older.`relation_type`
 AND newer.`source` = older.`source`
 AND newer.`id` > older.`id`;
ALTER TABLE `resource_edge`
  DROP INDEX `uk_resource_edge`,
  ADD UNIQUE KEY `uk_resource_edge` (`tenant_id`,`project_id`,`cluster_id`,`from_uid`,`to_uid`,`relation_type`,`source`);

-- Issue 指纹必须区分诊断类别，避免同一资源同一原因的不同事实源互相覆盖。
UPDATE `issue_info`
SET `fingerprint` = SHA2(CONCAT(`tenant_id`, CHAR(0), `project_id`, CHAR(0), `cluster_id`, CHAR(0), `resource_uid`, CHAR(0), LOWER(TRIM(`kind`)), CHAR(0), `category`, CHAR(0), LOWER(TRIM(`code`))), 256)
WHERE `detector_version` = 'reconciler-v1';

-- 统一应用管理菜单层级：可见菜单最多三级，第四级仅保留按钮权限。
UPDATE `base_menu`
SET `meta` = JSON_SET(`meta`, '$.title', '应用管理'), `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80400000 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `status` = 2, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80401000 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `parent_id` = 80400000, `type` = 2,
    `meta` = JSON_SET(`meta`, '$.title', '平台托管应用'), `sort` = 1, `status` = 1,
    `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80401001 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `parent_id` = 80400000, `type` = 1, `path` = '', `name` = '', `component` = 'Layout', `redirect` = '',
    `meta` = '{"icon":"Box","title":"集群发现应用","always_show":true}', `api` = '[]',
    `sort` = 2, `status` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80401050 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `status` = 2, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80401051 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `parent_id` = 80401050, `type` = 2, `status` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` IN (80401052, 80402000, 80403000) AND `deleted_at` = 0;
UPDATE `base_menu`
SET `parent_id` = 80401001, `type` = 3, `path` = 'kube:operation:deploy', `name` = '', `component` = '', `redirect` = '',
    `meta` = '{"title":"部署应用"}', `sort` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` = 80401011 AND `deleted_at` = 0;
UPDATE `base_menu`
SET `parent_id` = 80401001, `type` = 3, `status` = 1, `updated_by` = 1, `updated_at` = CURRENT_TIMESTAMP(3)
WHERE `id` IN (80401012, 80401013, 80401014) AND `deleted_at` = 0;

UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401050) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401050 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80401052) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80401052 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80402000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80402000 AS JSON));
UPDATE `base_role` SET `menus`=JSON_ARRAY_APPEND(`menus`, '$', 80403000) WHERE `code` IN ('tenant','mgr') AND `deleted_at`=0 AND NOT JSON_CONTAINS(`menus`, CAST(80403000 AS JSON));

UPDATE `base_i18n` SET `name` = '平台托管应用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401001 AND `locale` = 'zh-CN';
UPDATE `base_i18n` SET `name` = '应用管理' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80400000 AND `locale` = 'zh-CN';
UPDATE `base_i18n` SET `name` = '集群发现应用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401050 AND `locale` = 'zh-CN';
UPDATE `base_i18n` SET `name` = '全部应用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401051 AND `locale` = 'zh-CN';
UPDATE `base_i18n` SET `name` = 'Platform-managed applications' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401001 AND `locale` = 'en-US';
UPDATE `base_i18n` SET `name` = 'Application management' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80400000 AND `locale` = 'en-US';
UPDATE `base_i18n` SET `name` = 'Cluster-discovered applications' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401050 AND `locale` = 'en-US';
UPDATE `base_i18n` SET `name` = 'All applications' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401051 AND `locale` = 'en-US';
UPDATE `base_i18n` SET `name` = '平台託管應用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401001 AND `locale` = 'zh-TW';
UPDATE `base_i18n` SET `name` = '應用管理' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80400000 AND `locale` = 'zh-TW';
UPDATE `base_i18n` SET `name` = '叢集發現應用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401050 AND `locale` = 'zh-TW';
UPDATE `base_i18n` SET `name` = '全部應用' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401051 AND `locale` = 'zh-TW';
UPDATE `base_i18n` SET `name` = 'プラットフォーム管理アプリ' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401001 AND `locale` = 'ja-JP';
UPDATE `base_i18n` SET `name` = 'アプリケーション管理' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80400000 AND `locale` = 'ja-JP';
UPDATE `base_i18n` SET `name` = 'クラスター検出アプリ' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401050 AND `locale` = 'ja-JP';
UPDATE `base_i18n` SET `name` = 'すべてのアプリ' WHERE `target_key` = 'base_menu.meta.title' AND `target_id` = 80401051 AND `locale` = 'ja-JP';
