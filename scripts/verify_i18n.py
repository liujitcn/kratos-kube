#!/usr/bin/env python3
"""发布前只读校验国际化语言包及其生成产物。"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
import subprocess
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
ROOT = SCRIPT_DIR.parent
sys.path.insert(0, str(SCRIPT_DIR))

from generate_locale_drafts import i18n_record, parse_primary_i18n_sources  # noqa: E402
from sync_locales import (  # noqa: E402
    DEFAULT_LOCALE,
    LOCALE_DIRECTORIES,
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
SOURCE_LOCALE = DEFAULT_LOCALE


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
    return locales


def verify_code_references() -> None:
    """检查业务代码直接引用的语言键和固定业务错误是否有词条。"""
    missing: list[str] = []
    for name, directory in LOCALE_DIRECTORIES.items():
        messages = json.loads((directory / f"{DEFAULT_LOCALE}.json").read_text(encoding="utf-8"))
        if name == "backend":
            for path in (ROOT / "backend/internal/biz").rglob("*.go"):
                if path.name.endswith("_test.go"):
                    continue
                text = path.read_text(encoding="utf-8")
                for match in re.finditer(r'(?:errorsx\.(?:InvalidArgument|Unauthenticated|PermissionDenied|ResourceNotFound|Conflict|RateLimited|Internal)\(|i18n\.Localize\(ctx,\s*)"([^"\n]+)"', text):
                    source = match.group(1)
                    if not OPENAPI_CJK_PATTERN.search(source):
                        continue
                    key = "legacy.error." + hashlib.sha256(source.encode()).hexdigest()[:16]
                    if key not in messages:
                        missing.append(f"{path.relative_to(ROOT)}: {source}")
            continue
        for path in directory.parent.rglob("*"):
            if path.suffix not in {".ts", ".tsx", ".vue", ".uvue"} or any(
                part in {"rpc", "locales"} for part in path.relative_to(directory.parent).parts
            ):
                continue
            for line_number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                for match in re.finditer(r"\b(t|translate)\(\s*['\"]([^'\"]+)['\"]\s*\)", line):
                    method, key = match.groups()
                    if method == "translate" and not name.startswith("admin-"):
                        key = f"kube.{key}"
                    if key.startswith(("manager.", "kube.")) and key not in messages:
                        missing.append(f"{path.relative_to(ROOT)}:{line_number}: {key}")
    if missing:
        raise VerificationError("业务代码缺少国际化词条: " + "; ".join(missing))


def verify_sql(locales: list[str], source_locale: str) -> None:
    """校验每个迁移目录中的语言 SQL 文件集合和翻译主键集合。"""
    expected_locales = set(locales) | {source_locale}
    migration_root = ROOT / "backend/migration/assets"
    groups: dict[Path, dict[str, Path]] = {}
    for path in migration_root.glob("*/mysql/i18n.*.up.sql"):
        match = SQL_FILE_PATTERN.fullmatch(path.name)
        if match is None or not LOCALE_PATTERN.fullmatch(match.group("locale")):
            raise VerificationError(f"SQL 文件名不是 i18n.<locale>.up.sql: {path}")
        groups.setdefault(path.parent, {})[match.group("locale")] = path

    if not groups:
        return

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
            for key, value in parse_primary_i18n_sources(default_data).items():
                if key[0] != "base_config.value" and value and source_names.get(key) != value:
                    raise VerificationError(f"{files[source_locale]} 缺少或存在不一致的源译文: {key}")
        for locale, path in sorted(files.items()):
            records = parse_sql_records(path)
            keys = {(item[0], item[1]) for item in records}
            if len(keys) != len(records):
                raise VerificationError(f"SQL 翻译记录重复: {path}")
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
            verify_sql(locales, SOURCE_LOCALE)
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
