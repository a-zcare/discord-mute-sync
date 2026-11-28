package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run this Windows-only integration test against a disposable copy of a genuine
// Discord Desktop Stable installation by setting MUTESYNC_DISCORD_FIXTURE to
// that copy's LOCALAPPDATA\Discord directory. No live Discord directory is used.
func TestInstallUpdateRepairUninstallOnDiscordFixture(t *testing.T) {
	root := os.Getenv("MUTESYNC_DISCORD_FIXTURE")
	if root == "" {
		t.Skip("set MUTESYNC_DISCORD_FIXTURE to an isolated Discord Stable copy")
	}
	executable, err := findDiscord(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := detectDiscord(executable, filepath.Join(t.TempDir(), "missing-patcher.js")); err == nil {
		t.Fatal("fixture already has the Vencord loader; test requires a clean Discord copy")
	}

	localData := filepath.Dir(root)
	configData := filepath.Join(t.TempDir(), "Roaming")
	if err := os.MkdirAll(configData, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", localData)
	t.Setenv("APPDATA", configData)
	oldCloseCheck, oldLauncher := ensureDiscordClosed, launchInstalledApps
	ensureDiscordClosed = func() error { return nil }
	launchInstalledApps = func(string) error { return nil }
	t.Cleanup(func() { ensureDiscordClosed, launchInstalledApps = oldCloseCheck, oldLauncher })

	base := filepath.Join(configData, "Vencord")
	installed := false
	defer func() {
		if !installed {
			return
		}
		rollbackDir, err := os.MkdirTemp(filepath.Dir(base), "mutesync-test-rollback-")
		if err != nil {
			t.Errorf("could not create rollback workspace: %v", err)
			return
		}
		if err := officialInstaller(rollbackDir, base, "-uninstall"); err != nil {
			t.Errorf("could not restore disposable Discord fixture after test failure: %v", err)
		}
		_ = os.RemoveAll(rollbackDir)
	}()
	settingsDir := filepath.Join(base, "settings")
	if err := os.MkdirAll(settingsDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(base, "dist"), 0700); err != nil {
		t.Fatalf("create empty Vencord dist fixture: %v", err)
	}
	prior := []byte(`{"plugins":{"UnrelatedPlugin":{"enabled":true,"value":7}}}`)
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), prior, 0600); err != nil {
		t.Fatal(err)
	}

	for _, action := range []string{"install", "update", "repair"} {
		if err := apply(action, true, true); err != nil {
			t.Fatalf("%s failed: %v", action, err)
		}
		installed = true
		if err := detectDiscord(executable, filepath.Join(base, "dist", "patcher.js")); err != nil {
			t.Fatalf("Vencord loader verification after %s: %v", action, err)
		}
		renderer, err := os.ReadFile(filepath.Join(base, "dist", "renderer.js"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(renderer), "mute-sync.alpha2") {
			t.Fatalf("Mute Sync plugin not found after %s", action)
		}
		settings, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(settings, &root); err != nil {
			t.Fatal(err)
		}
		plugins := root["plugins"].(map[string]any)
		if plugins["UnrelatedPlugin"].(map[string]any)["value"] != float64(7) {
			t.Fatalf("unrelated Vencord settings were not preserved after %s", action)
		}
		if plugins["MuteSync"].(map[string]any)["enabled"] != true {
			t.Fatalf("MuteSync is not enabled after %s", action)
		}
	}
	if err := apply("uninstall", false, false); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	installed = false
	if err := detectDiscord(executable, filepath.Join(base, "dist", "patcher.js")); err == nil {
		t.Fatal("Vencord patch remained after uninstall")
	}
	if exists(filepath.Join(base, "dist", "mute-sync-alpha.txt")) {
		t.Fatal("Mute Sync build remained after uninstall")
	}
	if exists(filepath.Join(base, "dist", "renderer.js")) {
		t.Fatal("Mute Sync Vencord build remained after uninstall")
	}
	settings, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var finalSettings map[string]any
	if err := json.Unmarshal(settings, &finalSettings); err != nil {
		t.Fatal(err)
	}
	plugins := finalSettings["plugins"].(map[string]any)
	if plugins["UnrelatedPlugin"].(map[string]any)["enabled"] != true || plugins["MuteSync"].(map[string]any)["enabled"] != false {
		t.Fatalf("uninstall did not preserve other settings and disable MuteSync: %s", settings)
	}
}
