package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// `bw collect schedule HH:MM`: the OS runs `bw collect now` every day at that
// time. A launchd agent on macOS, a systemd user timer on Linux. No daemon of
// bw's own: the device and the app learn about the Report from the instance.
// What it writes outside ~/.bubble is recorded (installed.json) and removed by
// `bw collect unschedule` and `bw uninstall`.

const launchLabel = "space.bubble.bw.collect"

var hhmm = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

func launchPlist() string {
	return filepath.Join(userHome(), "Library", "LaunchAgents", launchLabel+".plist")
}

func systemdUnits() (service, timer string) {
	dir := filepath.Join(userHome(), ".config", "systemd", "user")
	return filepath.Join(dir, "bw-collect.service"), filepath.Join(dir, "bw-collect.timer")
}

// plistFor is the launchd agent for a time of day.
func plistFor(bin, logFile, path string, hour, minute int) string {
	esc := func(s string) string {
		return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key><array><string>%s</string><string>collect</string><string>now</string></array>
	<key>StartCalendarInterval</key><dict><key>Hour</key><integer>%d</integer><key>Minute</key><integer>%d</integer></dict>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
	<key>EnvironmentVariables</key><dict><key>PATH</key><string>%s</string><key>BW_NO_BROWSER</key><string>1</string></dict>
</dict>
</plist>
`, launchLabel, esc(bin), hour, minute, esc(logFile), esc(logFile), esc(path))
}

// unitsFor is the systemd service and timer for a time of day.
func unitsFor(bin, path string, hour, minute int) (service, timer string) {
	service = fmt.Sprintf("[Unit]\nDescription=bw checkout collect\n\n[Service]\nType=oneshot\nEnvironment=PATH=%s\nEnvironment=BW_NO_BROWSER=1\nExecStart=%s collect now\n", path, bin)
	timer = fmt.Sprintf("[Unit]\nDescription=bw checkout collect, daily\n\n[Timer]\nOnCalendar=*-*-* %02d:%02d:00\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n", hour, minute)
	return
}

func schedule(at string) error {
	m := hhmm.FindStringSubmatch(strings.TrimSpace(at))
	if m == nil {
		return fmt.Errorf("the time is HH:MM, as 18:30")
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	bin := homePath("bin", "bw")
	if !exists(bin) {
		return fmt.Errorf("bw is not installed in %s: run bw install first", bin)
	}
	logFile := homePath("logs", "collect.log")
	if err := os.MkdirAll(filepath.Dir(logFile), 0o700); err != nil {
		return err
	}
	var inst Installed
	_ = readJSON(homePath("state", "installed.json"), &inst)
	switch runtime.GOOS {
	case "darwin":
		_ = unschedule() // a new time replaces the old one
		p := launchPlist()
		if err := writeFile(p, []byte(plistFor(bin, logFile, os.Getenv("PATH"), hour, minute)), 0o644); err != nil {
			return err
		}
		if out, err := exec.Command("launchctl", "bootstrap", "gui/"+strconv.Itoa(os.Getuid()), p).CombinedOutput(); err != nil {
			return fmt.Errorf("launchctl: %v %s", err, strings.TrimSpace(string(out)))
		}
		inst.Schedule = []string{p}
	case "linux":
		_ = unschedule()
		svc, tim := systemdUnits()
		s, t := unitsFor(bin, os.Getenv("PATH"), hour, minute)
		if err := writeFile(svc, []byte(s), 0o644); err != nil {
			return err
		}
		if err := writeFile(tim, []byte(t), 0o644); err != nil {
			return err
		}
		for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", "--now", "bw-collect.timer"}} {
			if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
				return fmt.Errorf("systemctl %s: %v %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
			}
		}
		inst.Schedule = []string{svc, tim}
	default:
		return fmt.Errorf("scheduling is for macOS and Linux; run bw collect now yourself")
	}
	if err := writeJSON(homePath("state", "installed.json"), inst, 0o600); err != nil {
		return err
	}
	fmt.Printf("the checkout collect runs every day at %02d:%02d (log: %s)\n", hour, minute, logFile)
	return nil
}

func unschedule() error {
	var inst Installed
	_ = readJSON(homePath("state", "installed.json"), &inst)
	switch runtime.GOOS {
	case "darwin":
		if exists(launchPlist()) {
			_ = exec.Command("launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+launchLabel).Run()
			if err := os.Remove(launchPlist()); err != nil {
				return err
			}
			fmt.Println("the checkout collect is no longer scheduled")
		}
	case "linux":
		svc, tim := systemdUnits()
		if exists(tim) {
			_ = exec.Command("systemctl", "--user", "disable", "--now", "bw-collect.timer").Run()
			_ = os.Remove(tim)
			_ = os.Remove(svc)
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
			fmt.Println("the checkout collect is no longer scheduled")
		}
	}
	inst.Schedule = nil
	if exists(homePath("state")) {
		return writeJSON(homePath("state", "installed.json"), inst, 0o600)
	}
	return nil
}

// scheduled is the HH:MM the collect runs at, read from what is installed.
func scheduled() (string, error) {
	var b []byte
	var err error
	switch runtime.GOOS {
	case "darwin":
		b, err = os.ReadFile(launchPlist())
		if err != nil {
			return "", nil
		}
		m := regexp.MustCompile(`<key>Hour</key><integer>(\d+)</integer><key>Minute</key><integer>(\d+)</integer>`).FindSubmatch(b)
		if m == nil {
			return "", fmt.Errorf("unreadable plist")
		}
		h, _ := strconv.Atoi(string(m[1]))
		mi, _ := strconv.Atoi(string(m[2]))
		return fmt.Sprintf("%02d:%02d", h, mi), nil
	case "linux":
		_, tim := systemdUnits()
		b, err = os.ReadFile(tim)
		if err != nil {
			return "", nil
		}
		if m := regexp.MustCompile(`OnCalendar=\*-\*-\* (\d\d:\d\d)`).FindSubmatch(b); m != nil {
			return string(m[1]), nil
		}
	}
	return "", nil
}
