//go:build windows

package drives

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// Removable lists mounted removable drives (USB sticks, SD cards).
func Removable() []Drive {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []Drive
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		p, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(p) != windows.DRIVE_REMOVABLE {
			continue
		}
		out = append(out, Drive{Path: root, Name: label(p, root)})
	}
	return out
}

func label(root *uint16, fallback string) string {
	var name [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformation(root, &name[0], uint32(len(name)), nil, nil, nil, nil, 0); err != nil {
		return fallback
	}
	if s := windows.UTF16ToString(name[:]); s != "" {
		return s + " (" + fallback[:2] + ")"
	}
	return fallback
}
