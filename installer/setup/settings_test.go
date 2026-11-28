package main

import (
	"encoding/json"
	"testing"
)

func TestInstallerPreservesOtherSettings(t *testing.T) {
	input := []byte(`{"plugins":{"MuteSync":{"dashboard":"https://custom.example","autoMute":true},"Example":{"enabled":true,"id":999999999999999999}},"theme":"dark"}`)
	installed, err := updatePluginSettings(input, true)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Plugins map[string]map[string]json.RawMessage
		Theme   string
	}
	if err := json.Unmarshal(installed, &config); err != nil {
		t.Fatal(err)
	}
	if config.Theme != "dark" || string(config.Plugins["Example"]["id"]) != "999999999999999999" ||
		string(config.Plugins["MuteSync"]["dashboard"]) != `"https://custom.example"` ||
		string(config.Plugins["MuteSync"]["defaultGroup"]) != `"friends"` ||
		string(config.Plugins["MuteSync"]["enabled"]) != "true" {
		t.Fatalf("unexpected settings: %s", installed)
	}
	disabled, err := updatePluginSettings(installed, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(disabled, &config); err != nil || string(config.Plugins["MuteSync"]["enabled"]) != "false" ||
		string(config.Plugins["MuteSync"]["autoMute"]) != "true" {
		t.Fatalf("unexpected settings on uninstall: %s %v", disabled, err)
	}
}
