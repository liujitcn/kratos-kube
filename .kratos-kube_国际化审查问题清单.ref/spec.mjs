// kratos-kube 国际化实现闭环审查——问题清单（已全部修复 2026-12-17）
// 结构：标题区 + 严重程度汇总 + 问题明细 + 结论与修复完成情况

const issues = [
  {
    id: 1,
    severity: "中",
    code: "P1",
    category: "硬编码文案未纳入 i18n",
    files: "backend/internal/task/*.go（helm_detail.go、assessment.go、monitor.go、cluster_connection.go 等）；backend/internal/biz/datasource/{source,cost}.go",
    detail: "69 处 fmt.Errorf(\"中文...\") 错误文案未纳入 i18n，无 legacy.error key，不走 i18n.Localize。verify_i18n.py 的 fmt.Errorf 检查仅放行 3 个 biz 白名单文件，task 目录完全不扫描。",
    impact: "部分文案经 assessment_task.go:153 的 error_message、operation_record 对外展示，非中文 locale 下仍显示中文。",
    fix: "【已修复】49 条中文文案补齐 4 语言 legacy.error key（后端语言包 479→528）；扩展 verify_i18n.py 将 task 目录 fmt.Errorf 纳入扫描并通过回归测试。未改业务源码。",
  },
  {
    id: 2,
    severity: "中",
    code: "P1",
    category: "移动端状态英文硬编码",
    files: "frontend/uni-app/.../MonitorPage.uvue:65,294；frontend/taro-app/.../MonitorPage.tsx:391",
    detail: "Node 就绪状态写死为 'Ready'/'NotReady'，而语言包已有 kube.ready（就绪）；相邻的 schedulable 字段已用 translate()。verify 脚本只检测 CJK，纯英文硬编码漏检。",
    impact: "中文/日文/繁体界面下该字段恒显示英文。",
    fix: "【已修复】两端语言包新增 kube.not_ready（4 语言），MonitorPage 的 Ready/NotReady 改用 translate('ready')/translate('not_ready')，并重新生成 generated 产物。",
  },
  {
    id: 3,
    severity: "低",
    code: "P2",
    category: "表单 label 中文硬编码（冗余 fallback）",
    files: "frontend/admin/.../components/kube/forms.ts（约 40 处）",
    detail: "label 与枚举选项为中文硬编码，但运行时被 KubeTable.vue:171 的 fieldLabel(prop)→t() 与 enums.ts 的 enumLabel 覆盖。已核对 37 个 prop 全有 field key、中文枚举项全覆盖，不实际泄漏。",
    impact: "当前不会泄漏给用户，但违反文案统一纳入资源的规范，覆盖链变动即暴露中文。",
    fix: "【已修复】forms.ts 约 40 处中文 label/枚举选项全部改为语义化 key（manager.kube.field.* / enum.*）；覆盖链完整，渲染不变，硬编码清零。",
  },
  {
    id: 4,
    severity: "低",
    code: "P2",
    category: "日期与数字本地化缺失",
    files: "frontend/admin/.../components/kube/display-fields.ts:7；uni-app MonitorPage.uvue（gib()/percent()）",
    detail: "日期固定用 dayjs().format('YYYY-MM-DD HH:mm:ss')，不随 locale 变化；数值无千分位、百分比、相对时间（如『3 天前』）的本地化处理。",
    impact: "本地化深度不足，非文案缺失。",
    fix: "【已修复】displayTime 用 dayjs.locale() 映射 BCP47 + Intl.DateTimeFormat，日期随语言变化；两端 gib()/percent() 改用 Intl.NumberFormat 加千分位与 locale 小数分隔，均带异常回退。",
  },
  {
    id: 5,
    severity: "提示",
    code: "—",
    category: "6 个疑似未使用 key（实为动态翻译）",
    files: "backend/internal/i18n/assets/zh-CN.json；backend/internal/i18n/i18n.go:44",
    detail: "「迁移到适当的 Pod 安全准入策略」等 6 条 legacy key 静态扫描找不到源文，实为升级评估 note 经 i18n.LocalizeRemovedAPI 对集群运行时返回的文案做动态翻译。",
    impact: "属正常使用，非废弃 key；建议在工具中标注豁免以免误判。",
    fix: "【已标注】verify_i18n.py 新增 DYNAMIC_MESSAGE_KEYS 常量与注释，登记 6 个动态翻译 key 供未来未使用 key 检测豁免（当前脚本无该检测，零行为影响）。",
  },
];

const passed = [
  "4 端语言包（backend / admin / uni-app / taro-app）× 4 语言（zh-CN / en-US / ja-JP / zh-TW）key 集合与占位符完全一致，零重复键、零空值。",
  "en-US 无中文残留、ja-JP / zh-TW 无指定简体中文字词残留；后端所有 other 译文非空。",
  "SQL 译文目标集合跨语言一致、locale 正确、系统名称与主副标题一致；OpenAPI 各语言结构与源文档一致。",
  "前端注册产物 generated.ts/.mjs 与语言目录一致；Proto 自定义校验提示与默认语言包一致。",
  "回退策略正常：Localize() 固定以 zh-CN 兜底（i18n.go:40），未知格式原样返回（:46,:53）。",
];

const rows = [];
// 第1行 标题
rows.push([{ v: "kratos-kube 国际化实现闭环审查 · 问题清单", style: "title" }]);
// 第2行 副标题
rows.push([{ v: "审查 2026-12-16 · 全部修复 2026-12-17　|　5 项国际化问题 + 历史 lint 全部处理　|　make check 全仓 EXIT 0", style: "subtitle" }]);
rows.push([null]);

// 第4行 严重程度汇总小标题
rows.push([{ v: "一、按严重程度的问题汇总", style: "section" }]);
// 第5行 汇总表头
rows.push([
  { v: "序号", style: "th" }, { v: "严重程度", style: "th" }, { v: "优先级", style: "th" },
  { v: "问题类别", style: "th" }, { v: "涉及文件或模块", style: "th" },
  { v: "问题描述", style: "th" }, { v: "影响", style: "th" }, { v: "优先修复建议", style: "th" },
]);
// 第6~10行 问题明细
issues.forEach((it) => {
  rows.push([
    { v: it.id, style: "cellCenter" },
    { v: it.severity, style: it.severity === "中" ? "sevMid" : it.severity === "低" ? "sevLow" : "sevInfo" },
    { v: it.code, style: "cellCenter" },
    { v: it.category, style: "cell" },
    { v: it.files, style: "cell" },
    { v: it.detail, style: "cell" },
    { v: it.impact, style: "cell" },
    { v: it.fix, style: "cell" },
  ]);
});
rows.push([null]);

// 第12行 通过项小标题
rows.push([{ v: "二、通过项（无需处理）", style: "section" }]);
passed.forEach((p, i) => {
  rows.push([{ v: `${i + 1}. ${p}`, style: "bullet" }]);
});
rows.push([null]);

// 结论小标题
rows.push([{ v: "三、结论", style: "section" }]);
rows.push([{ v: "5 项问题已全部修复，国际化闭环完整。资源层（key 一致性、占位符、重复键、译文残留、SQL 与 OpenAPI）本就可靠；本轮补齐了校验脚本盲区（task 中文错误文案）、移动端英文状态硬编码、表单 label 冗余硬编码与日期/数字本地化，并登记动态翻译 key 豁免。所有相关检查通过；未改任何 Go 业务源码。", style: "conclusion" }]);
rows.push([null]);

// 修复完成情况
rows.push([{ v: "四、修复完成情况", style: "section" }]);
const steps = [
  "① P1-1：49 条 task/biz 中文错误文案补齐 4 语言 legacy key，verify_i18n.py 扩展 task 目录 fmt.Errorf 扫描并回归验证。",
  "② P1-2：两端新增 kube.not_ready 并改用 translate()，重新生成 generated 产物。",
  "③ P2-1：forms.ts 中文 label/枚举全部迁为语义化 i18n key，硬编码清零。",
  "④ P2-2：日期改 Intl.DateTimeFormat（随语言变化），数字改 Intl.NumberFormat（千分位 + locale 分隔符），均带回退。",
  "⑤ 提示项：verify_i18n.py 新增 DYNAMIC_MESSAGE_KEYS 豁免清单。验证：i18n-check / frontend check / go test / go vet 全通过。",
];
steps.forEach((s) => rows.push([{ v: s, style: "bullet" }]));

// 历史 lint 清理（承接国际化修复）
rows.push([null]);
rows.push([{ v: "五、历史 lint 清理（承接国际化修复）", style: "section" }]);
const lintSteps = [
  "① ST1005 ×9：Helm / Secret / OpenCost / TLS 等专有名词开头的错误文案，均为 i18n legacy key 源文，统一加 //nolint:staticcheck 豁免（改首字母会破坏 sha256 翻译键），不改文案本身。",
  "② QF1003 / QF1008：cluster_info.go 的 if/else-if 改为 tagged switch；init_test.go 去掉冗余嵌入字段选择器 .Field.DBName → .DBName。",
  "③ SA1019：cluster_connection_test.go 的 NewGone（deprecated）改用 StatusError 字面量（Reason=Gone）构造，保持 IsGone 测试语义（NewResourceExpired 不被 IsGone 识别）。",
  "④ 验证：golangci-lint 0 issues（无上限模式）、go test / go vet / i18n-check 通过，make check 全仓 EXIT 0。改动 8 个 Go 文件，未触碰任何文案源文。",
];
lintSteps.forEach((s) => rows.push([{ v: s, style: "bullet" }]));

export default {
  sheets: [
    {
      name: "审查问题清单",
      rows,
      merges: [
        "A1:H1", "A2:H2",
        "A4:H4",
        "A12:H12", "A13:H13", "A14:H14", "A15:H15", "A16:H16", "A17:H17",
        "A19:H19", "A20:H20",
        "A22:H22", "A23:H23", "A24:H24", "A25:H25", "A26:H26", "A27:H27",
        "A29:H29", "A30:H30", "A31:H31", "A32:H32", "A33:H33",
      ],
      columns: {
        A: 7, B: 11, C: 8, D: 26, E: 40, F: 48, G: 34, H: 42,
      },
      freeze: { rows: 5, cols: 0 },
      filter: "A5:H10",
      conditionalFormats: [
        { range: "B6:B10", op: "==", value: "中", style: { fill: "#FFC7CE", color: "#9C0006", bold: true } },
        { range: "B6:B10", op: "==", value: "低", style: { fill: "#FFEB9C", color: "#9C6500", bold: true } },
        { range: "C6:C10", op: "==", value: "P1", style: { fill: "#FFC7CE", color: "#9C0006", bold: true } },
        { range: "C6:C10", op: "==", value: "P2", style: { fill: "#FFEB9C", color: "#9C6500", bold: true } },
      ],
      styles: {
        title: { bold: true, size: 15, color: "#FFFFFF", fill: "#2F5597", align: "center", valign: "center" },
        subtitle: { size: 10, color: "#404040", fill: "#D9E2F3", align: "center", valign: "center", wrap: true },
        section: { bold: true, size: 12, color: "#FFFFFF", fill: "#4472C4", align: "left", valign: "center" },
        th: { bold: true, color: "#FFFFFF", fill: "#4472C4", align: "center", valign: "center", wrap: true, border: "thin" },
        cell: { align: "left", valign: "top", wrap: true, border: "thin", size: 10 },
        cellCenter: { align: "center", valign: "top", border: "thin", size: 10 },
        sevMid: { align: "center", valign: "top", wrap: true, border: "thin", bold: true, fill: "#FFC7CE", color: "#9C0006", size: 10 },
        sevLow: { align: "center", valign: "top", wrap: true, border: "thin", bold: true, fill: "#FFEB9C", color: "#9C6500", size: 10 },
        sevInfo: { align: "center", valign: "top", wrap: true, border: "thin", bold: true, fill: "#D9E2F3", color: "#2F5597", size: 10 },
        bullet: { align: "left", valign: "center", wrap: true, size: 10, color: "#1A1A1A" },
        conclusion: { align: "left", valign: "center", wrap: true, size: 10, color: "#1A1A1A", fill: "#E2EFDA" },
      },
      rowHeights: { "1": 34, "2": 30, "4": 24, "5": 30, "12": 24, "19": 24, "20": 72, "22": 24 },
    },
  ],
};
