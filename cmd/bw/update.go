package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// `bw update`: the bw the instance serves, if it is not this one. The instance
// embeds the bw built with it, so after it updates, bw follows it. The
// download is checked against the instance's SHA256SUMS before it replaces
// anything. Only a legacy installation refreshes its /bubble skill and settings.
func cmdUpdate(args []string) {
	cur, err := loadLogins().current()
	check(err)
	base := baseOf(cur.Endpoint)
	name := "bw-" + runtime.GOOS + "-" + runtime.GOARCH
	sums, err := fetch(base + "/bw/SHA256SUMS")
	check(err)
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == name {
			want = f[0]
		}
	}
	if want == "" {
		fatal(1, "%s serves no bw for %s/%s", hostOf(cur.Endpoint), runtime.GOOS, runtime.GOARCH)
	}
	target := homePath("bin", "bw")
	if mine, err := fileSum(target); err == nil && mine == want {
		fmt.Printf("bw is current (%s)\n", version)
		return
	}
	bin, err := fetch(base + "/bw/download/" + runtime.GOOS + "/" + runtime.GOARCH)
	check(err)
	sum := sha256.Sum256(bin)
	if hex.EncodeToString(sum[:]) != want {
		fatal(1, "the download does not match its checksum: nothing replaced")
	}
	check(writeFile(target, bin, 0o755))
	fmt.Printf("updated %s from %s\n", target, hostOf(cur.Endpoint))
	if _, err := os.Stat(homePath("state", "installed.json")); err == nil {
		cmd := exec.Command(target, "install")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		_ = cmd.Run()
	}
}

func fetch(url string) ([]byte, error) {
	res, err := (&http.Client{Timeout: 2 * time.Minute}).Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s answered %d", url, res.StatusCode)
	}
	return io.ReadAll(res.Body)
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
