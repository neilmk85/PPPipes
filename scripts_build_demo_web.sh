#!/bin/zsh
# Builds the DEMO frontend with the demo project name; the repo source is not modified.
set -e
NAME="ERP System for PCCP Factory"
SRC=/Users/nilesh/development/PPPipesProducts/web
OUT=${1:-/tmp/ppp-demo-web-build}
rm -rf "$OUT"; mkdir -p "$OUT"
rsync -a --exclude node_modules --exclude dist "$SRC"/ "$OUT"/
ln -s "$SRC/node_modules" "$OUT/node_modules"
cd "$OUT"
FILES=$(grep -rIl -e "P&P" -e "P&amp;P" -e "PP Pipe" -e "pppipeproducts.com" src index.html || true)
for f in ${(f)FILES}; do
  sed -i '' \
    -e "s/P&amp;P Pipe Products Pvt\. Ltd\./$NAME/g" -e "s/P&P Pipe Products Pvt\. Ltd\./$NAME/g" \
    -e "s/P&amp;P Pipe Products/$NAME/g" -e "s/P&P Pipe Products/$NAME/g" \
    -e "s/FOR P&P PIPE PRODUCTS/FOR ${NAME:u}/g" \
    -e "s/PP Pipes Products/$NAME/g" \
    -e "s/PP Pipes' own/the factory's own/g" \
    -e "s/Inhouse (PP Pipes)/Inhouse/g" \
    -e "s/PP Pipes/PCCP Factory/g" \
    -e "s/system\.pppipeproducts\.com/erp.tvaksa.com/g" "$f"
done
# Demo: hide the Sales and Production menu groups from the sidebar
python3 - <<'PY'
import re
p='src/layouts/AppLayout.tsx'; s=open(p).read()
for k in ('production','sales'):
    s,n=re.subn(r"\n  \{\n    key: '%s',.*?\n  \},\n"%k,"\n",s,count=1,flags=re.S); assert n==1,k
open(p,'w').write(s)
PY
python3 /Users/nilesh/development/PPPipesProducts/scripts/help/build_help.py --pdf "$OUT/public/guidance" --name "$NAME" | tail -1
rm -f "$OUT/public/guidance/PCCP_ERP_Help_Guide.html"
npm run build 2>&1 | tail -2
echo "leftovers:"; grep -rIn -e "P&P" -e "P&amp;P" -e "PP Pipe" src index.html | head || true
