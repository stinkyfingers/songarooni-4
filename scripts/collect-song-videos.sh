#!/usr/bin/env bash
# One-off: move all mp4 files from data_directory/<song>/ subdirectories into
# data_directory/song_videos/, skipping non-song directories.
#
# Usage: ./scripts/collect-song-videos.sh [--dry-run]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DATA_DIR="$SCRIPT_DIR/../data_directory"
DEST_DIR="$DATA_DIR/song_videos"

EXCLUDE=(candid commercials default intro_band_videos logos no_signal song_videos)

DRY_RUN=0
if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=1
fi

is_excluded() {
  local name="$1"
  for ex in "${EXCLUDE[@]}"; do
    [[ "$name" == "$ex" ]] && return 0
  done
  return 1
}

if [[ "$DRY_RUN" -eq 0 ]]; then
  mkdir -p "$DEST_DIR"
fi

for dir in "$DATA_DIR"/*/; do
  dir="${dir%/}"
  name="$(basename "$dir")"

  is_excluded "$name" && continue

  while IFS= read -r -d '' file; do
    base="$(basename "$file")"
    dest="$DEST_DIR/${name}__${base}"

    if [[ "$DRY_RUN" -eq 1 ]]; then
      echo "mv \"$file\" \"$dest\""
    else
      if [[ -e "$dest" ]]; then
        echo "skip (already exists): $dest" >&2
        continue
      fi
      mv "$file" "$dest"
      echo "moved: $file -> $dest"
    fi
  done < <(find "$dir" -maxdepth 1 -iname "*.mp4" -print0)
done
