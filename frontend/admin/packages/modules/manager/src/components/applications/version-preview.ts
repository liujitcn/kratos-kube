import { computed, ref, shallowRef, watch } from 'vue';
import type {
  ClusterServiceDeployment, ClusterServiceReleaseResult, ClusterServiceResource, ClusterServiceService,
  ClusterServiceVersionDetail, SaveClusterServiceVersionRequest,
} from '../../rpc/manager/admin/v1/cluster_service';

type DraftResource = ClusterServiceResource & { raw: string; changed: boolean };

interface VersionEditorProps {
  applicationId: string;
  base?: ClusterServiceVersionDetail;
  edit?: boolean;
  deployments: ClusterServiceDeployment[];
}

// 版本预览与保存使用相同的资源快照，未修改的 Secret 仅传身份摘要。
export function useVersionPreview(props: VersionEditorProps, submit: ClusterServiceService['SaveClusterServiceVersion']) {
  const active = props.deployments.filter(row => row.status !== 6);
  const target = active.length === 1 ? active[0] : undefined;
  const clusterId = ref(target?.cluster_id ?? '');
  const namespace = ref(target?.namespace ?? '');
  const version = ref(props.edit ? props.base?.version?.version ?? '' : '');
  const remark = ref(props.edit ? props.base?.version?.remark ?? '' : '');
  const resources = ref<DraftResource[]>((props.base?.resources ?? []).map(row => ({ ...row, raw: row.manifest, changed: false })));
  const preview = shallowRef<ClusterServiceReleaseResult>();
  const previewing = ref(false);
  const saving = ref(false);
  const draft = computed<SaveClusterServiceVersionRequest>(() => ({
    id: props.edit ? props.base?.version?.id ?? '' : '',
    cluster_service_id: props.applicationId,
    version: version.value,
    remark: remark.value,
    base_version_id: props.edit ? '' : props.base?.version?.id ?? '',
    expected_digest: props.edit ? props.base?.version?.digest ?? '' : '',
    replace_resources: true,
    retained_resource_hashes: resources.value.filter(row => !row.changed).map(row => row.identity_hash),
    manifest_content_secret: resources.value.filter(row => row.changed).map(row => row.raw).join('\n---\n'),
    cluster_id: clusterId.value,
    namespace: namespace.value,
    preview_only: true,
    expected_plan_digest: '',
  }));
  const canPreview = computed(() => Boolean(version.value && clusterId.value && namespace.value && resources.value.length && !saving.value && !previewing.value));
  const canSave = computed(() => canPreview.value && preview.value?.status === 3 && Boolean(preview.value.plan_digest));

  watch(clusterId, () => { namespace.value = ''; }, { flush: 'sync' });
  watch(draft, () => { preview.value = undefined; }, { flush: 'sync' });

  // 避免较晚返回的预检结果覆盖新编辑的草稿。
  async function loadPreview() {
    if (!canPreview.value) return;
    preview.value = undefined;
    previewing.value = true;
    const snapshot = draft.value;
    try {
      const response = await submit({ ...snapshot });
      if (snapshot === draft.value) preview.value = response.preview;
    } finally {
      previewing.value = false;
    }
  }

  // 提交前消耗当前摘要，复检失败后需重新预览。
  async function saveDraft() {
    if (!canSave.value || !preview.value) return false;
    const expected_plan_digest = preview.value.plan_digest;
    saving.value = true;
    preview.value = undefined;
    try {
      await submit({ ...draft.value, preview_only: false, expected_plan_digest });
      return true;
    } finally {
      saving.value = false;
    }
  }

  return { clusterId, namespace, version, remark, resources, preview, previewing, saving, canPreview, canSave, loadPreview, saveDraft };
}
