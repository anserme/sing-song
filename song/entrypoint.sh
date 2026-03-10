#!/bin/bash
set -e

TEMPLATE_FILE="/app/config.example.json"
CONFIG_FILE="/app/config.json"

# 检查模板文件
[ ! -f "$TEMPLATE_FILE" ] && exit 1

# 检查必需的环境变量
for var in PANEL_TYPE API_HOST API_KEY NODE_ID NODE_TYPE; do
    [ -z "${!var}" ] && exit 1
done

# 设置默认值
LOG_LEVEL="${LOG_LEVEL:-info}"

# tcp brutal 相关默认值
TCP_BRUTAL="${TCP_BRUTAL:-false}"
UP_MBPS="${UP_MBPS:-0}"
DOWN_MBPS="${DOWN_MBPS:-0}"

# 生成配置文件
cp "$TEMPLATE_FILE" "$CONFIG_FILE"
sed -i "s|{{PANEL_TYPE}}|$PANEL_TYPE|g" "$CONFIG_FILE"
sed -i "s|{{API_HOST}}|$API_HOST|g" "$CONFIG_FILE"
sed -i "s|{{API_KEY}}|$API_KEY|g" "$CONFIG_FILE"
sed -i "s|{{NODE_ID}}|$NODE_ID|g" "$CONFIG_FILE"
sed -i "s|{{NODE_TYPE}}|$NODE_TYPE|g" "$CONFIG_FILE"
sed -i "s|{{LOG_LEVEL}}|$LOG_LEVEL|g" "$CONFIG_FILE"
sed -i "s|{{PROXY_PROTOCOL}}|$PROXY_PROTOCOL|g" "$CONFIG_FILE"

# 👇 新增：tcp brutal 三连
sed -i "s|{{TCP_BRUTAL}}|$TCP_BRUTAL|g" "$CONFIG_FILE"
sed -i "s|{{UP_MBPS}}|$UP_MBPS|g" "$CONFIG_FILE"
sed -i "s|{{DOWN_MBPS}}|$DOWN_MBPS|g" "$CONFIG_FILE"

# 创建日志目录
mkdir -p /app/song

# 启动程序
exec /app/sing-song song -c "$CONFIG_FILE"