#!/bin/sh
# Build the four Homebrew archives from a clean checkout. Use a new directory.
set -eu
dest="${1:?pass a new output directory}"
mkdir "$dest"
work="$(mktemp -d "$dest/stage.XXXXXXXX")"
export CGO_ENABLED=0 COPYFILE_DISABLE=1
version="$(go run ./cmd/kubemask --version | awk '{print $NF}')"
for os in darwin linux; do
  for arch in arm64 amd64; do
    echo "Building $os/$arch"
    GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$work/kubemask" ./cmd/kubemask
    tar -czf "$dest/kubemask_${version}_${os}_${arch}.tar.gz" -C "$work" \
      kubemask -C "$PWD" LICENSE README.md SECURITY.md CONTRIBUTING.md examples/input.yaml assets/kubemask.svg assets/kubemask.png
  done
done
unlink "$work/kubemask"
rmdir "$work"
(cd "$dest" && shasum -a 256 kubemask_*.tar.gz > checksums.txt)
