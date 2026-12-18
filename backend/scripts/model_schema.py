"""将设计表中的默认值、时间精度和检查约束补充到 GORM 生成模型。"""

import re
from pathlib import Path

BACKEND = Path(__file__).resolve().parents[1]
SCHEMA = BACKEND.parent / "docs/database/schema.mysql.sql"
MODELS = BACKEND / "internal/data/gen/models"

if not SCHEMA.exists():
    print(f"未找到设计表文件 {SCHEMA}，跳过约束同步")
    raise SystemExit(0)

for table, definition in re.findall(r"CREATE TABLE `([^`]+)` \(\n(.*?)\n\) ENGINE=", SCHEMA.read_text(), re.S):
    model = MODELS / f"{table}.gen.go"
    if not model.exists():
        continue
    columns = dict(re.findall(r"^\s+`([^`]+)` (.*)$", definition, re.M))
    constraints = re.findall(r"CONSTRAINT `([^`]+)` CHECK \((.*)\),?$", definition, re.M)
    # GORM 每个字段只能声明一个 check 标签，按设计表字段顺序分配表级约束。
    checks = dict(zip(columns, constraints))
    if len(checks) != len(constraints):
        raise ValueError(f"{table} 检查约束数量超过字段数量")
    unique_indexes = {}
    for index, fields in re.findall(r"UNIQUE KEY `([^`]+)` \(([^)]+)\)", definition):
        for position, field in enumerate(re.findall(r"`([^`]+)`", fields), 1):
            unique_indexes.setdefault(field, []).append(f"uniqueIndex:{index},priority:{position}")
    seen = set()

    def schema_tag(match):
        column, tag = match.groups()
        specification = columns[column]
        seen.add(column)
        tag = re.sub(r";(?:default|check):[^;\"]*", "", tag)
        default = re.search(r"\bDEFAULT (NULL|''|CURRENT_TIMESTAMP\(3\)|\d+)(?=\s|,|$)", specification)
        if default and default[1] != "NULL":
            tag += ";default:" + default[1]
        if specification.startswith("datetime(3)"):
            tag = re.sub(r";type:[^;\"]*", "", tag) + ";type:datetime(3)"
        for index_tag in unique_indexes.get(column, []):
            if index_tag not in tag.split(";"):
                tag += ";" + index_tag
        if column in checks:
            name, expression = checks[column]
            tag += f";check:{name},{expression.replace('`', '')}"
        return f'gorm:"column:{column}{tag}"'

    text = re.sub(r'gorm:"column:([^;\"]+)([^\"]*)"', schema_tag, model.read_text())
    if seen != columns.keys():
        raise ValueError(f"{table} 模型字段与设计表不一致: {columns.keys() - seen}")
    model.write_text(text)
