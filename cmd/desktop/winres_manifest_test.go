package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestWindowsWinresLeavesManifestToWails(t *testing.T) {
	resources, err := os.ReadFile("winres.json")
	if err != nil {
		t.Fatalf("read Windows resource config: %v", err)
	}

	var configuredResources map[string]json.RawMessage
	if err := json.Unmarshal(resources, &configuredResources); err != nil {
		t.Fatalf("parse Windows resource config: %v", err)
	}
	if _, exists := configuredResources["RT_MANIFEST"]; exists {
		t.Fatal("winres.json must leave RT_MANIFEST to Wails' build/windows/wails.exe.manifest")
	}
	if _, err := os.Stat("build/windows/wails.exe.manifest"); err != nil {
		t.Fatalf("Wails Windows manifest is missing: %v", err)
	}
}
