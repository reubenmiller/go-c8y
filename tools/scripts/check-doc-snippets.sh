#!/usr/bin/env bash
# Type-checks the Go code blocks (the tab-indented lines) of the package doc of
# every public package under pkg/. Each block goes into a file of a temporary
# package inside this module. The documented package is imported under its own
# name and the other imports are added by goimports (a pinned version, started
# with "go install", so the module gets no new dependency). A block which starts with
# func, type, var or const is a declaration at the file level; any other block is
# a statement list in "func _() error", with ctx (a context.Context) and client
# (an *api.Client) declared at the package level, as the docs use them. A block which is not
# Go starts with the line "// not Go" and is skipped. On a failure the script
# prints the doc file and line, the compiler messages and the generated file.
set -euo pipefail
cd "$(dirname "$0")/../.."

# an inherited GOFLAGS=-mod=mod would hide a go.mod problem
unset GOFLAGS
export GOWORK=off

goimports=golang.org/x/tools/cmd/goimports@v0.53.0
work=$(mktemp -d "$PWD/internal/docsnippets.XXXXXX")
trap 'rm -rf "$work"' EXIT

id=0
while read -r path dir name; do
	case "$path" in */internal/* | */spec) continue ;; esac
	for f in "$dir"/*.go; do
		case "$f" in *_test.go) continue ;; esac
		id=$((id + 1))
		awk -v out="$work" -v id="$id" -v src="${f#"$PWD"/}" -v path="$path" -v name="$name" '
			function reset() { n = 0; block = ""; pending = "" }
			function endblock() {
				if (block != "") { n++; body[n] = block; at[n] = start }
				block = ""; pending = ""
			}
			function emit(    i, dir, file, first) {
				for (i = 1; i <= n; i++) {
					if (body[i] ~ /^\/\/ not Go/) continue
					dir = out "/" id "_" i; system("mkdir -p " dir)
					file = dir "/snippet.go"
					print src ":" at[i] " (package " path ")" > (dir "/SOURCE"); close(dir "/SOURCE")
					first = body[i]; sub(/\n.*/, "", first)
					printf "package snippet\n\nimport (\n\t\"context\"\n\n\t%s \"%s\"\n", name, path > file
					if (path !~ /\/pkg\/c8y\/api$/) printf "\t\"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api\"\n" > file
					printf ")\n\n// the variables which the docs use without declaring them\nvar (\n\tctx    context.Context\n\tclient *api.Client\n)\n\nvar _, _ = ctx, client\n\n" > file
					if (first ~ /^(func|type|var|const)[ (]/) {
						printf "%s", body[i] > file
					} else {
						printf "func _() error {\n%s\treturn nil\n}\n", body[i] > file
					}
					close(file)
				}
			}
			/^\/\/\t/ { if (block == "") start = NR; block = block pending substr($0, 4) "\n"; pending = ""; next }
			/^\/\/[ \t]*$/ { if (block != "") pending = pending "\n"; next }
			/^\/\// { endblock(); next }
			/^package / { endblock(); emit(); exit }
			{ reset() }
		' "$f"
	done
done < <(go list -f '{{.ImportPath}} {{.Dir}} {{.Name}}' ./pkg/...)

count=$(find "$work" -name snippet.go | wc -l | tr -d ' ')
# the package docs hold dozens of blocks: none means that go list or the
# extraction failed, which must not pass as a clean check
if [ "$count" = 0 ]; then
	echo "error: no package doc code blocks found" >&2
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
	if ! out=$(go build -o /dev/null "./${work#"$PWD"/}/$d" 2>&1); then
		echo "error: the package doc code block at $(cat "$work/$d/SOURCE") does not compile:" >&2
		echo "$out" | sed 's/^/    /' >&2
		echo "  generated file:" >&2
		sed 's/^/    | /' "$work/$d/snippet.go" >&2
		status=1
	fi
done

echo "checked $count package doc code block(s)"
exit $status
