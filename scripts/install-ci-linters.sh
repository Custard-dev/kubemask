#!/bin/bash
# CI runs on x86-64 Ubuntu. Keep these tools out of the application module.
set -euo pipefail

bin=$(mktemp -d "${RUNNER_TEMP:?}/lint.XXXXXXXX")
install_tool() {
  local asset=$1 digest=$2 member=$3
  local archive="$bin/tool.tar.gz" target="$bin/${member##*/}"
  curl --proto '=https' --fail --silent --show-error --location --retry 3 \
    "https://github.com/$asset" -o "$archive"
  echo "$digest  $archive" | sha256sum -c -
  tar -xOzf "$archive" "$member" > "$target"
  chmod +x "$target"
}

install_tool golangci/golangci-lint/releases/download/v2.16.0/golangci-lint-2.16.0-linux-amd64.tar.gz \
  9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758 \
  golangci-lint-2.16.0-linux-amd64/golangci-lint
install_tool rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_linux_amd64.tar.gz \
  8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8 actionlint
install_tool koalaman/shellcheck/releases/download/v0.12.0/shellcheck-v0.12.0.linux.x86_64.tar.gz \
  11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e \
  shellcheck-v0.12.0/shellcheck
install_tool astral-sh/ruff/releases/download/0.17.7/ruff-x86_64-unknown-linux-gnu.tar.gz \
  1dedddb9cf7cf14b1e15192a5b8fc916a0fcab9517ada3a1a861f9cbcdd3a3cf \
  ruff-x86_64-unknown-linux-gnu/ruff
install_tool zizmorcore/zizmor/releases/download/v1.33.1/zizmor-x86_64-unknown-linux-gnu.tar.gz \
  3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43 zizmor

echo "$bin" >> "${GITHUB_PATH:?}"
