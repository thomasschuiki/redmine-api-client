#!/usr/bin/env bash
# Tag and push a release in one step, and print release notes that cover only
# the component that changed.
#
# Usage:
#   ./scripts/release.sh cli 0.7.1            # tag cli/v0.7.1, push main + tag
#   ./scripts/release.sh plugin 0.4.1         # tag plugin/v0.4.1
#   ./scripts/release.sh cli 0.7.1 --dry-run  # run the checks, change nothing
#   ./scripts/release.sh cli 0.7.1 --yes      # do not ask for confirmation
#   ./scripts/release.sh notes cli 0.7.0      # print notes for an existing tag
#
# A release push sends the branch and the tag in one command, so they always
# land together:
#
#   git push origin HEAD:refs/heads/main refs/tags/cli/v0.7.1
#
# The notes list only the commits that touch the component. The automatic
# GitHub notes list every commit between the previous tag and the new one,
# whichever part of the repo it touches. Paste the printed notes into the
# release description if you want the narrow version.
set -euo pipefail

BRANCH="main"

usage() {
  sed -n '2,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' 
  exit "${1:-1}"
}

die() {
  echo "ERROR: $*" >&2
  exit 1
}

component_paths() {
  case "$1" in
    cli) echo "cmd internal go.mod go.sum" ;;
    plugin) echo "plugin" ;;
    *) die "unknown component: $1 (use cli or plugin)" ;;
  esac
}

last_tag() {
  git tag --list "$1/v*" --sort=-version:refname | head -n1
}

# print_notes <component> <to-ref> [label]
print_notes() {
  local prefix=$1 to_ref=$2 label=${3:-$2} prev paths
  # The tag right before this one. When to_ref is a commit hash (dry run), no
  # tag matches, so prev ends up as the newest tag of the track.
  local t prev=""
  while IFS= read -r t; do
    if [ "$t" = "$to_ref" ]; then break; fi
    prev=$t
  done < <(git tag --list "${prefix}/v*" --sort=version:refname)
  paths=$(component_paths "$prefix")

  echo "## ${label}"
  echo
  if [ -z "$prev" ]; then
    echo "First release."
    echo
    # shellcheck disable=SC2086
    git log --no-merges --pretty='- %s (%h)' "$to_ref" -- ${paths}
  else
    echo "Changes since ${prev}:"
    echo
    # shellcheck disable=SC2086
    git log --no-merges --pretty='- %s (%h)' "${prev}..${to_ref}" -- ${paths}
  fi
}

notes_mode() {
  local prefix=$1 ref=$2 tag
  case "$prefix" in
    cli | plugin) ;;
    *) die "notes: first argument must be cli or plugin" ;;
  esac
  # Accept either a full tag (plugin/v0.4.1) or a bare version (0.4.1).
  case "$ref" in
    */*) tag=$ref ;;
    *) tag="${prefix}/v${ref#v}" ;;
  esac
  git rev-parse -q --verify "refs/tags/${tag}" >/dev/null || die "no such tag: ${tag}"
  print_notes "$prefix" "$tag"
}

release() {
  local component=$1 version=$2 dry_run=$3 assume_yes=$4 tag prev

  case "$component" in
    cli | plugin) ;;
    *) die "unknown component: ${component} (use cli or plugin)" ;;
  esac

  [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] ||
    die "version must look like 0.7.1, got: ${version}"

  tag="${component}/v${version}"

  # --- Checks ---------------------------------------------------------------
  [ -z "$(git status --porcelain)" ] || die "working tree is not clean; commit or stash first"

  local branch
  branch=$(git rev-parse --abbrev-ref HEAD)
  [ "$branch" = "$BRANCH" ] || die "not on ${BRANCH} (on ${branch}); release from ${BRANCH}"

  git fetch --quiet --tags origin

  local behind
  behind=$(git rev-list --count "HEAD..origin/${BRANCH}")
  [ "$behind" = "0" ] || die "local ${BRANCH} is ${behind} commit(s) behind origin/${BRANCH}; pull first"

  git rev-parse -q --verify "refs/tags/${tag}" >/dev/null && die "tag exists locally: ${tag}"
  [ -z "$(git ls-remote --tags origin "refs/tags/${tag}")" ] || die "tag exists on origin: ${tag}"

  prev=$(last_tag "$component")
  if [ -n "$prev" ]; then
    local prev_version=${prev#*/v} highest
    [ "$version" != "$prev_version" ] || die "version ${version} is already released as ${prev}"
    highest=$(printf '%s\n%s\n' "$prev_version" "$version" | sort -V | tail -n1)
    [ "$highest" = "$version" ] || die "version ${version} is lower than the last release ${prev_version}"
  fi

  if [ "$component" = "plugin" ]; then
    local init_version
    init_version=$(sed -n "s/.*version '\([0-9][0-9.]*\)'.*/\1/p" \
      plugin/redmine_openapi_generator/init.rb | head -n1)
    if [ "$init_version" != "$version" ]; then
      echo "WARNING: plugin/redmine_openapi_generator/init.rb says ${init_version:-unknown}," >&2
      echo "         tag says ${version}. Redmine admins see the init.rb version." >&2
    fi
  fi

  if [ "$dry_run" = "1" ]; then
    echo ">> would run: go test ./..."
  else
    echo ">> Running tests..."
    go test ./... >/dev/null || die "tests failed; no tag created"
  fi

  echo ">> version:  ${version}"
  echo ">> tag:      ${tag}"
  echo ">> previous: ${prev:-none}"
  echo
  echo ">> Planned push (branch and tag together):"
  echo "   git push origin HEAD:refs/heads/${BRANCH} refs/tags/${tag}"
  echo

  if [ "$dry_run" = "1" ]; then
    echo ">> dry run: no tag created, nothing pushed"
    echo
    echo ">> notes that would be published:"
    echo
    print_notes "$component" "$(git rev-parse HEAD)" "$tag"
    return 0
  fi

  if [ "$assume_yes" = "0" ]; then
    local answer
    read -r -p "Create ${tag} and push ${BRANCH} + tag now? [y/N] " answer
    case "$answer" in
      y | Y | yes | YES) ;;
      *) die "aborted; no tag created" ;;
    esac
  fi

  git tag "$tag"
  git push origin "HEAD:refs/heads/${BRANCH}" "refs/tags/${tag}"

  echo
  echo ">> Pushed ${tag}. The release workflow is running; check the Actions tab."
  echo
  echo ">> Release notes (edit them into the release description if needed):"
  echo
  print_notes "$component" "$tag"

  if [ "$component" = "plugin" ]; then
    echo
    echo ">> Wait for the 'chore(plugin): regenerate OpenAPI spec' commit on ${BRANCH}"
    echo "   before you release the CLI, so the CLI tag includes it."
  fi
}

main() {
  [ $# -ge 1 ] || usage 1

  if [ "$1" = "-h" ] || [ "$1" = "--help" ]; then
    usage 0
  fi

  if [ "$1" = "notes" ]; then
    [ $# -eq 3 ] || die "usage: $0 notes <cli|plugin> <version|tag>"
    notes_mode "$2" "$3"
    return 0
  fi

  local component=$1 version=${2:-} dry_run=0 assume_yes=0
  [ -n "$version" ] || usage 1
  shift 2
  for arg in "$@"; do
    case "$arg" in
      --dry-run) dry_run=1 ;;
      --yes | -y) assume_yes=1 ;;
      -h | --help) usage 0 ;;
      *) die "unknown option: ${arg}" ;;
    esac
  done

  release "$component" "$version" "$dry_run" "$assume_yes"
}

main "$@"
