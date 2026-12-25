#!/usr/bin/env python3
"""发布前只读校验国际化语言包及其生成产物。"""

from __future__ import annotations

import argparse
import json
import re
import sys
import subprocess
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
ROOT = SCRIPT_DIR.parent
sys.path.insert(0, str(SCRIPT_DIR))

from generate_locale_drafts import SQL_DIR, i18n_record, parse_primary_i18n_sources, parse_sql_values  # noqa: E402
from sync_locales import (  # noqa: E402
    DEFAULT_LOCALE,
    LOCALE_DIRECTORIES,
    legacy_message_key,
    locale_files,
    validate_locale_sets,
)


LOCALE_PATTERN = re.compile(r"^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$")
SQL_FILE_PATTERN = re.compile(r"^i18n\.(?P<locale>[^.]+)\.up\.sql$")
OPENAPI_LOCALIZED_FIELD_PATTERN = re.compile(
    r"^(?P<indent>\s*)(?P<field>description|summary|title):(?:\s.*)?$"
)
OPENAPI_REQUIRED_MARKERS = ("openapi:", "info:", "paths:", "components:", "tags:")
OPENAPI_CJK_PATTERN = re.compile(r"[一-龥]")
OPENAPI_JA_UNTRANSLATED_TERMS = ("出库", "入库", "集群", "数据源", "资源", "节点", "命名空间", "监控", "变更", "凭据", "触发", "确认", "时")
TRADITIONAL_UNTRANSLATED_TERMS = ("首页", "集群", "资源", "节点", "状态", "监控", "变更", "凭据", "数据源", "命名空间")
SQL_SOURCE_LOCALE = "zh-CN"
PLATFORM_IDS = (1120, 1200, 1210)
SOURCE_LOCALE = DEFAULT_LOCALE

# 升级评估说明文案由集群运行时返回，经 i18n.LocalizeRemovedAPI 按源文动态翻译，
# 代码中不存在字面量引用。若未来新增“未使用 key”检测，须将以下键列入豁免，避免误判为废弃。
DYNAMIC_MESSAGE_KEYS = frozenset({
    "legacy.error.28cca17da0cbf498",
    "legacy.error.46f7cc0eca6be676",
    "legacy.error.5c47fd04ec8ebfc4",
    "legacy.error.8b7639ce5b3b11c7",
    "legacy.error.d06dc7e221700107",
    "legacy.error.d3040735a5273f0b",
})


class VerificationError(ValueError):
    """表示一个国际化校验项失败。"""


def parse_locales(value: str) -> list[str]:
    """解析并去重命令行传入的目标语言。"""
    locales: list[str] = []
    for item in value.split(","):
        locale = item.strip()
        if not locale:
            continue
        if not LOCALE_PATTERN.fullmatch(locale):
            raise VerificationError(f"语言代码不是有效的 BCP 47 代码: {locale}")
        if locale not in locales:
            locales.append(locale)
    if not locales:
        raise VerificationError("目标语言列表不能为空")
    return locales


def parse_sql_records(path: Path) -> list[tuple[str, int, str, str]]:
    """读取并校验一个 i18n SQL 文件中的翻译记录。"""
    records: list[tuple[str, int, str, str]] = []
    for line_number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
        if not re.match(r"INSERT(?: IGNORE)? INTO `base_i18n`", line):
            continue
        record = i18n_record(line)
        if not record or not record[3]:
            raise VerificationError(f"{path}:{line_number} 的 base_i18n 翻译记录无效")
        records.append(record)
    if not records:
        raise VerificationError(f"SQL 文件没有 base_i18n 翻译记录: {path}")
    return records


def verify_language_bundles() -> list[str]:
    """校验语言集合、语言键、占位符和前端注册生成物。"""
    file_sets = {name: locale_files(directory) for name, directory in LOCALE_DIRECTORIES.items()}
    locales = validate_locale_sets(file_sets)
    for files in file_sets.values():
        for locale, path in files.items():
            if locale not in {"en-US", "ja-JP", "zh-TW"}:
                continue
            messages = json.loads(path.read_text(encoding="utf-8"))
            terms = OPENAPI_JA_UNTRANSLATED_TERMS if locale == "ja-JP" else TRADITIONAL_UNTRANSLATED_TERMS
            for key, message in messages.items():
                value = message if isinstance(message, str) else message.get("other", "")
                if (locale == "en-US" and OPENAPI_CJK_PATTERN.search(value)) or (
                    locale != "en-US" and any(term in value for term in terms)
                ):
                    raise VerificationError(f"语言包存在未翻译文案: {path}: {key}")
    for terminal in ("admin", "uni-app", "taro-app"):
        script = ROOT / "frontend" / terminal / "scripts/sync-locales.mjs"
        result = subprocess.run(["node", str(script)], cwd=ROOT, capture_output=True, text=True)
        if result.returncode != 0:
            raise VerificationError(f"前端语言注册生成物校验失败: {script}: {result.stderr.strip() or result.stdout.strip()}")
    verify_code_references()
    verify_mobile_views()
    return locales


def verify_mobile_views() -> None:
    """校验移动端运行时翻译命名空间、菜单视图键与实际页面的对应关系。"""
    expected = {"HOME": "pages/kube/home/index"}
    for line in (SQL_DIR / "default_data.up.sql").read_text(encoding="utf-8").splitlines():
        if "`base_menu`" not in line or "'app/manager/" not in line:
            continue
        values = parse_sql_values(line)
        if not values or len(values) < 8 or not values[3] or not values[7]:
            raise VerificationError("移动端菜单缺少路径或元数据")
        view_key = json.loads(values[7])["app"]["view_key"]
        expected[view_key] = "pages/kube/" + values[3].removeprefix("app/manager/") + "/index"
    for terminal, entry, suffix in [("uni-app", "index.mjs", ".uvue"), ("taro-app", "index.ts", ".tsx")]:
        src = ROOT / "frontend" / terminal / "packages/modules/manager/src"
        text = (src / entry).read_text(encoding="utf-8")
        module = re.search(r'''^\s*name:\s*['"]([^'"]+)['"]''', text, re.MULTILINE)
        if not module or module[1].split("/")[-1].split("-")[-1] != "kube":
            raise VerificationError(f"{src / entry} 的运行时模块名无法注册 kube.* 语言键")
        views = dict(re.findall(r'''\b(HOME|\w+):\s*['"](pages/kube/[^'"]+)['"]''', text))
        if views != expected:
            raise VerificationError(f"{terminal} 移动端菜单和视图不匹配: {views.items() ^ expected.items()}")
        messages = json.loads((src / "locales" / f"{DEFAULT_LOCALE}.json").read_text(encoding="utf-8"))
        for route in views.values():
            if not (src / "views" / (route + suffix)).is_file() or not messages.get(f"kube.{Path(route).parent.name}"):
                raise VerificationError(f"{terminal} 页面或标题词条缺失: {route}")


def verify_code_references() -> None:
    """检查业务代码直接引用的语言键和固定业务错误是否有词条。"""
    missing: list[str] = []
    for name, directory in LOCALE_DIRECTORIES.items():
        messages = json.loads((directory / f"{DEFAULT_LOCALE}.json").read_text(encoding="utf-8"))
        if name == "backend":
            for path in (ROOT / "backend/internal").rglob("*.go"):
                if path.relative_to(ROOT / "backend/internal").parts[0] not in {"biz", "task"}:
                    continue
                if path.name.endswith("_test.go"):
                    continue
                text = path.read_text(encoding="utf-8")
                prefixes = [
                    r'errorsx\.(?:InvalidArgument|Unauthenticated|PermissionDenied|ResourceNotFound|Conflict|RateLimited|Internal)\(',
                    r'i18n\.Localize\(\w+,', r'\bMessage:', r'\.Message\s*=', r'\["error_message"\]\s*=',
                    r'"error_message":', r'\bstatus, message\s*:?=\s*\d+,',
                ]
                # task 目录中的固定中文错误文案经 i18n.Localize(ctx, err.Error()) 对外翻译，
                # 必须与 biz 层一样纳入 legacy key 覆盖检查，避免硬编码文案成为校验盲区。
                if path.relative_to(ROOT / "backend/internal").parts[0] == "task":
                    prefixes.append(r'fmt\.Errorf\(')
                elif path.name in {"manifest_operation.go", "application_manifest.go", "condition.go"}:
                    prefixes.append(r'fmt\.Errorf\(')
                for match in re.finditer(r'(?:' + '|'.join(prefixes) + r')\s*"([^"\n]+)"', text):
                    source = match.group(1)
                    if not OPENAPI_CJK_PATTERN.search(source):
                        continue
                    key = legacy_message_key(source)
                    if messages.get(key, {}).get("other") != source:
                        missing.append(f"{path.relative_to(ROOT)}: {source}")
            continue
        for path in directory.parent.rglob("*"):
            if path.suffix not in {".ts", ".tsx", ".vue", ".uvue"} or any(
                part in {"rpc", "locales"} for part in path.relative_to(directory.parent).parts
            ):
                continue
            text = path.read_text(encoding="utf-8")
            for line_number, line in enumerate(text.splitlines(), 1):
                keys = re.findall(r'''['"]((?:manager|kube)\.[\w.]+)['"]''', line)
                if name.startswith("admin-"):
                    if 't(`manager.kube.application.${key}`)' in text:
                        keys.extend("manager.kube.application." + key for key in re.findall(r'''\blabel\(\s*['"](\w+)['"]''', line))
                    for fields in re.findall(r'''\bfields:\s*\[([\w'",\s]+)\]''', line):
                        keys.extend("manager.kube.field." + key for key in re.findall(r'''['"](\w+)['"]''', fields))
                    if path.name == "enums.ts" and "const values:" in line:
                        for group, maximum in re.findall(r'(\w+):\s*(\d+)', line):
                            keys.extend(f"manager.kube.enum.{group}.{index}" for index in range(int(maximum) + 1))
                else:
                    keys.extend("kube." + key for key in re.findall(r'''\btranslate\(\s*['"](\w+)['"]''', line))
                for key in keys:
                    if not messages.get(key):
                        missing.append(f"{path.relative_to(ROOT)}:{line_number}: {key}")
    if missing:
        raise VerificationError("业务代码缺少国际化词条: " + "; ".join(missing))


def verify_sql(locales: list[str], source_locale: str, sql_locales: list[str]) -> None:
    """校验每个迁移目录中的语言 SQL 文件集合和翻译主键集合。"""
    # 源语言中文由 default_data.up.sql 承载，不要求独立的 zh-CN 翻译 SQL。
    expected_locales = set(sql_locales)
    migration_root = ROOT / "backend/migration/assets"
    groups: dict[Path, dict[str, Path]] = {}
    for path in migration_root.glob("*/mysql/i18n.*.up.sql"):
        match = SQL_FILE_PATTERN.fullmatch(path.name)
        if match is None or not LOCALE_PATTERN.fullmatch(match.group("locale")):
            raise VerificationError(f"SQL 文件名不是 i18n.<locale>.up.sql: {path}")
        groups.setdefault(path.parent, {})[match.group("locale")] = path

    if SQL_DIR not in groups:
        raise VerificationError(f"缺少国际化初始化脚本: {SQL_DIR}")

    covered_locales: set[str] = set()
    covered_keys: set[tuple[str, int]] = set()
    for directory, files in sorted(groups.items(), key=lambda item: str(item[0])):
        actual_locales = set(files)
        extra = sorted(actual_locales - expected_locales)
        if extra:
            raise VerificationError(f"{directory} 包含未注册语言 SQL: {', '.join(extra)}")
        covered_locales.update(actual_locales)

        reference_locale = SQL_SOURCE_LOCALE if SQL_SOURCE_LOCALE in files else sorted(files)[0]
        reference_records = parse_sql_records(files[reference_locale])
        reference_keys = {(item[0], item[1]) for item in reference_records}
        covered_keys.update(reference_keys)
        if len(reference_keys) != len(reference_records):
            raise VerificationError(f"SQL 翻译记录重复: {files[reference_locale]}")
        default_data = directory / "default_data.up.sql"
        if default_data.exists() and source_locale in files:
            source_names = {(key, target_id): name for key, target_id, _, name in parse_sql_records(files[source_locale])}
            sources = parse_primary_i18n_sources(default_data)
            updates = directory / "default_data_update.up.sql"
            if updates.exists():
                sources.update(parse_primary_i18n_sources(updates))
                text = updates.read_text(encoding="utf-8")
                for value, target_id in re.findall(r"UPDATE `base_config` SET `value` = '((?:''|[^'])*)'.*? WHERE `id` = (\d+)", text):
                    key = ("base_config.value", int(target_id))
                    if key in source_names or key[1] in PLATFORM_IDS:
                        sources[key] = value.replace("''", "'")
            if directory == SQL_DIR:
                for target_id in PLATFORM_IDS:
                    if not sources.get(("base_config.value", target_id)):
                        raise VerificationError(f"{updates} 缺少平台标题: {target_id}")
            for key, value in sources.items():
                if value and source_names.get(key) != value:
                    raise VerificationError(f"{files[source_locale]} 缺少或存在不一致的源译文: {key}")
        for locale, path in sorted(files.items()):
            records = parse_sql_records(path)
            keys = {(item[0], item[1]) for item in records}
            if len(keys) != len(records):
                raise VerificationError(f"SQL 翻译记录重复: {path}")
            if directory == SQL_DIR:
                titles = [value for key, target_id, _, value in records if key == "base_config.value" and target_id in PLATFORM_IDS]
                if len(titles) != len(PLATFORM_IDS) or len(set(titles)) != 1:
                    raise VerificationError(f"{path} 系统名称和移动端主副标题缺失或不一致")
            if keys != reference_keys:
                missing_keys = sorted(reference_keys - keys)
                extra_keys = sorted(keys - reference_keys)
                raise VerificationError(
                    f"{path} 与 {files[reference_locale]} 的翻译目标集合不一致: "
                    f"缺少 {missing_keys[:5]}，多出 {extra_keys[:5]}"
                )
            invalid_locales = sorted({item[2] for item in records if item[2] != locale})
            if invalid_locales:
                raise VerificationError(f"{path} 包含错误的 locale: {', '.join(invalid_locales)}")

    missing_locales = sorted(expected_locales - covered_locales)
    if missing_locales:
        raise VerificationError(f"迁移目录缺少当前语言的 SQL 翻译: {', '.join(missing_locales)}")

    default_translatable_keys: set[tuple[str, int]] = set()
    for default_data in migration_root.glob("*/mysql/default_data.up.sql"):
        default_translatable_keys.update(
            (target_key, target_id)
            for (target_key, target_id), value in parse_primary_i18n_sources(default_data).items()
            if target_key != "base_config.value" and value
        )
    missing_translations = sorted(default_translatable_keys - covered_keys)
    if missing_translations:
        raise VerificationError(
            "默认数据缺少国际化 SQL 翻译: "
            + ", ".join(f"({target_key}, {target_id})" for target_key, target_id in missing_translations)
        )


def normalized_openapi(text: str) -> tuple[str, ...]:
    """屏蔽可翻译字段值，保留 OpenAPI 契约结构和非翻译内容。"""
    normalized: list[str] = []
    for line in text.splitlines():
        match = OPENAPI_LOCALIZED_FIELD_PATTERN.fullmatch(line)
        if match:
            normalized.append(f"{match.group('indent')}{match.group('field')}: <localized>")
        else:
            normalized.append(line)
    return tuple(normalized)


def verify_openapi(target_locales: list[str]) -> None:
    """校验 OpenAPI 源文档和各语言文档的契约结构一致。"""
    output_dir = ROOT / "backend/internal/openapi/assets"
    source_path = output_dir / "openapi.yaml"
    source_text = source_path.read_text(encoding="utf-8")
    if any(marker not in source_text for marker in OPENAPI_REQUIRED_MARKERS):
        raise VerificationError(f"OpenAPI 源文档缺少必要结构: {source_path}")
    source_shape = normalized_openapi(source_text)
    for locale in target_locales:
        path = output_dir / f"openapi.{locale}.yaml"
        if not path.exists():
            raise VerificationError(f"缺少 OpenAPI {locale} 文档: {path}")
        text = path.read_text(encoding="utf-8")
        if any(marker not in text for marker in OPENAPI_REQUIRED_MARKERS):
            raise VerificationError(f"OpenAPI {locale} 文档缺少必要结构: {path}")
        if normalized_openapi(text) != source_shape:
            raise VerificationError(
                f"OpenAPI {locale} 文档与源文档结构不一致，请执行 make i18n-openapi: {path}"
            )
        localized_fields = [
            line
            for line in text.splitlines()
            if OPENAPI_LOCALIZED_FIELD_PATTERN.fullmatch(line)
        ]
        if locale == "en-US":
            residual = [line.strip() for line in localized_fields if OPENAPI_CJK_PATTERN.search(line)]
            if residual:
                raise VerificationError(
                    f"OpenAPI {locale} 文案仍包含中文，请补充本地化术语: {path}: {residual[:3]}"
                )
        if locale in {"ja-JP", "zh-TW"}:
            terms = OPENAPI_JA_UNTRANSLATED_TERMS if locale == "ja-JP" else TRADITIONAL_UNTRANSLATED_TERMS
            residual = [
                line.strip()
                for line in localized_fields
                if any(term in line for term in terms)
            ]
            if residual:
                raise VerificationError(
                    f"OpenAPI {locale} 文案仍包含简体中文术语，请补充本地化术语: {path}: {residual[:3]}"
                )


def main() -> int:
    """执行全部国际化发布前校验。"""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-locale", default=SOURCE_LOCALE, help="语言包主语言")
    parser.add_argument("--locales", default="en-US,zh-TW,ja-JP", help="OpenAPI 目标语言")
    args = parser.parse_args()

    try:
        target_locales = parse_locales(args.locales)
        target_locales = [locale for locale in target_locales if locale != args.source_locale]
    except VerificationError as error:
        print(f"国际化发布校验失败: {error}", file=sys.stderr)
        return 1

    errors: list[str] = []
    locales: list[str] | None = None
    try:
        locales = verify_language_bundles()
    except (OSError, json.JSONDecodeError, VerificationError, ValueError) as error:
        errors.append(f"语言包: {error}")

    if locales is not None:
        if args.source_locale not in locales:
            errors.append(f"语言包: 缺少主语言 {args.source_locale}")
        try:
            verify_sql(locales, SOURCE_LOCALE, target_locales)
        except (OSError, json.JSONDecodeError, VerificationError, ValueError) as error:
            errors.append(f"SQL: {error}")

    try:
        verify_openapi(target_locales)
    except (OSError, json.JSONDecodeError, VerificationError, ValueError) as error:
        errors.append(f"OpenAPI: {error}")

    if errors:
        print("国际化发布校验失败:", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        return 1

    assert locales is not None

    print(
        "国际化发布校验通过："
        f"语言包({len(locales)})、SQL({len(set(locales) - {SOURCE_LOCALE})}种目标语言)、"
        f"OpenAPI({len(target_locales)}种目标语言)"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
