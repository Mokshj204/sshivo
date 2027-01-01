package paths

import "testing"

func TestChannel(t *testing.T) {
	old := channel
	defer func() { channel = old }()
	for _, c := range []struct {
		channel, id string
		dev         bool
	}{{"release", "sshivo", false}, {"dev", "sshivo-dev", true}, {"", "sshivo-dev", true}} {
		channel = c.channel
		if AppID() != c.id || Dev() != c.dev {
			t.Errorf("channel %q: got %q, dev=%v", c.channel, AppID(), Dev())
		}
	}
}
