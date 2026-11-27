package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed payload.zip
var payload []byte

const version = "v0.1.0-alpha.1"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	input := bufio.NewReader(os.Stdin)
	fmt.Println("Discord Mute Sync", version)
	fmt.Println("1. Install or update  2. Restore pre-Alpha build  3. Open official Vencord download page  0. Exit")
	fmt.Print("> ")
	choice, _ := input.ReadString('\n')
	choice = strings.TrimSpace(choice)
	if choice == "3" {
		if err := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), "https://vencord.dev/download").Start(); err != nil {
			fmt.Println("Open https://vencord.dev/download in your browser.")
		}
	}
	if choice == "1" || choice == "2" {
		if err := setup(choice, input); err != nil {
			fmt.Println("Setup stopped:", err)
		}
	}
	fmt.Print("Press Enter to close.")
	input.ReadString('\n')
}

func setup(choice string, input *bufio.Reader) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	base := filepath.Join(config, "Vencord")
	active := filepath.Join(base, "dist")
	original := filepath.Join(base, "mute-sync-before-alpha")
	if choice == "1" {
		if err := detectDiscord(filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord"), filepath.Join(active, "patcher.js")); err != nil {
			return err
		}
	} else if !exists(original) || !exists(filepath.Join(active, "mute-sync-alpha.txt")) {
		return errors.New("there is no active Alpha build with a pre-Alpha backup")
	}
	fmt.Println("Close Discord from the system tray first. Vencord settings will remain in place.")
	if err := ensureClosed(); err != nil {
		return err
	}
	fmt.Print("Type YES to replace the active Vencord build: ")
	confirm, _ := input.ReadString('\n')
	if strings.TrimSpace(confirm) != "YES" {
		return errors.New("cancelled")
	}
	if err := ensureClosed(); err != nil {
		return err
	}
	if choice == "2" {
		archive := filepath.Join(base, "mute-sync-removed-"+time.Now().Format("20060102-150405.000"))
		if err := swap(active, original, archive); err != nil {
			return err
		}
		fmt.Println("Previous build restored. Alpha backup:", archive)
		return nil
	}
	backup := original
	if exists(filepath.Join(active, "mute-sync-alpha.txt")) {
		if !exists(original) {
			return errors.New("the original Vencord build backup is missing")
		}
		backup = filepath.Join(base, "mute-sync-update-"+time.Now().Format("20060102-150405.000"))
	}
	staged, err := os.MkdirTemp(base, "mute-sync-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	if err := unpack(staged); err != nil {
		return err
	}
	if err := swap(active, staged, backup); err != nil {
		return err
	}
	fmt.Println("Installed. Start Discord, enable MuteSync in Vencord, then configure the server.")
	fmt.Println("Build backup:", backup)
	return nil
}

func detectDiscord(root, patcher string) error {
	if os.Getenv("LOCALAPPDATA") == "" {
		return errors.New("LOCALAPPDATA is unavailable")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return errors.New("standard Discord Desktop Stable installation not found")
	}
	var newest string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "app-") && exists(filepath.Join(root, entry.Name(), "Discord.exe")) {
			version := strings.TrimPrefix(entry.Name(), "app-")
			if newest == "" || newerVersion(version, strings.TrimPrefix(newest, "app-")) {
				newest = entry.Name()
			}
		}
	}
	if newest == "" {
		return errors.New("Discord Desktop Stable app folder not found")
	}
	resources := filepath.Join(root, newest, "resources")
	shim := filepath.Join(resources, "app.asar")
	info, err := os.Stat(shim)
	if err != nil || info.Size() > 32768 || !exists(filepath.Join(resources, "_app.asar")) || !exists(patcher) {
		return errors.New("install or repair standard Vencord first using https://vencord.dev/download")
	}
	data, err := os.ReadFile(shim)
	if err != nil {
		return err
	}
	match := regexp.MustCompile(`require\(("(?:[^"\\]|\\.)*")\)`).FindSubmatch(data)
	var configured string
	if len(match) != 2 || json.Unmarshal(match[1], &configured) != nil ||
		!strings.EqualFold(filepath.Clean(configured), filepath.Clean(patcher)) {
		return errors.New("the current Discord shim uses a different Vencord build path")
	}
	return nil
}

func ensureClosed() error {
	out, err := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "tasklist.exe"), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return fmt.Errorf("cannot check running Discord processes: %w", err)
	}
	lower := bytes.ToLower(out)
	for _, process := range []string{`"discord.exe"`, `"discordptb.exe"`, `"discordcanary.exe"`, `"discorddevelopment.exe"`} {
		if bytes.Contains(lower, []byte(process)) {
			return errors.New("a Discord desktop client is still running")
		}
	}
	return nil
}

func unpack(target string) error {
	z, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	for _, file := range z.File {
		if file.Name != filepath.Base(file.Name) || !file.Mode().IsRegular() {
			return fmt.Errorf("invalid build file %q", file.Name)
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(filepath.Join(target, file.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(dst, src)
		err = errors.Join(err, dst.Close(), src.Close())
		if err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(target, "mute-sync-alpha.txt"), []byte(version+"\n"), 0644)
}
