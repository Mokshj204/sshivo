package paths

import (
	"fmt"
	"io"
	"os"
)

// ReadSmall reads a file the user or the app chose, refusing anything over limit
// bytes so that picking the wrong file cannot fill the memory.
func ReadSmall(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name) //nolint:gosec // opening the file the user picked is the point
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is too large (over %d KB)", name, limit>>10)
	}
	return b, nil
}

// MaxKeyFile is far larger than any real private key.
const MaxKeyFile = 1 << 20
