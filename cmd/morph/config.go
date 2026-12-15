package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

var supportedAdapters = []string{"tanstack", "swr"}

// basePathPattern matches the basePath values that morph.json accepts.
var basePathPattern = regexp.MustCompile(`^(/[a-zA-Z0-9_-]+)*$`)

// unsupportedBasePath explains that the basePath of the Next.js config, which basePathPattern
// rejects, cannot go into morph.json.
func unsupportedBasePath(config, base string) string {
	return fmt.Sprintf(`%s sets basePath: %q, which Morph does not support. Morph supports only basePath segments with letters, digits, "_" and "-", such as "/docs". The generated client calls the wrong URLs and they fail with 404.`, config, base)
}

type appConfig struct {
	BasePath string
	Adapters []string
	// TrailingSlash makes generated client paths end with a slash, for trailingSlash: true in
	// next.config. Next.js redirects requests without it, and the client does not follow redirects.
	TrailingSlash bool
	// NoAgentFiles is "agentFiles": false. Then init and dev do not change AGENTS.md or CLAUDE.md.
	NoAgentFiles bool
}

// stripBOM removes a UTF-8 byte order mark, which some Windows editors write and JSON rejects.
func stripBOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
}

func loadConfig(root string) (appConfig, error) {
	var cfg appConfig
	var pkg struct {
		Dependencies, DevDependencies map[string]string
		Morph                         json.RawMessage
	}
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err == nil {
		if err := json.Unmarshal(stripBOM(data), &pkg); err != nil {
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
	if err := json.Unmarshal(stripBOM(data), &fields); err != nil {
		return cfg, fmt.Errorf("morph.json: %w", err)
	}
	if fields == nil {
		return cfg, fmt.Errorf("morph.json: expected a JSON object")
	}
	for key, value := range fields {
		switch key {
		case "basePath":
			if string(value) == "null" || json.Unmarshal(value, &cfg.BasePath) != nil || !basePathPattern.MatchString(cfg.BasePath) {
				return cfg, fmt.Errorf("morph.json: basePath must be an empty string or a prefix such as /docs without a trailing slash")
			}
		case "trailingSlash":
			if json.Unmarshal(value, &cfg.TrailingSlash) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("morph.json: trailingSlash must be true or false")
			}
		case "agentFiles":
			var on bool
			if json.Unmarshal(value, &on) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("morph.json: agentFiles must be true or false")
			}
			cfg.NoAgentFiles = !on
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
