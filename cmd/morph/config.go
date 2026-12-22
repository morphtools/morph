package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/setup"
)

var supportedAdapters = []string{"tanstack", "swr"}

// configFile is the Morph config file in the app root.
const configFile = "morph.config.json"

// defaultDocument is where morph openapi writes the OpenAPI document without "openapi" in the config.
const defaultDocument = "openapi.json"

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
	// OpenAPI is the path of the OpenAPI document, relative to the app root and with forward
	// slashes. Without it, only morph openapi writes the document.
	OpenAPI string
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
func noBasePath(config, base string) urlSetting {
	return urlSetting{
		message: fmt.Sprintf(`%s sets "basePath": %q, but %s sets no basePath. The generated client calls the wrong URLs and they fail with 404.`, configFile, base, config),
		fix:     fmt.Sprintf(`Remove "basePath" from %s and run morph generate.`, configFile),
	}
}

// loadConfig reads morph.config.json in root. Without it, every option has its default value.
func loadConfig(root string) (appConfig, error) {
	cfg, err := readConfig(root)
	if err != nil {
		return cfg, err
	}
	return cfg, cfg.checkAdapters()
}

// readConfig is loadConfig without the checks of the adapter names. morph adapter uses it, because
// it fixes an adapter that is listed without its package.
func readConfig(root string) (appConfig, error) {
	var cfg appConfig
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err == nil {
		if err := json.Unmarshal(stripBOM(data), &cfg.pkg); err != nil {
			return cfg, fmt.Errorf("package.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	data, err = os.ReadFile(filepath.Join(root, configFile))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(stripBOM(data), &fields); err != nil {
		return cfg, fmt.Errorf("%s: %w", configFile, err)
	}
	if fields == nil {
		return cfg, fmt.Errorf("%s: expected a JSON object", configFile)
	}
	for key, value := range fields {
		switch key {
		case "basePath":
			if string(value) == "null" || json.Unmarshal(value, &cfg.BasePath) != nil || !basePathPattern.MatchString(cfg.BasePath) {
				return cfg, fmt.Errorf("%s: basePath must be an empty string or a prefix such as /docs without a trailing slash", configFile)
			}
		case "trailingSlash":
			if json.Unmarshal(value, &cfg.TrailingSlash) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("%s: trailingSlash must be true or false", configFile)
			}
		case "agentFiles":
			var on bool
			if json.Unmarshal(value, &on) != nil || string(value) == "null" {
				return cfg, fmt.Errorf("%s: agentFiles must be true or false", configFile)
			}
			cfg.NoAgentFiles = !on
		case "openapi":
			const ext = ".json"
			if json.Unmarshal(value, &cfg.OpenAPI) != nil || !fs.ValidPath(cfg.OpenAPI) || strings.Contains(cfg.OpenAPI, `\`) || path.Base(cfg.OpenAPI) == ext || !strings.HasSuffix(cfg.OpenAPI, ext) {
				return cfg, fmt.Errorf("%s: openapi must be the path of a .json file in the app, such as public/openapi.json", configFile)
			}
			// The document would create the folder, and the app would then have the root layout.
			// Some file systems ignore the case of a name.
			folder, _, nested := strings.Cut(cfg.OpenAPI, "/")
			if nested && (strings.EqualFold(folder, "app") || strings.EqualFold(folder, "pages")) && layout.Detect(root).App == "src/app" {
				return cfg, fmt.Errorf(`%s: openapi must not be in %q, because Next.js does not serve src/app in an app with a root app or pages folder. Use a path such as "src/app/openapi.json/document.json" or "public/openapi.json"`, configFile, folder)
			}
		case "adapters":
			if json.Unmarshal(value, &cfg.Adapters) != nil || cfg.Adapters == nil {
				return cfg, fmt.Errorf("%s: adapters must be an array of names", configFile)
			}
		default:
			return cfg, fmt.Errorf("%s: unknown option %q", configFile, key)
		}
	}
	return cfg, nil
}

// checkAdapters checks that each adapter in the config is known, listed once, and declared in the
// package.json of the app, because the generated client imports it from the app.
func (cfg appConfig) checkAdapters() error {
	for i, name := range cfg.Adapters {
		if !slices.Contains(supportedAdapters, name) {
			return fmt.Errorf("%s: unknown adapter %q, choose tanstack or swr", configFile, name)
		}
		if slices.Contains(cfg.Adapters[:i], name) {
			return fmt.Errorf("%s: duplicate adapter %q", configFile, name)
		}
		dep := adapterPackage(name)
		if !cfg.pkg.has(dep) {
			return fmt.Errorf("%s: adapter %q requires %s, run morph adapter add %s or remove %q from adapters", configFile, name, dep, name, name)
		}
	}
	return nil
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
