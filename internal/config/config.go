package config

const ConfigVersion = 1

type Config struct {
	Version   int        `yaml:"version"`
	VarsFile  string     `yaml:"varsFile"`
	Templates []Template `yaml:"templates"`
	Variants  *Variants  `yaml:"variants"`
	Deploy    []Deploy   `yaml:"deploy"`
}

type When struct {
	OS  string `yaml:"os"`
	Env string `yaml:"env"`
}

type Template struct {
	Match      string   `yaml:"match"`
	TrimSuffix string   `yaml:"trimSuffix"`
	Exclude    []string `yaml:"exclude"`
	Command    []string `yaml:"command"`
	When       When     `yaml:"when"`
}

type Variants struct {
	Delimiter string   `yaml:"delimiter"`
	Prefer    []string `yaml:"prefer"`
}

type DeployAction string

const (
	DeployActionSymlink    DeployAction = "symlink"
	DeployActionCopy       DeployAction = "copy"
	DeployActionSymlinkDir DeployAction = "symlink-dir"
)

type Deploy struct {
	Source    string       `yaml:"source"`
	Target    string       `yaml:"target"`
	Exclude   []string     `yaml:"exclude"`
	Action    DeployAction `yaml:"action"`
	Become    bool         `yaml:"become"`
	DotPrefix bool         `yaml:"dotPrefix"`
	When      When         `yaml:"when"`
}
