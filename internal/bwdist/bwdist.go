// Package bwdist serves the `bw` CLI from the instance itself:
//
//	curl -fsSL https://<instance>/bw/install | sh
//
// The binaries are built next to the server's and embedded in it (dist/), so
// whatever way an instance updates, the bw it hands out is the one built with
// it. A server built without them (a quick dev build) says so.
package bwdist

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

//go:embed all:dist
var dist embed.FS

// Targets are the systems bw is built for.
var Targets = []string{"darwin/arm64", "darwin/amd64", "linux/arm64", "linux/amd64"}

// Register mounts the native downloads, checksums, and legacy bw installer.
// Before the web app's catch-all, whose /bw/<code> is the login approval page.
func Register(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/bw/install", install)
		se.Router.GET("/bw/BubbleBar.zip", func(e *core.RequestEvent) error {
			e.Response.Header().Set("Content-Disposition", "attachment; filename=BubbleBar.zip")
			return file(e, "BubbleBar.zip", "application/zip")
		})
		se.Router.GET("/bw/SHA256SUMS", func(e *core.RequestEvent) error { return file(e, "SHA256SUMS", "text/plain; charset=utf-8") })
		// Which bw and BubbleBar this instance serves: their own versions, not
		// the server's. They compare themselves with it to offer an update.
		se.Router.GET("/bw/versions.json", func(e *core.RequestEvent) error { return file(e, "versions.json", "application/json") })
		se.Router.GET("/bw/download/{os}/{arch}", func(e *core.RequestEvent) error {
			target := e.Request.PathValue("os") + "/" + e.Request.PathValue("arch")
			if !known(target) {
				return e.NotFoundError(fmt.Sprintf("bw is built for %s", strings.Join(Targets, ", ")), nil)
			}
			e.Response.Header().Set("Content-Disposition", "attachment; filename=bw")
			return file(e, "bw-"+strings.ReplaceAll(target, "/", "-"), "application/octet-stream")
		})
		return se.Next()
	})
}

func known(target string) bool {
	for _, t := range Targets {
		if t == target {
			return true
		}
	}
	return false
}

func file(e *core.RequestEvent, name, mime string) error {
	b, err := fs.ReadFile(dist, "dist/"+name)
	if err != nil {
		return e.NotFoundError("this instance was built without bw", nil)
	}
	e.Response.Header().Set("Content-Type", mime)
	e.Response.Header().Set("Cache-Control", "no-cache")
	_, err = e.Response.Write(b)
	return err
}

// Files lists the native packages shipped by this instance. Without a
// checksum manifest the installer cannot verify any of the downloads.
func Files() []string {
	if !Available() {
		return nil
	}
	names := []string{}
	for _, target := range Targets {
		names = append(names, "bw-"+strings.ReplaceAll(target, "/", "-"))
	}
	names = append(names, "BubbleBar.zip")
	files := []string{}
	for _, name := range names {
		if _, err := fs.Stat(dist, "dist/"+name); err == nil {
			files = append(files, name)
		}
	}
	return files
}

// Available says whether this server carries the bw checksum manifest.
func Available() bool {
	_, err := fs.Stat(dist, "dist/SHA256SUMS")
	return err == nil
}

// install is the script `curl … | sh` runs: download the binary for this
// system, check it against SHA256SUMS, put it in ~/.bubble/bin, and let
// `bw install` add the skill. It never asks for a password.
func install(e *core.RequestEvent) error {
	if !Available() {
		return e.NotFoundError("this instance was built without bw", nil)
	}
	base := bubble.BaseURL(e.App, e.Request)
	e.Response.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, err := e.Response.Write([]byte(strings.ReplaceAll(script, "{{base}}", base)))
	return err
}

const script = `#!/bin/sh
# Installs bw, Bubble Work's CLI, from {{base}} into ~/.bubble/bin.
set -eu
base="{{base}}"
case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) echo "bw: $(uname -s) is not supported" >&2; exit 1 ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; *) echo "bw: $(uname -m) is not supported" >&2; exit 1 ;; esac
dir="${BW_HOME:-$HOME/.bubble}/bin"
mkdir -p "$dir"
tmp="$dir/bw.download"
curl -fsSL "$base/bw/download/$os/$arch" -o "$tmp"
want="$(curl -fsSL "$base/bw/SHA256SUMS" | awk -v f="bw-$os-$arch" '$2 == f { print $1 }')"
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$tmp" | awk '{print $1}')"; else got="$(shasum -a 256 "$tmp" | awk '{print $1}')"; fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then rm -f "$tmp"; echo "bw: the download does not match its checksum: nothing installed" >&2; exit 1; fi
chmod +x "$tmp"
mv "$tmp" "$dir/bw"
BW_FROM_INSTALLER=1 "$dir/bw" install
echo
echo "next: bw login $base"
`
