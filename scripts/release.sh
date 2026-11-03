#!/usr/bin/env bash
#
# Release storaclaim, updating the Homebrew tap in the same pass.
#
# The version comes from the highest v* tag, never from a file, so the tag is
# the single source of truth and cannot drift from what was published.
#
# Usage:
#   ./scripts/release.sh                   # patch bump from the last tag
#   ./scripts/release.sh minor             # major|minor|patch
#   ./scripts/release.sh 0.2.0             # explicit version
#   ./scripts/release.sh --dry-run         # show what would happen
#
# Publishing needs TAP_GITHUB_TOKEN: a fine-grained PAT with Contents:read+write
# on fakihariefnoto/homebrew-tap. The default GITHUB_TOKEN cannot push to a
# second repository. If you have pushed to GitHub from this machine, the stored
# git credential is used instead.
#
# Alternatively set the secret on the repository and use
# .github/workflows/release.yml — nothing on your machine then holds a token.

set -euo pipefail

cd "$(dirname "$0")/.."

die() { printf 'release: %s\n' "$*" >&2; exit 1; }
info() { printf '  %s\n' "$*"; }

DRY_RUN=0
ARGS=()
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=1 ;;
    *) ARGS+=("$arg") ;;
  esac
done

command -v git >/dev/null || die "git not found"
command -v goreleaser >/dev/null || die "goreleaser not found (brew install goreleaser)"

[[ -z "$(git status --porcelain)" ]] || die "working tree is dirty"

CURRENT=$(git tag --list 'v*' --sort=-v:refname | head -n1)
CURRENT=${CURRENT:-v0.0.0}
info "current version: $CURRENT"

BUMP=${ARGS[0]:-patch}
case "$BUMP" in
  major|minor|patch) ;;
  *)
    [[ "$BUMP" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "invalid version: $BUMP"
    NEXT="v${BUMP#v}"
    ;;
esac

if [[ -z "${NEXT:-}" ]]; then
  base=${CURRENT#v}
  IFS=. read -r major minor patch <<<"$base"
  case "$BUMP" in
    major) major=$((major+1)); minor=0; patch=0 ;;
    minor) minor=$((minor+1)); patch=0 ;;
    patch) patch=$((patch+1)) ;;
  esac
  NEXT="v$major.$minor.$patch"
fi
info "next version:    $NEXT"

# A token is only needed to publish: the GitHub release and the formula commit.
TOKEN=${TAP_GITHUB_TOKEN:-${GITHUB_TOKEN:-}}
if [[ -z "$TOKEN" ]]; then
  TOKEN=$(git credential fill <<<"protocol=https
host=github.com" 2>/dev/null | awk -F= '/^password=/{print $2; exit}') || true
fi
if [[ -z "$TOKEN" ]]; then
  info "no token found; set TAP_GITHUB_TOKEN or use the release workflow"
  [[ $DRY_RUN -eq 1 ]] || die "a token is required to publish"
fi

if [[ $DRY_RUN -eq 1 ]]; then
  info "would tag $NEXT and run: goreleaser release --clean"
  exit 0
fi

git tag -a "$NEXT" -m "storaclaim $NEXT"
git push origin "$NEXT"

TAP_GITHUB_TOKEN="$TOKEN" GITHUB_TOKEN="$TOKEN" goreleaser release --clean

info "released $NEXT"
info "verify: brew install fakihariefnoto/tap/storaclaim && storaclaim version"
