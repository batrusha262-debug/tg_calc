#!/usr/bin/env bash
set -euo pipefail

host=${1:-}
if [[ ! "$host" =~ ^[a-z0-9][a-z0-9.-]*[.][a-z]{2,}$ ]]; then
  echo 'Укажите домен без https:// и пути, например my-project.vercel.app' >&2
  exit 1
fi
root=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -f "$tmp/expense.cherri" "$tmp/expense_unsigned.shortcut"; rmdir "$tmp"' EXIT
sed "s/FAMILY_HOST/$host/g" "$root/expense.cherri" > "$tmp/expense.cherri"
(
  cd "$tmp"
  cherri expense.cherri --no-ansi --skip-sign -o=expense.shortcut
)
test -s "$tmp/expense_unsigned.shortcut"
if [[ ${2:-} == --unsigned ]]; then
  cp "$tmp/expense_unsigned.shortcut" "$root/expense_unsigned.shortcut"
else
  shortcuts sign --mode anyone --input "$tmp/expense_unsigned.shortcut" --output "$root/Расход.shortcut"
fi
