#!/usr/bin/env bash
# One-off: move all image files from data_directory/<song>/ subdirectories into
# data_directory/song_images/, skipping non-song directories, then remove each
# subdirectory if it is left empty.
#
# Usage: ./scripts/collect-song-images.sh [--dry-run]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DATA_DIR="$SCRIPT_DIR/../data_directory"
DEST_DIR="$DATA_DIR/song_images"

EXCLUDE=(candid commercials default intro_band_videos logos no_signal song_images song_videos)

IMAGE_PATTERNS=(-iname "*.png" -o -iname "*.jpg" -o -iname "*.jpeg" -o -iname "*.gif" -o -iname "*.webp" -o -iname "*.bmp")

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
  done < <(find "$dir" -maxdepth 1 -type f \( "${IMAGE_PATTERNS[@]}" \) -print0)

  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "rmdir \"$dir\" (if empty)"
  else
    if rmdir "$dir" 2>/dev/null; then
      echo "removed empty dir: $dir"
    else
      echo "kept (not empty): $dir" >&2
    fi
  fi
done
