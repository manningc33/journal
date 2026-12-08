#!/bin/sh
# PostToolUse hook: format the edited file if it is Go. Never blocks the edit.
command -v jq >/dev/null 2>&1 || exit 0
command -v golangci-lint >/dev/null 2>&1 || exit 0

file=$(jq -r '.tool_input.file_path // empty')
case "$file" in
  *.go) [ -f "$file" ] && golangci-lint fmt "$file" >/dev/null 2>&1 ;;
esac
exit 0
