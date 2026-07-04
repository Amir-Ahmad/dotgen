package config

import (
	"bytes"
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
)

const ConfigVersion = 1

type Config struct {
	Version   int        `yaml:"version"`
	Templates []Template `yaml:"templates"`

	// path to a variables file to load.
	// variables can be referenced with "${foo}" or "${var::foo}"
	// builtin variables: os, arch, hostname
	VarsFile string `yaml:"varsFile"`

	// Variants can be used to pick one file from many,
	// they are evaluated in order, and the first matching one will be used.
	// e.g. [".${hostname}", ".${os}"] will prefer a hostname match over os.
	Variants []Variant `yaml:"variants"`

	// Deploy contains a list of all dotfile directories to copy/template/symlink
	Deploy []Deploy `yaml:"deploy"`
}

type Template struct {
	// Match is a glob to apply go templating to.
	// e.g. "**/*.tmpl"
	Match string `yaml:"match"`
	// TrimSuffix strips a string from the suffix of templated destination.
	// e.g. foo.yaml.tmpl with trimSuffix ".tmpl" results in foo.yaml
	TrimSuffix string `yaml:"trimSuffix"`
	// Exclude is a list of (glob) paths or patterns to exclude from templating.
	Exclude []string `yaml:"exclude"`
}

type Variant struct {
	Suffix string `yaml:"suffix"`
}

type DeployAction string

const (
	DeployActionSymlink    DeployAction = "SYMLINK"
	DeployActionCopy       DeployAction = "COPY"
	DeployActionSymlinkDir DeployAction = "SYMLINK_DIR"
)

type Deploy struct {
	// Source directory
	Source string `yaml:"source"`

	// Target directory
	Target string `yaml:"target"`

	// Exclude is a list of (glob) paths or patterns to exclude from deploying.
	Exclude []string `yaml:"exclude"`

	// Action defines the operation to use on this deploy.
	// Defaults to symlink
	Action DeployAction `yaml:"action"`
}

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
	if err := yaml.Unmarshal(contents, &config); err != nil {
		return Config{}, fmt.Errorf("when marshalling config: %w", err)
	}

	return config, nil
}
