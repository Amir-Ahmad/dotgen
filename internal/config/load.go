package config

import (
	"bytes"
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
)

// Load loads a Config from a file and returns it
func Load(path string) (Config, error) {
	if path == "" {
		return Config{}, fmt.Errorf("config path must be set")
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("reading config file %s: %w", path, err)
	}

	// Read config file version first
	vPath, err := yaml.PathString("$.version")
	if err != nil {
		return Config{}, err
	}

	var version int
	if err := vPath.Read(bytes.NewReader(contents), &version); err != nil {
		return Config{}, fmt.Errorf("error reading version from config file: %w", err)
	}

	// For now we are just expecting a static hardcoded version.
	if version != ConfigVersion {
		return Config{}, fmt.Errorf("unsupported config version: %d", version)
	}

	var config Config
	if err := yaml.UnmarshalWithOptions(contents, &config, yaml.Strict()); err != nil {
		return Config{}, fmt.Errorf("decoding config: %w", err)
	}

	return config, nil
}

func LoadVars(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Vars map[string]any `yaml:"vars"`
	}
	if err := yaml.UnmarshalWithOptions(data, &doc, yaml.Strict()); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	if doc.Vars == nil {
		return nil, fmt.Errorf("%s: expected a vars map", path)
	}
	vars := make(map[string]string, len(doc.Vars))
	for k, v := range doc.Vars {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: variable %q must be a string", path, k)
		}
		vars[k] = s
	}
	return vars, nil
}
