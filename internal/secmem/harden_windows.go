//go:build windows

package secmem

import "golang.org/x/sys/windows"

// Rights that let another process read or change our memory or run code in us.
const denyRights = 0x0010 | 0x0020 | 0x0008 | 0x0002 // VM_READ | VM_WRITE | VM_OPERATION | CREATE_THREAD

// Harden denies other same-user processes the right to open this process for
// memory access. Administrators with the debug privilege can still bypass it.
func Harden() []string {
	world, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		return nil
	}
	trustee := windows.TRUSTEE{
		TrusteeForm:  windows.TRUSTEE_IS_SID,
		TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
		TrusteeValue: windows.TrusteeValueFromSID(world),
	}
	// Setting a DACL replaces the old one, so a lone deny entry would also
	// block query and terminate (Task Manager, taskkill). Deny only the memory
	// rights and allow everything else for everyone who could open us before.
	const allAccess = 0x1FFFFF // PROCESS_ALL_ACCESS
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{
		{AccessPermissions: denyRights, AccessMode: windows.DENY_ACCESS, Inheritance: windows.NO_INHERITANCE, Trustee: trustee},
		{AccessPermissions: allAccess &^ denyRights, AccessMode: windows.GRANT_ACCESS, Inheritance: windows.NO_INHERITANCE, Trustee: trustee},
	}, nil)
	if err != nil {
		return nil
	}
	h := windows.CurrentProcess()
	if err := windows.SetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return nil
	}
	return []string{"other processes cannot read this process's memory"}
}
