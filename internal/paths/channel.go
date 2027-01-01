package paths

// channel is "release" only in published builds, which set it with
//
//	-ldflags "-X sshivo/internal/paths.channel=release"
//
// Anything else is a development build, so a plain `wails build` or
// `wails dev` can never touch the data of the installed app.
var channel = "dev"

// Dev reports whether this is a development build.
func Dev() bool { return channel != "release" }

// AppID names everything that belongs to this build on the machine: the data
// folder and the OS keyring entry.
func AppID() string {
	if Dev() {
		return "sshivo-dev"
	}
	return "sshivo"
}
