#!/usr/bin/env bash
# Publish the Linux runner companion release (runner-<version>) from the
# self-hosted runner, using the GitHub REST API so it does not depend on gh.
set -euo pipefail

: "${GITHUB_TOKEN:?GITHUB_TOKEN is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"
: "${GITHUB_REF_NAME:?GITHUB_REF_NAME is required}"
: "${SOURCE_COMMIT:?SOURCE_COMMIT is required}"

companion_dir="${1:?usage: publish-runner-companion.sh <companion-directory>}"
[[ -d "${companion_dir}" ]] || {
  echo "error: companion directory does not exist: ${companion_dir}" >&2
  exit 1
}

tag="runner-${GITHUB_REF_NAME}"
api="${GITHUB_API_URL:-https://api.github.com}/repos/${GITHUB_REPOSITORY}"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

auth=(
  -H "Authorization: Bearer ${GITHUB_TOKEN}"
  -H "Accept: application/vnd.github+json"
  -H "X-GitHub-Api-Version: 2022-11-28"
  -H "User-Agent: llm-test-studio-release"
)

fail() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

note() {
  printf '%s\n' "$*"
}

api_call() {
  local method="$1" path="$2" output="$3" body="${4:-}"
  local args=(
    -sS -o "${output}" -w '%{http_code}'
    -X "${method}" "${auth[@]}"
    --connect-timeout 20 --max-time 120
  )
  if [[ -n "${body}" ]]; then
    args+=(-H "Content-Type: application/json" --data-binary "${body}")
  fi
  curl "${args[@]}" "${api}${path}"
}

resolve_tag_commit() {
  local status sha kind
  status="$(api_call GET "/git/ref/tags/${tag}" "${work}/tag.json")"
  case "${status}" in
    200) ;;
    404) return 1 ;;
    *) fail "cannot read tag ${tag} (HTTP ${status})" ;;
  esac
  sha="$(jq -r '.object.sha' "${work}/tag.json")"
  kind="$(jq -r '.object.type' "${work}/tag.json")"
  if [[ "${kind}" == "tag" ]]; then
    status="$(api_call GET "/git/tags/${sha}" "${work}/tag-object.json")"
    [[ "${status}" == "200" ]] || fail "cannot resolve annotated tag ${tag}"
    sha="$(jq -r '.object.sha' "${work}/tag-object.json")"
    kind="$(jq -r '.object.type' "${work}/tag-object.json")"
  fi
  [[ "${kind}" == "commit" ]] || fail "tag ${tag} does not point to a commit"
  printf '%s' "${sha}"
}

ensure_tag() {
  local existing payload status
  if existing="$(resolve_tag_commit)"; then
    [[ "${existing}" == "${SOURCE_COMMIT}" ]] ||
      fail "tag ${tag} already points to ${existing}, expected ${SOURCE_COMMIT}"
    note "tag ${tag} already points to ${SOURCE_COMMIT}"
    return
  fi
  payload="$(jq -n --arg ref "refs/tags/${tag}" --arg sha "${SOURCE_COMMIT}" '{ref: $ref, sha: $sha}')"
  status="$(api_call POST "/git/refs" "${work}/create-tag.json" "${payload}")"
  if [[ "${status}" != "201" ]]; then
    existing="$(resolve_tag_commit)" ||
      {
        cat "${work}/create-tag.json" >&2
        fail "cannot create tag ${tag} (HTTP ${status})"
      }
    [[ "${existing}" == "${SOURCE_COMMIT}" ]] ||
      fail "tag ${tag} was created at ${existing}, expected ${SOURCE_COMMIT}"
  fi
  note "created tag ${tag} at ${SOURCE_COMMIT}"
}

files=()
while IFS= read -r -d '' file; do
  files+=("${file}")
done < <(find "${companion_dir}" -maxdepth 1 -type f -print0 | sort -z)
[[ "${#files[@]}" -gt 0 ]] || fail "no companion assets found in ${companion_dir}"

verify_release_assets() {
  local json="$1" file name expected_sha expected_size actual_size actual_digest asset_url
  [[ "$(jq '.assets | length' "${json}")" -eq "${#files[@]}" ]] ||
    fail "release ${tag} does not contain the expected number of assets"
  for file in "${files[@]}"; do
    name="$(basename "${file}")"
    expected_sha="$(sha256sum "${file}" | awk '{print $1}')"
    expected_size="$(stat -c %s "${file}")"
    actual_size="$(jq -r --arg name "${name}" '.assets[] | select(.name == $name) | .size' "${json}")"
    actual_digest="$(jq -r --arg name "${name}" '.assets[] | select(.name == $name) | .digest // ""' "${json}")"
    [[ -n "${actual_size}" && "${actual_size}" != "null" ]] || fail "missing asset ${name}"
    [[ "${actual_size}" == "${expected_size}" ]] ||
      fail "size mismatch for ${name}: ${actual_size} != ${expected_size}"
    if [[ -n "${actual_digest}" && "${actual_digest}" != "null" ]]; then
      [[ "${actual_digest}" == "sha256:${expected_sha}" ]] ||
        fail "digest mismatch for ${name}: ${actual_digest}"
    else
      note "asset ${name} has no digest; verifying by download"
      asset_url="$(jq -r --arg name "${name}" '.assets[] | select(.name == $name) | .url' "${json}")"
      curl -fsSL --connect-timeout 20 --max-time 900 \
        -H "Authorization: Bearer ${GITHUB_TOKEN}" \
        -H "Accept: application/octet-stream" \
        "${asset_url}" -o "${work}/asset-${name}"
      [[ "$(sha256sum "${work}/asset-${name}" | awk '{print $1}')" == "${expected_sha}" ]] ||
        fail "downloaded asset ${name} does not match its local content"
    fi
  done
}

verify_not_latest() {
  local status latest
  status="$(api_call GET "/releases/latest" "${work}/latest.json")"
  case "${status}" in
    200)
      latest="$(jq -r '.tag_name' "${work}/latest.json")"
      [[ "${latest}" != "${tag}" ]] ||
        fail "companion release ${tag} was marked as the latest release"
      note "latest release remains ${latest}"
      ;;
    404)
      note "no latest release is published yet"
      ;;
    *)
      fail "unexpected latest release status ${status}"
      ;;
  esac
}

verify_public_assets() {
  local base="https://github.com/${GITHUB_REPOSITORY}/releases/download/${tag}"
  local file name url ok arch size sha
  for file in "${files[@]}"; do
    name="$(basename "${file}")"
    url="${base}/${name}"
    ok=0
    for _ in 1 2; do
      if curl -fsSL --connect-timeout 20 --max-time 900 "${url}" -o "${work}/public-${name}"; then
        ok=1
        break
      fi
      sleep 2
    done
    [[ "${ok}" == "1" ]] || fail "public download failed: ${url}"
    cmp -s "${file}" "${work}/public-${name}" || fail "public asset differs: ${name}"
  done
  jq -e --arg release "${tag}" --arg commit "${SOURCE_COMMIT}" \
    '.release == $release and .source_commit == $commit' \
    "${work}/public-runner-manifest.json" >/dev/null ||
    fail "public runner-manifest.json metadata mismatch"
  while IFS=$'\t' read -r arch size sha; do
    name="llm-test-runner-linux-${arch}"
    [[ "$(sha256sum "${work}/public-${name}" | awk '{print $1}')" == "${sha}" ]] ||
      fail "manifest sha256 mismatch for ${name}"
    [[ "$(stat -c %s "${work}/public-${name}")" == "${size}" ]] ||
      fail "manifest size mismatch for ${name}"
  done < <(jq -r '.entries[] | "\(.arch)\t\(.size)\t\(.sha256)"' "${work}/public-runner-manifest.json")
}

verify_published_release() {
  local status release_id
  status="$(api_call GET "/releases/tags/${tag}" "${work}/release.json")"
  [[ "${status}" == "200" ]] || fail "cannot read release ${tag} (HTTP ${status})"
  release_id="$(jq -r '.id' "${work}/release.json")"
  [[ "$(jq -r '.draft' "${work}/release.json")" == "false" ]] ||
    fail "release ${tag} is still a draft"
  [[ "$(jq -r '.prerelease' "${work}/release.json")" == "true" ]] ||
    fail "companion release ${tag} must be a prerelease"
  verify_release_assets "${work}/release.json"
  verify_not_latest
  verify_public_assets
  note "companion release ${tag} is published and verified (id ${release_id})"
}

ensure_tag

if status="$(api_call GET "/releases/tags/${tag}" "${work}/release.json")" && [[ "${status}" == "200" ]]; then
  release_id="$(jq -r '.id' "${work}/release.json")"
  if [[ "$(jq -r '.draft' "${work}/release.json")" == "false" ]]; then
    note "release ${tag} is already published; verifying without overwriting"
    verify_published_release
    exit 0
  fi
  note "draft release ${tag} exists; replacing its assets"
  while IFS= read -r asset_id; do
    [[ -n "${asset_id}" ]] || continue
    status="$(api_call DELETE "/releases/assets/${asset_id}" "${work}/delete-${asset_id}.json")"
    [[ "${status}" == "204" ]] || fail "cannot delete draft asset ${asset_id} (HTTP ${status})"
  done < <(jq -r '.assets[].id' "${work}/release.json")
  status="$(api_call GET "/releases/${release_id}" "${work}/release.json")"
  [[ "${status}" == "200" ]] || fail "cannot re-read draft release ${tag}"
elif [[ "${status:-}" != "404" ]]; then
  fail "cannot read release ${tag} (HTTP ${status:-unknown})"
fi

if [[ -z "${release_id:-}" ]]; then
  body="Linux remote runner artifacts for ${GITHUB_REF_NAME}, published before the desktop release.
The linux/amd64 and linux/arm64 binaries and source commit are the same ones included in ${GITHUB_REF_NAME}.
This companion release is not the latest release."
  payload="$(jq -n \
    --arg tag "${tag}" \
    --arg name "Linux runner ${GITHUB_REF_NAME}" \
    --arg body "${body}" \
    '{tag_name: $tag, name: $name, body: $body, draft: true, prerelease: true}')"
  status="$(api_call POST "/releases" "${work}/release.json" "${payload}")"
  [[ "${status}" == "201" ]] || {
    cat "${work}/release.json" >&2
    fail "cannot create draft release ${tag} (HTTP ${status})"
  }
  release_id="$(jq -r '.id' "${work}/release.json")"
  note "created draft release ${tag} (id ${release_id})"
fi

upload_url="$(jq -r '.upload_url' "${work}/release.json")"
upload_url="${upload_url%%\{*}"
for file in "${files[@]}"; do
  name="$(basename "${file}")"
  encoded="$(jq -rn --arg value "${name}" '$value | @uri')"
  status="$(curl -sS -o "${work}/upload-${name}.json" -w '%{http_code}' \
    -X POST "${auth[@]}" \
    -H "Content-Type: application/octet-stream" \
    --connect-timeout 20 --max-time 900 \
    --data-binary "@${file}" \
    "${upload_url}?name=${encoded}")"
  [[ "${status}" == "201" ]] || {
    cat "${work}/upload-${name}.json" >&2
    fail "upload failed for ${name} (HTTP ${status})"
  }
done

status="$(api_call GET "/releases/${release_id}" "${work}/release-uploaded.json")"
[[ "${status}" == "200" ]] || fail "cannot re-read release ${tag} after uploads"
verify_release_assets "${work}/release-uploaded.json"

payload='{"draft": false, "prerelease": true, "make_latest": "false"}'
status="$(api_call PATCH "/releases/${release_id}" "${work}/release-published.json" "${payload}")"
[[ "${status}" == "200" ]] || {
  cat "${work}/release-published.json" >&2
  fail "cannot publish release ${tag} (HTTP ${status})"
}

verify_published_release
