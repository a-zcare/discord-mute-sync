package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func findDiscord(root string) (string, error) {
	if os.Getenv("LOCALAPPDATA") == "" {
		return "", errors.New("LOCALAPPDATA is unavailable")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", errors.New("standard Discord Desktop Stable installation not found")
	}
	var newest, upstreamChoice string
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "app-") {
			continue
		}
		if exists(filepath.Join(root, entry.Name(), "resources")) && entry.Name() > upstreamChoice {
			upstreamChoice = entry.Name()
		}
		if exists(filepath.Join(root, entry.Name(), "Discord.exe")) {
			candidate := strings.TrimPrefix(entry.Name(), "app-")
			if newest == "" || newerVersion(candidate, strings.TrimPrefix(newest, "app-")) {
				newest = entry.Name()
			}
		}
	}
	if newest == "" {
		return "", errors.New("Discord Desktop Stable app folder not found")
	}
	if newest != upstreamChoice {
		return "", errors.New("Discord version directories are ambiguous; complete the Discord update first")
	}
	return filepath.Join(root, newest, "Discord.exe"), nil
}

func detectDiscord(executable, patcher string) error {
	resources := filepath.Join(filepath.Dir(executable), "resources")
	shim := filepath.Join(resources, "app.asar")
	info, err := os.Stat(shim)
	if err != nil || info.Size() > 32768 || !exists(filepath.Join(resources, "_app.asar")) {
		return errors.New("standard Vencord loader not found")
	}
	data, err := os.ReadFile(shim)
	if err != nil {
		return err
	}
	match := regexp.MustCompile(`require\(("(?:[^"\\]|\\.)*")\)`).FindSubmatch(data)
	var configured string
	if len(match) != 2 || json.Unmarshal(match[1], &configured) != nil ||
		!strings.EqualFold(filepath.Clean(configured), filepath.Clean(patcher)) {
		return errors.New("Discord uses a different Vencord build path")
	}
	return nil
}

func ensureClosed() error {
	command := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "tasklist.exe"), "/FO", "CSV", "/NH")
	out, err := command.Output()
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
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	for _, file := range archive.File {
		if file.Name == "VencordInstallerCli.exe" {
			continue
		}
		if file.Name != filepath.Base(file.Name) || !file.Mode().IsRegular() {
			return fmt.Errorf("invalid build file %q", file.Name)
		}
		source, err := file.Open()
		if err != nil {
			return err
		}
		destination, err := os.OpenFile(filepath.Join(target, file.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			_ = source.Close()
			return err
		}
		_, copyErr := io.Copy(destination, source)
		closeErr := errors.Join(destination.Close(), source.Close())
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(target, "mute-sync-alpha.txt"), []byte(version+"\n"), 0644)
}
