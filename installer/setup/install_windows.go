package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

var userPluginPath = regexp.MustCompile(`src/userplugins/[a-zA-Z0-9_.-]+`)

var ensureDiscordClosed = ensureClosed
var launchInstalledApps = func(discordExecutable string) error {
	var launchErr error
	if err := exec.Command(discordExecutable).Start(); err != nil {
		launchErr = fmt.Errorf("Installed, but Discord could not start: %w", err)
	}
	explorer := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	if err := exec.Command(explorer, hostedServer).Start(); err != nil {
		launchErr = errors.Join(launchErr, fmt.Errorf("Open the dashboard manually at %s: %w", hostedServer, err))
	}
	return launchErr
}

const officialVencordCLIHash = "cec1ec06df7a90604c8d89fc32cdd6b4aa5fc9e81890bfea14fbc2d03e071556"

func apply(action string, allowVencord, allowServer bool) error {
	if action != "install" && action != "update" && action != "repair" && action != "uninstall" {
		return errors.New("unknown setup action")
	}
	log.Printf("Starting action=%s", action)
	removing := action == "uninstall"
	if !removing && !allowServer {
		return errors.New("Confirm the server before continuing / Подтвердите сервер")
	}
	if err := ensureDiscordClosed(); err != nil {
		return fmt.Errorf("%w. Close Discord from the tray / Закройте Discord через трей", err)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	base := filepath.Join(config, "Vencord")
	active := filepath.Join(base, "dist")
	original := filepath.Join(base, "mute-sync-before-alpha")
	emptyBuild, err := emptyDirectory(active)
	if err != nil {
		return fmt.Errorf("check existing Vencord dist directory: %w", err)
	}
	if emptyBuild {
		log.Printf("Found empty Vencord dist directory; treating it as no installed build")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	lockPath := filepath.Join(base, "mute-sync-setup.lock")
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("Another setup is running or left %s: %w", lockPath, err)
	}
	lock.Close()
	defer os.Remove(lockPath)

	executable, err := findDiscord(filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord"))
	if err != nil {
		return err
	}
	standard := detectDiscord(executable, filepath.Join(active, "patcher.js")) == nil
	log.Printf("Discord executable resolved; standard Vencord loader detected=%t", standard)
	resources := filepath.Join(filepath.Dir(executable), "resources")
	if !standard && exists(filepath.Join(resources, "_app.asar")) {
		return errors.New("Existing Discord modification or unknown Vencord path / Обнаружена другая модификация Discord")
	}
	installedAlpha := exists(filepath.Join(active, "mute-sync-alpha.txt"))
	fresh := exists(filepath.Join(active, "mute-sync-owns-loader"))
	if removing && (!installedAlpha || (!fresh && !exists(original))) {
		return errors.New("No supported Alpha installation to remove / Поддерживаемая установка Alpha не найдена")
	}
	if !removing && !standard && !allowVencord {
		return errors.New("Allow the bundled Vencord installer / Разрешите установку Vencord")
	}
	debugLogf("MuteSync user data directory: %s", base)
	if !removing && exists(active) && !emptyBuild {
		renderer, err := os.ReadFile(filepath.Join(active, "renderer.js"))
		if err != nil && action != "repair" {
			return fmt.Errorf("Existing build cannot be checked, use Repair only for MuteSync: %w", err)
		}
		if err != nil && !installedAlpha {
			return errors.New("Unknown build cannot be repaired safely")
		}
		if hasOtherUserPlugins(renderer, installedAlpha) {
			return errors.New("Custom user plugins found; existing build preserved / Существующая сборка с пользовательскими плагинами сохранена")
		}
	}
	settingsDir := filepath.Join(base, "settings")
	settings := filepath.Join(settingsDir, "settings.json")
	prior, err := os.ReadFile(settings)
	hadSettings := err == nil
	if errors.Is(err, os.ErrNotExist) {
		prior = []byte("{}")
	} else if err != nil {
		return err
	}
	updated, err := updatePluginSettings(prior, !removing)
	if err != nil {
		return fmt.Errorf("existing settings could not be read: %w", err)
	}
	backup, err := os.MkdirTemp(base, "mute-sync-backup-")
	if err != nil {
		return err
	}
	if hadSettings {
		if err := os.WriteFile(filepath.Join(backup, "settings.json"), prior, 0600); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(settingsDir, 0700); err != nil {
		return err
	}
	if err := ensureDiscordClosed(); err != nil {
		return err
	}
	if removing {
		archive := filepath.Join(backup, "dist")
		if fresh && standard {
			log.Printf("Removing Vencord loader previously installed by MuteSync")
			if err := officialInstaller(backup, base, "-uninstall"); err != nil {
				return err
			}
		}
		if fresh {
			if err := os.Rename(active, archive); err != nil {
				return errors.Join(err, reinstallIfNeeded(standard, backup, base))
			}
		} else if err := swap(active, original, archive); err != nil {
			return err
		}
		if err := replaceFile(settings, updated); err != nil {
			if fresh {
				return errors.Join(err, os.Rename(archive, active), reinstallIfNeeded(standard, backup, base))
			}
			return errors.Join(err, swap(active, archive, original))
		}
		return nil
	}
	staged, err := os.MkdirTemp(base, "mute-sync-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	if err := unpack(staged); err != nil {
		return err
	}
	log.Printf("Extracted embedded MuteSync build to a staging directory")
	if err := os.WriteFile(filepath.Join(staged, "package.json"), []byte("{}"), 0644); err != nil {
		return err
	}
	useCleanLoader := fresh || (!standard && (!exists(active) || emptyBuild))
	if useCleanLoader {
		if err := os.WriteFile(filepath.Join(staged, "mute-sync-owns-loader"), nil, 0600); err != nil {
			return err
		}
	}
	saved := filepath.Join(backup, "dist")
	hadBuild := exists(active) && !emptyBuild
	if hadBuild && !installedAlpha && !exists(original) {
		saved = original
	}
	if hadBuild {
		if err := swap(active, staged, saved); err != nil {
			return err
		}
	} else {
		if emptyBuild {
			if err := os.Remove(active); err != nil {
				return fmt.Errorf("remove empty Vencord dist directory: %w", err)
			}
		}
		if err := os.Rename(staged, active); err != nil {
			return err
		}
	}
	patchedHere := false
	restore := func(cause error) error {
		var restoreShim error
		if patchedHere {
			restoreShim = officialInstaller(backup, base, "-uninstall")
		}
		if hadBuild {
			return errors.Join(cause, restoreShim, swap(active, saved, filepath.Join(backup, "failed-dist")))
		}
		return errors.Join(cause, restoreShim, os.Rename(active, filepath.Join(backup, "failed-dist")))
	}
	if !standard {
		log.Printf("Launching checksum-verified official Vencord Installer CLI")
		err := officialInstaller(backup, base, "-install")
		patchedHere = detectDiscord(executable, filepath.Join(active, "patcher.js")) == nil
		if err != nil {
			return restore(err)
		}
		if !patchedHere {
			return restore(errors.New("Vencord did not install the expected loader"))
		}
		log.Printf("Vencord patcher verification passed")
	}
	if err := replaceFile(settings, updated); err != nil {
		return restore(err)
	}
	log.Printf("Enabled MuteSync and retained unrelated Vencord settings")
	return launchInstalledApps(executable)
}

func hasOtherUserPlugins(renderer []byte, installedAlpha bool) bool {
	for _, match := range userPluginPath.FindAll(renderer, -1) {
		if !installedAlpha || string(match) != "src/userplugins/muteSync.discordDesktop" {
			return true
		}
	}
	return false
}

func reinstallIfNeeded(standard bool, dir, base string) error {
	if !standard {
		return nil
	}
	return officialInstaller(dir, base, "-install")
}

func officialInstaller(dir, base, action string) error {
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	file, err := archive.Open("VencordInstallerCli.exe")
	if err != nil {
		return err
	}
	defer file.Close()
	cliBytes, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("read embedded Vencord CLI: %w", err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(cliBytes)) != officialVencordCLIHash {
		return errors.New("embedded Vencord Installer CLI failed its upstream SHA256 verification")
	}
	executable := filepath.Join(dir, "VencordInstallerCli.exe")
	out, err := os.OpenFile(executable, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = out.Write(cliBytes)
	err = errors.Join(err, out.Close())
	if err != nil {
		os.Remove(executable)
		return err
	}
	defer os.Remove(executable)
	command := exec.Command(executable, action, "-branch", "stable")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	for _, value := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(value), "VENCORD_USER_DATA_DIR=") && !strings.HasPrefix(strings.ToUpper(value), "VENCORD_DEV_INSTALL=") {
			command.Env = append(command.Env, value)
		}
	}
	command.Env = append(command.Env, "VENCORD_USER_DATA_DIR="+base, "VENCORD_DEV_INSTALL=1")
	if output, err := command.CombinedOutput(); err != nil {
		log.Printf("Vencord Installer CLI failed: %v", err)
		debugLogf("Vencord Installer CLI output: %s", strings.TrimSpace(string(output)))
		return fmt.Errorf("Vencord Installer: %w\n%s", err, output)
	}
	log.Printf("Vencord Installer CLI completed successfully (%s)", action)
	return nil
}

func listPayloadFiles() ([]string, error) {
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(archive.File))
	for _, file := range archive.File {
		if file.Name == "" || file.Name != filepath.Base(file.Name) || !file.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid build file %q", file.Name)
		}
		names = append(names, file.Name)
	}
	return names, nil
}

func verifyPayloadContents() error {
	names, err := listPayloadFiles()
	if err != nil {
		return err
	}
	required := []string{"VencordInstallerCli.exe", "patcher.js", "renderer.js"}
	for _, name := range required {
		if !slices.Contains(names, name) {
			return fmt.Errorf("embedded package is missing required file %q", name)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	cli, err := archive.Open("VencordInstallerCli.exe")
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(cli)
	closeErr := cli.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != officialVencordCLIHash {
		return errors.New("embedded Vencord Installer CLI SHA256 does not match the official release")
	}
	return nil
}
