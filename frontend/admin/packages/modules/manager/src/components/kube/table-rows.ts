// ProTable 只接收字段名。为无独立 ID 的观测行生成组合键，重复观测按出现次数区分。
export function keyedRows<T extends object>(rows: readonly T[] | undefined, ...fields: (keyof T)[]) {
  const counts = new Map<string, number>();
  return (rows ?? []).map(row => {
    const key = JSON.stringify(fields.map(field => row[field]));
    const index = counts.get(key) ?? 0;
    counts.set(key, index + 1);
    return { ...row, rowKey: `${key}:${index}` };
  });
}
