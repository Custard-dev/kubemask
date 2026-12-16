#!/bin/sh
# Use a new directory outside the working tree. CI verifies the signed
# upstream source pins before this build; see SECURITY.md for local use.
set -eu
dest="${1:?pass a new output directory}"
test -z "$(git status --porcelain)" || { echo "Start from a clean Git checkout" >&2; exit 1; }
mkdir "$dest" "$dest/bin"
work="$(mktemp -d "$dest/stage.XXXXXXXX")"
export CGO_ENABLED=0 COPYFILE_DISABLE=1 GOWORK=off GOFLAGS=-mod=readonly
go mod verify
version="$(go run ./cmd/kubemask --version | awk '{print $NF}')"
for os in darwin linux; do
  for arch in arm64 amd64; do
    name="kubemask_${version}_${os}_${arch}"
    echo "Building $os/$arch"
    GOOS="$os" GOARCH="$arch" go build -buildvcs=true -trimpath -ldflags='-s -w' -o "$work/kubemask" ./cmd/kubemask
    tar -czf "$dest/$name.tar.gz" -C "$work" kubemask -C "$PWD" \
      LICENSE README.md CHANGELOG.md SECURITY.md CONTRIBUTING.md examples/input.yaml examples/list.yaml \
      assets/kubemask.svg assets/kubemask.png assets/flow.svg assets/flow.png assets/chat.gif assets/chat.tape
    mv "$work/kubemask" "$dest/bin/$name"
  done
done
rmdir "$work"
go run ./internal/ci verify-dist "$dest" "$version"
(cd "$dest" && shasum -a 256 kubemask_*.tar.gz sbom.cdx.json > checksums.txt)
