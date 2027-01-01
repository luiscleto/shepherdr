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
# Clang 23.1.0 to 23.1.6 can get a loop wrong when it turns it into vector instructions, so with
# those it doesn't. The page is built for size, which leaves such loops alone. Without BLOOD_CC,
# Blood takes the newest clang-NN there is, or else clang, or a clang that comes earlier in PATH, and
# on a Mac always clang. For ARM64 it passes over Clang 16 and 17, so this never names those. If one
# of them is faulty, this names the one to take. If Blood finds libLLVM, it uses that instead, and
# this doesn't see a faulty one: the README says what to do.
faulty() {
	case $("$1" --version 2>/dev/null | sed 1q) in
	Apple*) return 1 ;;
	*"clang version 23.1."[0-6] | *"clang version 23.1."[0-6][!0-9]*) ;;
	*) return 1 ;;
	esac
}
if [ -z "${BLOOD_CC:-}" ]; then
	cc=clang n=18
	[ "$(uname)" != Darwin ] || n=41
	while [ $n -le 40 ]; do
		! command -v "clang-$n" >/dev/null || cc=clang-$n
		n=$((n + 1))
	done
	if faulty "$cc"; then
		mkdir "$out/cc"
		printf '#!/bin/sh\nexec "%s" -fno-vectorize "$@"\n' "$(command -v "$cc")" >"$out/cc/clang"
		chmod +x "$out/cc/clang"
		export BLOOD_CC="$out/cc/clang"
	elif faulty clang; then
		export BLOOD_CC="$cc"
	fi
fi
"$blood" build app.keep.main -o "$out/keep"
"$blood" build app.gzip.main -o "$out/gzip"
(cd tools && "$blood" build embed.main -o "$out/embed")
"$out/keep" "$out/page"
"$out/gzip" "$out/page"
"$out/embed" "$out/page" app/files app.files
[ -z "$cpu" ] || export BLOOD_CPU="$cpu"
exec "$blood" build app.main "$@" -o "$out/shepherdr"
