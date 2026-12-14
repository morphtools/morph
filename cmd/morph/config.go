package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/morphtools/morph/internal/editor"
)

var supportedAdapters = []string{"tanstack", "swr"}

type appConfig struct {
	BasePath string
	Adapters []string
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
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return cfg, fmt.Errorf("morph.json: %w", err)
	}
	if fields == nil {
		return cfg, fmt.Errorf("morph.json: expected a JSON object")
	}
	for key, value := range fields {
		switch key {
		case "basePath":
			if string(value) == "null" || json.Unmarshal(value, &cfg.BasePath) != nil || !regexp.MustCompile(`^(/[a-zA-Z0-9_-]+)*$`).MatchString(cfg.BasePath) {
				return cfg, fmt.Errorf("morph.json: basePath must be an empty string or a prefix such as /docs without a trailing slash")
			}
		case "adapters":
			if json.Unmarshal(value, &cfg.Adapters) != nil || cfg.Adapters == nil {
				return cfg, fmt.Errorf("morph.json: adapters must be an array of names")
			}
		default:
			return cfg, fmt.Errorf("morph.json: unknown option %q", key)
		}
	}
	for i, name := range cfg.Adapters {
		if !slices.Contains(supportedAdapters, name) {
			return cfg, fmt.Errorf("morph.json: unknown adapter %q, choose tanstack or swr", name)
		}
		if slices.Contains(cfg.Adapters[:i], name) {
			return cfg, fmt.Errorf("morph.json: duplicate adapter %q", name)
		}
		dep := "@morphtools/" + name
		if pkg.Dependencies[dep] == "" && pkg.DevDependencies[dep] == "" {
			return cfg, fmt.Errorf("morph.json: adapter %q requires %s, install it in the app or remove %q from adapters", name, dep, name)
		}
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
	if _, err := f.WriteString("{\n\t\"basePath\": \"\",\n\t\"adapters\": []\n}\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
