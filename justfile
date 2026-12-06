# Build, check and release tasks. `just` lists them.

set shell := ["bash", "-euo", "pipefail", "-c"]

repo := "github.com/benweidig/tilepress"
description := "EPUB optimizer for the CrossInk firmware on a BOOX Picco"
# Name and email for the Debian package and the PKGBUILD
maintainer := "Ben Weidig <ben+tilepress@netzgut.net>"
# Releases are made from this branch
branch := "main"
# Release targets as GOOS/GOARCH
platforms := "darwin/amd64 darwin/arm64 linux/amd64 linux/arm64"

# The version of a local build: the latest tag and the commits since, or the default in main.go
dev_version := `git describe --tags --match 'v[0-9]*' --dirty 2>/dev/null | sed 's/^v//' || true`
ldflags := if dev_version == "" { "" } else { "-X main.version=" + dev_version }

# List the recipes
default:
    @just --list

# Build ./tilepress
build:
    go build -ldflags '{{ldflags}}' -o tilepress ./cmd/tilepress

# Install tilepress into GOBIN
install:
    go install -ldflags '{{ldflags}}' ./cmd/tilepress

# Format the code
fmt:
    gofmt -w cmd internal tools

# Fail on unformatted code
fmt-check:
    @files=$(gofmt -l cmd internal tools); [[ -z "$files" ]] || { echo "not formatted:"; echo "$files"; exit 1; }

# Vet the code
vet:
    go vet ./...

# Run staticcheck if it is installed
staticcheck:
    @if command -v staticcheck >/dev/null; then staticcheck ./...; \
     else echo "staticcheck not found, skipped (go install honnef.co/go/tools/cmd/staticcheck@latest)"; fi

# Run the tests; extra arguments go to go test
test *args:
    go test {{args}} ./...

# Run the tests with the race detector
test-race:
    go test -race ./...

# Everything CI checks
verify: fmt-check vet staticcheck test
    go build ./...

# Decode tilepress output with CrossInk's firmware code, in Docker
firmware-check crossink="/workspace/crossink":
    tools/firmware-check/run.sh {{crossink}}

# Remove build output
clean:
    go clean
    rm -rf tilepress dist/ build/

# Build the release files for VERSION (e.g. 0.1.0) into dist/; the release workflow runs this
dist version: clean
    #!/usr/bin/env bash
    set -euo pipefail
    fail() { echo "error: $*" >&2; exit 1; }
    [[ "{{version}}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "version must look like 1.2.3"
    [[ "{{maintainer}}" != "NAME <EMAIL>" ]] || fail "set maintainer in the justfile"
    command -v dpkg-deb >/dev/null || fail "dpkg-deb not found"

    name="tilepress-{{version}}"
    stage="build/$name"
    mkdir -p "$stage" dist
    cp README.md CHANGELOG.md LICENSE NOTICE "$stage"/
    render() {
        sed "s|REPO|{{repo}}|g; s|DESCRIPTION|{{description}}|g; s|MAINTAINER|{{maintainer}}|g; s|FORMULA_VERSION|{{version}}|g; s|PKG_VERSION|{{version}}|g; s|PKG_NAME|$2|g" "$1"
    }

    for platform in {{platforms}}; do
        os=${platform%/*} arch=${platform#*/}
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
            -ldflags "-s -w -X main.version={{version}}" -o "$stage/tilepress" ./cmd/tilepress
        tar -czf "dist/${name}_${os}_${arch}.tar.gz" -C build "$name"

        if [[ $os == linux ]]; then
            deb="build/deb-$arch"
            mkdir -p "$deb/DEBIAN" "$deb/usr/bin" "$deb/usr/share/doc/tilepress"
            cp "$stage/tilepress" "$deb/usr/bin/"
            cp LICENSE NOTICE "$deb/usr/share/doc/tilepress/"
            render packaging/deb-control-template tilepress | sed "s|ARCH|$arch|" > "$deb/DEBIAN/control"
            dpkg-deb --root-owner-group --build "$deb" "dist/${name}_linux_${arch}.deb" >/dev/null
        fi
        rm "$stage/tilepress"
    done

    sum() { sha256sum "dist/${name}_$1.tar.gz" | cut -d' ' -f1; }
    render packaging/formula-template.rb tilepress \
        | sed "s/SHA256_DARWIN_AMD64/$(sum darwin_amd64)/; s/SHA256_DARWIN_ARM64/$(sum darwin_arm64)/" > dist/tilepress.rb
    render packaging/pkgbuild-template tilepress-bin \
        | sed "s/SHA256_AMD64/$(sum linux_amd64)/; s/SHA256_ARM64/$(sum linux_arm64)/" > dist/PKGBUILD
    (cd dist && sha256sum -- * > SHA256SUMS)
    ls -1 dist

# Print the CHANGELOG.md section of VERSION (e.g. 0.1.0); the release workflow uses it as release notes
changelog version:
    #!/usr/bin/env bash
    set -euo pipefail
    # The section runs from its heading to the next version heading. Link definitions at the end
    # of the file are left out, and so are the blank lines around the section.
    notes=$(awk -v heading="## [{{version}}]" '
        /^## \[/ { if (found) exit; if (index($0, heading) == 1) { found = 1; next } }
        found && !/^\[[^]]+\]: / { print }
    ' CHANGELOG.md | sed -e '/./,$!d' | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}')
    [[ -n "$notes" ]] || { echo "error: CHANGELOG.md has no entry for {{version}}" >&2; exit 1; }
    printf '%s\n' "$notes"

# Tag VERSION (e.g. 0.1.0) and push the tag after asking; the release workflow builds and publishes it
release version:
    #!/usr/bin/env bash
    set -euo pipefail
    fail() { echo "error: $*" >&2; exit 1; }
    tag="v{{version}}"

    [[ "{{version}}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "version must look like 1.2.3"
    [[ -z "$(git status --porcelain)" ]] || fail "the working tree has uncommitted changes"
    [[ "$(git branch --show-current)" == "{{branch}}" ]] || fail "releases are made from {{branch}}"
    git fetch -q origin
    [[ "$(git rev-parse HEAD)" == "$(git rev-parse "origin/{{branch}}")" ]] \
        || fail "{{branch}} isn't the same as origin/{{branch}}; push or pull first"
    ! git rev-parse -q --verify "refs/tags/$tag" >/dev/null || fail "tag $tag exists"
    ! git ls-remote --exit-code --tags origin "$tag" >/dev/null || fail "tag $tag exists on origin"
    just changelog {{version}} >/dev/null || fail "add a section for {{version}} to CHANGELOG.md first"
    grep -q "^## \[{{version}}\] - $(date +%F)$" CHANGELOG.md \
        || echo "warning: the CHANGELOG.md heading of {{version}} is not dated today"

    just verify
    just dist {{version}}
    git tag -a "$tag" -m "Release {{version}}"

    echo
    read -r -p "Push $tag to origin? The release workflow then publishes it. [y/N] " answer
    if [[ "$answer" != [yY] ]]; then
        git tag -d "$tag" >/dev/null
        echo "Nothing pushed, the local tag is removed."
        exit 1
    fi
    git push -q origin "refs/tags/$tag"
    echo "Pushed $tag. The release appears at https://{{repo}}/releases once the workflow is done."
