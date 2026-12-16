package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/setup"
)

var supportedAdapters = []string{"tanstack", "swr"}

const (
	// configFile is the Morph config file in the app root.
	configFile = "morph.config.json"
	// legacyConfigFile is the name of the config file up to Morph 0.1.1. In an app without a src
	// folder, the bundlers of Next.js resolve the import "@/morph" to this file before the
	// generated client folder morph, so the client is undefined at runtime.
	legacyConfigFile = "morph.json"
)

// basePathPattern matches the basePath values that morph.config.json accepts.
var basePathPattern = regexp.MustCompile(`^(/[a-zA-Z0-9_-]+)*$`)

// unsupportedBasePath explains that the basePath of the Next.js config, which basePathPattern
// rejects, cannot go into morph.config.json.
func unsupportedBasePath(config, base string) string {
	return fmt.Sprintf(`%s sets basePath: %q, which Morph does not support. Morph supports only basePath segments with letters, digits, "_" and "-", such as "/docs". The generated client calls the wrong URLs and they fail with 404.`, config, base)
}

type appConfig struct {
	pkg      packageJSON
	BasePath string
	Adapters []string
	// TrailingSlash makes generated client paths end with a slash, for trailingSlash: true in
	// next.config. Next.js redirects requests without it, and the client does not follow redirects.
	// At call time the client leaves the slash out after a last segment that looks like a file
	// name, such as v1.0, because Next.js redirects that URL the other way.
	TrailingSlash bool
	// NoAgentFiles is "agentFiles": false. Then init and dev do not change AGENTS.md or CLAUDE.md.
	NoAgentFiles bool
}

// stripBOM removes a UTF-8 byte order mark, which some Windows editors write and JSON rejects.
func stripBOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
}

// unknownURLSetting explains that Morph cannot read basePath or trailingSlash in the Next.js config,
// so it cannot compare the value with the one of morph.config.json.
func unknownURLSetting(config, setting string) string {
	effect := "the generated client calls the wrong URLs and they fail with 404"
	if setting == "trailingSlash" {
		effect = "Next.js redirects the client requests and the calls fail"
	}
	return fmt.Sprintf(`Morph cannot read %s in %s, so it cannot compare it with "%s" in %s. Keep both equal: if they differ, %s. %s`, setting, config, setting, configFile, effect, setup.ReadableSettings)
}

// noBasePath explains that morph.config.json sets a base path, but the Next.js config sets none.
func noBasePath(config, base string) string {
	return fmt.Sprintf(`%s sets "basePath": %q, but %s sets no basePath. The generated client calls the wrong URLs and they fail with 404. Remove "basePath" from %s and run morph generate.`, configFile, base, config, configFile)
}

// diagnosticError is an error with its own MORPH code and fix.
type diagnosticError struct{ code, message, fix string }

func (e diagnosticError) Error() string { return e.message }

// legacyConfig checks for morph.json, the old name of the config file. Morph never reads it: an
// app with only morph.json gets an error that asks to rename it, because in the root layout the
// file breaks the import "@/morph" at runtime. Next to morph.config.json, it is a warning in the
// src layout and an error in the root layout.
func legacyConfig(root string) (warning string, err error) {
	if _, err := os.Stat(filepath.Join(root, legacyConfigFile)); os.IsNotExist(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	_, err = os.Stat(filepath.Join(root, configFile))
	switch {
	case os.IsNotExist(err):
		return "", diagnosticError{"MORPH501", legacyConfigFile + " is the old name of the Morph config file. Morph reads only " + configFile + ".", "Run " + initCommand(root) + " to rename " + legacyConfigFile + " to " + configFile + "."}
	case err != nil:
		return "", err
	}
	both := "Morph reads " + configFile + " and ignores " + legacyConfigFile + "."
	fix := "Move the options that you need from " + legacyConfigFile + " to " + configFile + ", then delete " + legacyConfigFile + "."
	// In the root layout the client folder is morph, next to the file.
	if layout.Detect(root).Client == "morph" {
		return "", diagnosticError{"MORPH501", both + ` Next.js resolves the import "@/morph" to ` + legacyConfigFile + " instead of the generated client in morph, so api is undefined at runtime.", fix}
	}
	return both + " " + fix, nil
}

// loadConfig reads morph.config.json in root. Without it, every option has its default value.
func loadConfig(root string) (appConfig, error) {
	return readConfig(root, configFile)
}

// readConfig reads the config file in root.
func readConfig(root, file string) (appConfig, error) {
	var cfg appConfig
	var pkg struct {
		packageJSON
		Morph json.RawMessage
	}
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err == nil {
		if err := json.Unmarshal(stripBOM(data), &pkg); err != nil {
			return cfg, fmt.Errorf("package.json: %w", err)
		}
		cfg.pkg = pkg.packageJSON
		if pkg.Morph != nil {
			return cfg, fmt.Errorf("move the contents of the morph object from package.json to %s and remove the old key", configFile)
		}
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	data, err = os.ReadFile(filepath.Join(root, file))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(stripBOM(data), &fields); err != nil {
		return cfg, fmt.Errorf("%s: %w", file, err)
	}
	if fields == nil {
		return cfg, fmt.Errorf("%s: expected a JSON object", file)
	}
	for key, value := range fields {
		switch key {
		case "basePath":
			if string(value) == "null" || json.Unmarshal(value, &cfg.BasePath) != nil || !basePathPattern.MatchString(cfg.BasePath) {
				return cfg, fmt.Errorf("%s: basePath must be an empty string or a prefix such as /docs without a trailing slash", file)
			}
		case "trailingSlash":
			if json.Unmarshal(value, &cfg.TrailingSlash) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("%s: trailingSlash must be true or false", file)
			}
		case "agentFiles":
			var on bool
			if json.Unmarshal(value, &on) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("%s: agentFiles must be true or false", file)
			}
			cfg.NoAgentFiles = !on
		case "adapters":
			if json.Unmarshal(value, &cfg.Adapters) != nil || cfg.Adapters == nil {
				return cfg, fmt.Errorf("%s: adapters must be an array of names", file)
			}
		default:
			return cfg, fmt.Errorf("%s: unknown option %q", file, key)
		}
	}
	for i, name := range cfg.Adapters {
		if !slices.Contains(supportedAdapters, name) {
			return cfg, fmt.Errorf("%s: unknown adapter %q, choose tanstack or swr", file, name)
		}
		if slices.Contains(cfg.Adapters[:i], name) {
			return cfg, fmt.Errorf("%s: duplicate adapter %q", file, name)
		}
		dep := "@morphtools/" + name
		if !pkg.has(dep) {
			return cfg, fmt.Errorf("%s: adapter %q requires %s, install it in the app or remove %q from adapters", file, name, dep, name)
		}
	}
	return cfg, nil
}

// fileName matches a last URL segment that looks like a file name, such as v1.0. With
// trailingSlash: true, Next.js serves such a URL without the final slash and redirects the URL with
// the slash to it. The client applies the same rule to the URLs that it sends.
var fileName = regexp.MustCompile(`^[^/]+\.\w+$`)

// routePath returns the URL path of a route as Next.js serves it, with the base path, and with the
// trailing slash of trailingSlash: true unless the last segment looks like a file name.
func (cfg appConfig) routePath(path string) string {
	if cfg.TrailingSlash && !fileName.MatchString(path[strings.LastIndex(path, "/")+1:]) {
		path += "/"
	}
	return cfg.BasePath + path
}
