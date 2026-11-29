#!/usr/bin/env bash
# Fetch pinned public MIT .rm test fixtures into testdata/corpus/ (gitignored)
# so anyone can reproduce go-rmscene's corpus stress tests and benchmarks locally.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${1:-${ROOT_DIR}/testdata/corpus}"

RMSCENE_SHA="d7d86ca3a8ca4965d911886a1660bc8acf654c1a"
RMSCENE_PR54_REPO="delize/rmscene"
RMSCENE_PR54_SHA="136f3fbae01ae7478d6d213ea1cb44a722c69408"
RMC_SHA="d140843eca0eed59a1211b26560a01cd530bcd65"

RMSCENE_FILES=(
  "Bold_Heading_Bullet_Normal.rm"
  "Color_and_tool_v3.14.4.rm"
  "Lines_v2.rm"
  "Lines_v2_updated.rm"
  "More_color_highlight_shader_v3.15.4.2.rm"
  "Normal_AB.rm"
  "Normal_A_stroke_2_layers.rm"
  "Normal_A_stroke_2_layers_v3.2.2.rm"
  "Normal_A_stroke_2_layers_v3.3.2.rm"
  "Wikipedia_highlighted_p1.rm"
  "Wikipedia_highlighted_p2.rm"
  "With_SceneInfo_Block.rm"
  "test-crdt-ordering.rm"
)

RMC_FILES=(
  "Bold_Heading_Bullet_Normal.rm"
  "Highlighter.rm"
  "Lines_v2.rm"
  "Normal_AB.rm"
  "Normal_A_stroke_2_layers.rm"
  "abcd.strokes.rm"
  "abcd.text.rm"
  "dot.stroke.rm"
  "edc580a6-1c32-471e-823c-678f975eaf81.rm"
  "erasers.rm"
  "extended.stroke.rm"
  "fullpage.rm"
  "keyboard-checkboxes-and-bullets.rm"
  "layers.stroke.rm"
  "page_limits.rm"
  "pen_size_test.strokes.rm"
  "text_and_strokes.rm"
  "text_multiple_lines.rm"
  "writing_tools.rm"
  "writing_tools_with_text.rm"
)

mkdir -p "${OUT_DIR}/rmscene" "${OUT_DIR}/rmc"

fetch() {
  local url="$1"
  local dest="$2"
  if [[ -f "${dest}" ]]; then
    return 0
  fi
  curl -fsSL "${url}" -o "${dest}"
}

echo "Fetching ricklupton/rmscene@${RMSCENE_SHA:0:12} (${#RMSCENE_FILES[@]} files)..."
for f in "${RMSCENE_FILES[@]}"; do
  fetch "https://raw.githubusercontent.com/ricklupton/rmscene/${RMSCENE_SHA}/tests/data/${f}" \
        "${OUT_DIR}/rmscene/${f}"
done

echo "Fetching ${RMSCENE_PR54_REPO}@${RMSCENE_PR54_SHA:0:12} (Image_v3.28.rm)..."
fetch "https://raw.githubusercontent.com/delize/rmscene/${RMSCENE_PR54_SHA}/tests/data/Image_v3.28.rm" \
      "${OUT_DIR}/rmscene/Image_v3.28.rm"

echo "Fetching ricklupton/rmc@${RMC_SHA:0:12} (${#RMC_FILES[@]} files)..."
for f in "${RMC_FILES[@]}"; do
  fetch "https://raw.githubusercontent.com/ricklupton/rmc/${RMC_SHA}/tests/rm/${f}" \
        "${OUT_DIR}/rmc/${f}"
done

total="$(find "${OUT_DIR}" -name '*.rm' | wc -l | tr -d ' ')"
echo "Done: ${total} .rm fixtures ready in ${OUT_DIR}"
