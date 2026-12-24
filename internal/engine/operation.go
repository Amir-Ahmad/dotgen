package engine

type Action string
type Status string

const (
	ActionSymlink  Action = "symlink"
	ActionCopy     Action = "copy"
	ActionMkdir    Action = "mkdir"
	ActionTemplate Action = "template"

	StatusRemove    Status = "remove"
	StatusCreate    Status = "create"
	StatusUpdate    Status = "update"
	StatusConflict  Status = "conflict"
	StatusUnchanged Status = "unchanged"
)

// Operation describes one non-recursive action. Sources and targets are
// absolute; mkdir has no source. Rendered contents are never stored here.
type Operation struct {
	Action Action
	Source string
	Target string
	Status Status
	Become bool
	Stale  bool
}
