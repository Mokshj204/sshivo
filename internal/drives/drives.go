// Package drives finds removable drives, used for the vault recovery key.
package drives

// Drive is a mounted removable drive.
type Drive struct {
	Path string `json:"path"` // where to write files, e.g. "E:\" or "/media/me/USB"
	Name string `json:"name"` // label for the UI
}
