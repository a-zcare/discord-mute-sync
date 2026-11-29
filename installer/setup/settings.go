package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const hostedServer = "https://az-mutesync.duckdns.org"

func updatePluginSettings(data []byte, enabled bool) ([]byte, error) {
	root := make(map[string]json.RawMessage)
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("invalid Vencord settings")
	}
	var plugins, mute map[string]json.RawMessage
	if value := root["plugins"]; len(value) > 0 {
		if err := json.Unmarshal(value, &plugins); err != nil {
			return nil, err
		}
	}
	if plugins == nil {
		plugins = make(map[string]json.RawMessage)
	}
	if value := plugins["MuteSync"]; len(value) > 0 {
		if err := json.Unmarshal(value, &mute); err != nil {
			return nil, err
		}
	}
	if mute == nil {
		mute = make(map[string]json.RawMessage)
	}
	mute["enabled"], _ = json.Marshal(enabled)
	if enabled {
		if len(mute["dashboard"]) == 0 || string(mute["dashboard"]) == `""` {
			mute["dashboard"], _ = json.Marshal(hostedServer)
		}
		if len(mute["defaultGroup"]) == 0 || string(mute["defaultGroup"]) == `""` {
			mute["defaultGroup"], _ = json.Marshal("friends")
		}
	}
	plugins["MuteSync"], _ = json.Marshal(mute)
	root["plugins"], _ = json.Marshal(plugins)
	return json.MarshalIndent(root, "", "  ")
}

func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".mute-sync-settings-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
