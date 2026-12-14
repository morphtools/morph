package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/morphtools/morph/internal/editor"
)

type appConfig struct {
	BasePath                      string
	Dependencies, DevDependencies map[string]string
}

func loadConfig(root string) (appConfig, error) {
	var cfg appConfig
	var pkg struct {
		Dependencies, DevDependencies map[string]string
		Morph                         json.RawMessage
	}
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err == nil {
		if err := json.Unmarshal(data, &pkg); err != nil {
			return cfg, fmt.Errorf("package.json: %w", err)
		}
		if pkg.Morph != nil {
			return cfg, fmt.Errorf("move the contents of the morph object from package.json to morph.json and remove the old key")
		}
		cfg.Dependencies, cfg.DevDependencies = pkg.Dependencies, pkg.DevDependencies
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	data, err = os.ReadFile(filepath.Join(root, "morph.json"))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var fields map[string]*string
	if err := json.Unmarshal(data, &fields); err != nil {
		return cfg, fmt.Errorf("morph.json: %w", err)
	}
	if fields == nil {
		return cfg, fmt.Errorf("morph.json: expected a JSON object")
	}
	for key, value := range fields {
		if key != "basePath" {
			return cfg, fmt.Errorf("morph.json: unknown option %q", key)
		}
		if value == nil || !regexp.MustCompile(`^(/[a-zA-Z0-9_-]+)*$`).MatchString(*value) {
			return cfg, fmt.Errorf("morph.json: basePath must be an empty string or a prefix such as /docs without a trailing slash")
		}
		cfg.BasePath = *value
	}
	return cfg, nil
}

func initApp(root, workspace string) error {
	if _, err := loadConfig(root); err != nil {
		return err
	}
	if err := editor.Init(root, workspace); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(root, "morph.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.WriteString("{\n\t\"basePath\": \"\"\n}\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
