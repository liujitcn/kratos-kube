#!/bin/sh
set -eu

data_directory="${KRATOS_DATA_DIRECTORY:-/app/data}"
web_seed_directory="${KRATOS_WEB_SEED_DIRECTORY:-/opt/kratos/web}"
web_directory="${KRATOS_WEB_DIRECTORY:-/app/web}"
config_seed_directory="${KRATOS_CONFIG_SEED_DIRECTORY:-/opt/kratos/configs}"
config_directory="${KRATOS_CONFIG_DIRECTORY:-/app/configs}"

mkdir -p "$data_directory" "$web_directory"
if [ -d "$web_seed_directory" ]; then
  cp -R "$web_seed_directory"/. "$web_directory"/
fi

mkdir -p "$config_directory"
if [ -d "$config_seed_directory" ] && [ -w "$config_directory" ]; then
  # 部分平台的 cp -n 跳过已有文件时也会返回失败。
  for config in "$config_seed_directory"/*.yaml; do
    [ -f "$config" ] || continue
    target="$config_directory/${config##*/}"
    if [ ! -e "$target" ] && [ ! -L "$target" ]; then
      cp -n "$config" "$target"
    fi
  done
fi

exec "$@"
