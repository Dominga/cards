#!/usr/bin/env bash
# Rasterizes the SVG logos in frontend/public/icons into the PNG icons referenced
# by the web app manifest and index.html. Requires ImageMagick (`magick`).
set -euo pipefail

cd "$(dirname "$0")/../public/icons"

render() { magick -background none -density 384 "$1" -resize "$2" -depth 8 "$3"; }

render favicon.svg 512x512 icon-512.png
render favicon.svg 192x192 icon-192.png
render logo-square.svg 180x180 apple-touch-icon.png
render logo-maskable.svg 512x512 icon-maskable-512.png

echo "Icons written to $(pwd)"
