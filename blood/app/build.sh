#!/bin/sh
# Builds the program with the page in it.
#
#     app/build.sh NEW_FOLDER [OPTIONS OF blood build]
#
# It works on a copy of the sources in NEW_FOLDER, which must not exist yet and must not be inside
# them, and never writes beside the sources, whatever happens. The program is NEW_FOLDER/shepherdr.
# BLOOD names the compiler when it isn't `blood`. PAGE names a folder with a finished page, such as
# today's web/dist, to use in place of this one. RELEASE and BUILD fill in release.blood.
set -eu
[ $# -ge 1 ] || { echo "usage: app/build.sh NEW_FOLDER [OPTIONS]" >&2; exit 2; }
blood=${BLOOD:-blood}
here=${0%/*}
[ "$here" != "$0" ] || here=.
sources=$(cd "$here/.." && pwd)
page=${PAGE:+$(cd "$PAGE" && pwd)}
mkdir "$1"
out=$(cd "$1" && pwd)
shift
# BLOOD_CPU is for the program only. The page is WebAssembly, and it makes that bigger for nothing.
cpu=${BLOOD_CPU:-}
unset BLOOD_CPU

# All of it, so that no list here has to follow the workspace.
cp -R "$sources" "$out/blood"
cd "$out/blood"
if [ -n "$page" ]; then
	cp -R "$page" "$out/page"
else
	BLOOD=$blood app/page.sh "$out/page"
fi
if [ -n "${RELEASE:-}" ]; then
	printf 'namespace app\nconst RELEASE: str = "%s"\nconst BUILD: str = "%s"\n' "$RELEASE" "$BUILD" >app/release.blood
fi
"$blood" build app.keep.main -o "$out/keep"
"$blood" build app.gzip.main -o "$out/gzip"
(cd tools && "$blood" build embed.main -o "$out/embed")
"$out/keep" "$out/page"
"$out/gzip" "$out/page"
"$out/embed" "$out/page" app/files app.files
[ -z "$cpu" ] || export BLOOD_CPU="$cpu"
exec "$blood" build app.main "$@" -o "$out/shepherdr"
