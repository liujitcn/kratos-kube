import type { TableConfig } from '../shared/types';

export function scopedClusterTable(
  config: TableConfig,
  project: { tenant_id: string; project_id: string },
  fixedFields: { cluster_id?: string; name?: string; code?: string } = {},
): TableConfig {
  const owner = { tenant_id: project.tenant_id, project_id: project.project_id };
  const filters = { ...config.filters, ...owner, ...(fixedFields.cluster_id ? { cluster_id: fixedFields.cluster_id } : {}) };
  const edit = config.edit;
  if (!edit) return { ...config, filters };

  const defaults = Object.fromEntries(Object.entries({ ...owner, ...fixedFields }).filter(([key]) => key in edit.defaults));
  return {
    ...config,
    filters,
    edit: {
      ...edit,
      defaults: { ...edit.defaults, ...defaults },
      fields: edit.fields.filter(field => !(field.prop in defaults)),
      save: form => edit.save({ ...form, ...defaults }),
      prepare: row => ({ ...(edit.prepare?.(row) ?? row), ...defaults }),
    },
  };
}
