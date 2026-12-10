#!/usr/bin/env nix-shell
#!nix-shell -i bash -p pandoc typst mermaid-cli
#!nix-shell -I nixpkgs=https://github.com/NixOS/nixpkgs/archive/0ad6f47ea4fe188f4bc8f0380f93ae8523337c6c.tar.gz
# Genera ARQUITECTURA.pdf a partir de ARQUITECTURA.md (diagrama Mermaid incluido).
# Uso: ./docs/build-pdf.sh [salida.pdf]
set -euo pipefail
cd "$(dirname "$0")"
out="$(realpath -m "${1:-ARQUITECTURA.pdf}")"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# Renderiza los bloques ```mermaid a imágenes y los reemplaza en una copia del .md
echo '{"args":["--no-sandbox"]}' > "$tmp/puppeteer.json"
env -u LD_LIBRARY_PATH mmdc -q -p "$tmp/puppeteer.json" -s 3 -b white -e png \
     -i ARQUITECTURA.md -o "$tmp/doc.md" -a "$tmp"

cd "$tmp"
sed -i "s/^!\[diagram\]/![Arquitectura de despliegue]/" doc.md
pandoc doc.md \
  --shift-heading-level-by=-1 \
  -M subtitle="Guía de incorporación para desarrolladores" \
  -M date="$(date +%Y-%m-%d)" -M lang=es \
  -V papersize=a4 -V margin.x=2cm -V margin.y=2cm -V fontsize=10pt \
  -V mainfont="Libertinus Serif" -V codefont="DejaVu Sans Mono" \
  --pdf-engine=typst -o "$out"
echo "PDF generado: $out"
