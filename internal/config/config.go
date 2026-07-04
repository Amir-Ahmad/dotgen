package config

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
