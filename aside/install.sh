#!/bin/sh
# Installs Aside for the current user, or upgrades it. Nothing needs root.
#
#   sh install.sh       from a clone: builds it, which needs Go
#   ASIDE_DOWNLOADS=<address> sh install.sh
#                       downloads the program for this computer from there
#
# It writes to ~/.aside (or ASIDE_HOME) and links the program into ~/.local/bin
# if your PATH has that folder. It never edits a shell file. Then it runs
# "aside setup", which asks before it changes your coding agent.
set -eu

# Filled in once there is a public release page.
default_downloads=""

fail() {
	echo "Error: $*" >&2
	exit 1
}

fetch() { # address, file
	curl --fail --silent --show-error --location --proto '=https,file' --proto-redir '=https' --output "$2" "$1" ||
		fail "could not download $1"
}

sum_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1"
	else
		shasum -a 256 "$1"
	fi | cut -d ' ' -f 1
}

download() { # address, folder
	case "$(uname -s)" in
	Darwin) system=darwin ;;
	Linux) system=linux ;;
	*) fail "there is no build for $(uname -s) yet, only for macOS and Linux" ;;
	esac
	case "$(uname -m)" in
	arm64 | aarch64) chip=arm64 ;;
	x86_64 | amd64) chip=amd64 ;;
	*) fail "there is no build for $(uname -m) yet, only for arm64 and amd64" ;;
	esac
	name="aside-$system-$chip"
	echo "Downloading $name"
	fetch "$1/checksums.txt" "$2/checksums.txt"
	fetch "$1/$name" "$2/aside"
	want=$(awk -v name="$name" '$2 == name { print $1 }' "$2/checksums.txt")
	have=$(sum_of "$2/aside")
	[ -n "$want" ] && [ "$want" = "$have" ] ||
		fail "the checksum of $name is not the published one, so it was not installed"
}

build() { # clone, folder
	command -v go >/dev/null 2>&1 || fail "building from a clone needs Go: https://go.dev/dl"
	echo "Building from $1"
	make -C "$1" build BUILD_TO="$2/aside" >/dev/null || fail "the build failed"
}

link() { # program
	case ":$PATH:" in
	*":$HOME/.local/bin:"*) ;;
	*) return 0 ;;
	esac
	place="$HOME/.local/bin/aside"
	if [ -e "$place" ]; then
		if [ "$(readlink "$place" || true)" != "$1" ]; then
			echo "Another program is at $place, so it was left alone. Call Aside with $1"
		fi
		return 0
	fi
	mkdir -p "$HOME/.local/bin"
	ln -sf "$1" "$place" # -f: a link to nowhere may still be there
	echo "Linked $place"
}

main() {
	home="${ASIDE_HOME:-$HOME/.aside}"
	case "$home" in
	/*) ;;
	*) home="$PWD/$home" ;;
	esac
	program="$home/bin/aside"
	downloads="${ASIDE_DOWNLOADS:-$default_downloads}"

	(umask 077 && mkdir -p "$home/bin")
	work=$(mktemp -d "$home/install.XXXXXX")
	trap 'rm -rf "$work"' EXIT
	trap 'exit 1' HUP INT TERM

	clone=""
	case "$0" in
	*install.sh) clone=$(cd "$(dirname "$0")" && pwd) ;;
	esac
	if [ -n "$downloads" ]; then
		download "$downloads" "$work"
	elif [ -n "$clone" ] && [ -f "$clone/cmd/aside/main.go" ]; then
		build "$clone" "$work"
	else
		fail "there is no release page yet. Run this from a clone, or set ASIDE_DOWNLOADS to the address of a release"
	fi

	chmod 755 "$work/aside"
	mv "$work/aside" "$program" # at once, also while the old one runs
	"$program" stop >/dev/null 2>&1 || true
	echo "Installed $program"
	link "$program"
	if [ "$home" != "$HOME/.aside" ]; then
		echo "Your coding agent must see ASIDE_HOME=$home too, or it will look in ~/.aside."
	fi

	# When this script comes through a pipe, the answer must come from the terminal.
	if [ -t 0 ]; then
		"$program" setup
	elif (: </dev/tty) 2>/dev/null; then
		"$program" setup </dev/tty
	else
		echo "To finish, run: $program setup"
	fi
}

# Last, so that half a download does nothing.
main
