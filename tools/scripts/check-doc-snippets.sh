#!/usr/bin/env bash
# Type-checks the Go code blocks of the doc comments of the public packages
# under pkg/ (the package doc and the doc comment of every exported function,
# method, type, var and const: the tab-indented lines) and of the go fences of
# README.md and docs/*.md (not docs/API_DESIGN.md or docs/proposals, which show
# proposed code). Each block goes into a file of a temporary package inside
# this module. The documented package is imported under its own name and the
# other imports are added by goimports (a pinned version, started with "go
# install", so the module gets no new dependency). A block which starts with
# func, type, var or const is a declaration at the file level; any other block
# is a statement list in "func _() error", with ctx (a context.Context) and
# client (an *api.Client) declared at the package level, as the docs use them.
# A block which is not Go starts with the line "// not Go" and is skipped; a
# block with its own package clause is a program, which check-doc-examples.sh
# owns. On a failure the script prints the doc file and line, the compiler
# messages and the generated file.
set -euo pipefail
cd "$(dirname "$0")/../.."

# an inherited GOFLAGS=-mod=mod would hide a go.mod problem
unset GOFLAGS
export GOWORK=off

goimports=golang.org/x/tools/cmd/goimports@v0.53.0
work=$(mktemp -d "$PWD/internal/docsnippets.XXXXXX")
trap 'rm -rf "$work"' EXIT

# emit.awk holds the shared part: it writes one snippet file for a block. Go
# sources call it for the package doc and for the doc comment of every exported
# function, method, type, var and const; Markdown files call it for each go
# fence. A block without a documented package (Markdown) imports no package of
# its own: goimports adds what the code uses.
cat >"$work/emit.awk" <<'AWK'
function emitblock(text, src, line, path, name,    first, dir, file, stmt) {
	if (text ~ /^\/\/ not Go/) return
	# a complete program or file is checked by the examples gate, not here
	if (text ~ /(^|\n)package [a-z]/) return
	seq++
	dir = out "/" seq; system("mkdir -p " dir)
	file = dir "/snippet.go"
	print src ":" line (path != "" ? " (package " path ")" : "") > (dir "/SOURCE"); close(dir "/SOURCE")
	first = text; sub(/\n.*/, "", first)
	printf "package snippet\n\nimport (\n\t\"context\"\n\n" > file
	if (path != "") printf "\t%s \"%s\"\n", name, path > file
	if (path !~ /\/pkg\/c8y\/api$/) printf "\t\"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api\"\n" > file
	printf ")\n\n// the variables which the docs use without declaring them\nvar (\n\tctx    context.Context\n\tclient *api.Client\n)\n\nvar _, _ = ctx, client\n\n" > file
	# a block which starts with a declaration is a file-level block, unless a
	# statement follows at the left margin (a local type or var, then code)
	stmt = "(^|\n)((if|for|switch|select|go|defer|return)[ (]|[A-Za-z_][A-Za-z0-9_.]*(, [A-Za-z_][A-Za-z0-9_.]*)* :?= |[A-Za-z_][A-Za-z0-9_.]*\\()"
	if (first ~ /^(func|type|var|const)[ (]/ && text !~ stmt) {
		printf "%s", text > file
	} else {
		printf "func _() error {\n%s\treturn nil\n}\n", text > file
	}
	close(file)
}
AWK

seq=0

# the awk programs are files: a here-document inside $( ) does not parse in the
# bash 3.2 of macOS
cat >"$work/go.awk" <<'AWK'
		function reset() { n = 0; block = ""; pending = "" }
		function endblock() {
			if (block != "") { n++; body[n] = block; at[n] = start }
			block = ""; pending = ""
		}
		function emit(    i) {
			for (i = 1; i <= n; i++) emitblock(body[i], src, at[i], path, name)
			reset()
		}
		# the name a declaration line introduces, "" for an unexported one
		function declname(l,    r) {
			if (l ~ /^func \(/) { sub(/^func \([^)]*\) */, "", l) } else { sub(/^[a-z]+ +/, "", l) }
			if (l ~ /^\(/) return ""
			r = l; sub(/[^A-Za-z0-9_].*/, "", r)
			return (r ~ /^[A-Z]/) ? r : ""
		}
		/^\/\/\t/ { if (block == "") start = NR; block = block pending substr($0, 4) "\n"; pending = ""; next }
		/^\/\/[ \t]*$/ { if (block != "") pending = pending "\n"; next }
		/^\/\// { endblock(); next }
		/^package / { endblock(); emit(); next }
		/^(func|type|var|const) / { endblock(); if (declname($0) != "") emit(); reset(); next }
		{ reset() }
		END { print seq }
AWK
cat >"$work/md.awk" <<'AWK'
	/^```go[ \t]*$/ { infence = 1; block = ""; start = NR + 1; next }
	infence && /^```/ { infence = 0; emitblock(block, src, start, "", ""); next }
	infence { block = block $0 "\n"; next }
	END { print seq }
AWK

# scan_go FILE IMPORTPATH NAME: the blocks of the doc comments of one Go file
scan_go() {
	seq=$(awk -v out="$work" -v seq="$seq" -v src="${1#"$PWD"/}" -v path="$2" -v name="$3" -f "$work/emit.awk" -f "$work/go.awk" "$1")
}

# scan_md FILE: the go fences of one Markdown file
scan_md() {
	seq=$(awk -v out="$work" -v seq="$seq" -v src="$1" -f "$work/emit.awk" -f "$work/md.awk" "$1")
}

if [ -n "${DOC_SNIPPETS_FILES:-}" ]; then
	# the test of this script checks fixture files only
	for f in $DOC_SNIPPETS_FILES; do
		case "$f" in *.md) scan_md "$f" ;; *) scan_go "$f" "" "" ;; esac
	done
else
	while read -r path dir name; do
		case "$path" in */internal/* | */spec) continue ;; esac
		for f in "$dir"/*.go; do
			case "$f" in *_test.go) continue ;; esac
			scan_go "$f" "$path" "$name"
		done
	done < <(go list -f '{{.ImportPath}} {{.Dir}} {{.Name}}' ./pkg/...)
	# docs/API_DESIGN.md and docs/proposals show proposed code and stay out
	for f in README.md docs/*.md; do
		[ "$f" = docs/API_DESIGN.md ] || scan_md "$f"
	done
fi

count=$(find "$work" -name snippet.go | wc -l | tr -d ' ')
# the package docs hold dozens of blocks: none means that go list or the
# extraction failed, which must not pass as a clean check
if [ "$count" = 0 ]; then
	echo "error: no doc code blocks found" >&2
	exit 1
fi

# the documented package import stays only if the block uses it. A block which
# does not parse is left as it is: the build below reports it.
bin=$(mktemp -d)
trap 'rm -rf "$work" "$bin"' EXIT
GOBIN="$bin" go install "$goimports"
"$bin/goimports" -w "$work"/*/snippet.go >/dev/null 2>&1 || true

status=0
dirs=$(cd "$work" && ls)
for d in $dirs; do
	[ -f "$work/$d/snippet.go" ] || continue
	# -e reports every error. A fragment may compute a value and not use it,
	# use a variable which the text around it declares ("undefined: opts", a
	# plain lower-case name) or show a second := of the same names. Those
	# messages are tolerated; an unknown function, method or field, a wrong
	# type and a syntax error are not.
	out=$(go build -gcflags=-e -o /dev/null "./${work#"$PWD"/}/$d" 2>&1 || true)
	out=$(echo "$out" | grep -Ev '^#|^go: downloading|declared and not used|is not used$|imported and not used|defined and not used|undefined: [a-z][A-Za-z0-9_]*$|no new variables on left side' || true)
	if [ -n "$out" ]; then
		echo "error: the doc code block at $(cat "$work/$d/SOURCE") does not compile:" >&2
		echo "$out" | sed 's/^/    /' >&2
		echo "  generated file:" >&2
		sed 's/^/    | /' "$work/$d/snippet.go" >&2
		status=1
	fi
done

echo "checked $count doc code block(s)"
exit $status
