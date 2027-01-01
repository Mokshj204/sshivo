//go:build windows

package fido

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"sshivo/internal/paths"
)

// The DLLs are Yubico's official libfido2 1.17.0 x64 release (LibreSSL 4.1.0,
// libcbor, zlib). They are gzipped and embedded; the SHA-256 of each unpacked
// file is pinned below so a damaged or swapped file is never loaded.
//
//go:embed native/*.gz
var natives embed.FS

type dllSpec struct {
	name string
	sum  string
	size int64
}

// Order matters: dependencies first.
var dlls = []dllSpec{
	{"zlib1.dll", "05df848db4a8ad29e915b629ee621e39f5ac672fe306eae3f4b50f99deec47dc", 146488},
	{"cbor.dll", "b47fab97bb8e67743712752db9739e6401a50d8793b807a45418e559cc4e3d31", 77368},
	{"crypto-56.dll", "b886f4c14fa6de6580f14827e12831993632d3a6c2063979f190241b8f3819f8", 2309688},
	{"fido2.dll", "574782ad7c08dc311076d1393b9a4c7d4b0a7fc5aaf868bece28e456c38a8553", 261176},
}

var (
	baseDir  string
	loadOnce sync.Once
	loadErr  error
	procs    = map[string]uintptr{}

	// opMu serialises libfido2 use; the library is not meant to be driven
	// concurrently from one process for the same device.
	opMu sync.Mutex

	activeMu  sync.Mutex
	activeDev uintptr

	sink any //nolint:unused // only written: forces heap allocation of buffers handed to C
)

// SetDir chooses where the DLLs are unpacked (call before first use).
func SetDir(dir string) { baseDir = dir }

// Available reports whether libfido2 could be unpacked and loaded.
func Available() error {
	loadOnce.Do(func() { loadErr = load() })
	return loadErr
}

func load() error {
	dir := baseDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "sshivo-fido")
	}
	// One folder per exact set of DLLs.
	h := sha256.New()
	for _, d := range dlls {
		h.Write([]byte(d.sum))
	}
	dir = filepath.Join(dir, hex.EncodeToString(h.Sum(nil))[:12])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("security keys: %w", err)
	}
	for _, d := range dlls {
		if err := ensureFile(dir, d); err != nil {
			return fmt.Errorf("security keys: %s: %w", d.name, err)
		}
	}
	var fido2 windows.Handle
	for _, d := range dlls {
		hd, err := windows.LoadLibraryEx(filepath.Join(dir, d.name), 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
		if err != nil {
			return fmt.Errorf("security keys: load %s: %w", d.name, err)
		}
		if d.name == "fido2.dll" {
			fido2 = hd
		}
	}
	for _, n := range []string{
		"fido_init", "fido_strerr",
		"fido_dev_info_new", "fido_dev_info_free", "fido_dev_info_manifest", "fido_dev_info_ptr",
		"fido_dev_info_path", "fido_dev_info_product_string", "fido_dev_info_manufacturer_string",
		"fido_dev_new", "fido_dev_free", "fido_dev_open", "fido_dev_close", "fido_dev_cancel",
		"fido_dev_make_cred", "fido_dev_get_assert",
		"fido_cred_new", "fido_cred_free", "fido_cred_set_type", "fido_cred_set_clientdata_hash",
		"fido_cred_set_rp", "fido_cred_set_user", "fido_cred_set_rk",
		"fido_cred_id_ptr", "fido_cred_id_len", "fido_cred_pubkey_ptr", "fido_cred_pubkey_len", "fido_cred_flags",
		"fido_assert_new", "fido_assert_free", "fido_assert_set_clientdata_hash", "fido_assert_set_rp",
		"fido_assert_allow_cred", "fido_assert_count", "fido_assert_sig_ptr", "fido_assert_sig_len",
		"fido_assert_flags", "fido_assert_sigcount",
	} {
		a, err := windows.GetProcAddress(fido2, n)
		if err != nil {
			return fmt.Errorf("security keys: %s missing from fido2.dll", n)
		}
		procs[n] = a
	}
	call("fido_init", 0)
	return nil
}

func ensureFile(dir string, d dllSpec) error {
	path := filepath.Join(dir, d.name)
	if st, err := os.Stat(path); err == nil && st.Size() == d.size {
		if b, err := paths.ReadSmall(path, d.size); err == nil && sumOf(b) == d.sum {
			return nil
		}
	}
	gz, err := natives.ReadFile("native/" + d.name + ".gz")
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(zr, 16<<20))
	if err != nil {
		return err
	}
	if sumOf(raw) != d.sum {
		return errors.New("embedded copy failed its integrity check")
	}
	tmp := path + fmt.Sprintf(".%d.tmp", os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		// Another instance may have won the race and the DLL be loaded
		// (and so locked); accept it if it is correct.
		if b, e2 := paths.ReadSmall(path, d.size); e2 == nil && sumOf(b) == d.sum {
			return nil
		}
		return err
	}
	return nil
}

func sumOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ---- tiny FFI helpers ------------------------------------------------------

func call(name string, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(procs[name], args...)
	return r
}

// cint reads a C int result: only the low 32 bits of the register count.
func cint(r uintptr) int32 { return int32(r) } //nolint:gosec // see above

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

// cell returns a heap word holding v, for C "T **" parameters.
func cell(v uintptr) *uintptr {
	c := new(uintptr)
	*c = v
	sink = c
	return c
}

func heapBytes(b []byte) []byte {
	c := make([]byte, len(b))
	copy(c, b)
	sink = c
	return c
}

func bptr(b []byte) uintptr {
	if len(b) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&b[0]))
}

func cstr(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	sink = b
	return b
}

// readC copies n bytes from C memory at p.
func readC(p uintptr, n int) []byte {
	if p == 0 || n <= 0 {
		return nil
	}
	up := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	return append([]byte(nil), unsafe.Slice((*byte)(up), n)...)
}

func readCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var out []byte
	for i := range 4096 {
		b := readC(p+uintptr(i), 1)
		if len(b) == 0 || b[0] == 0 {
			break
		}
		out = append(out, b[0])
	}
	return string(out)
}

func fail(code uintptr) error {
	c := int(cint(code))
	return &Error{Code: c, Msg: readCString(call("fido_strerr", uintptr(c)))}
}

// ---- devices ---------------------------------------------------------------

// Devices lists connected authenticators (USB/NFC keys and Windows Hello).
func Devices() ([]Device, error) {
	if err := Available(); err != nil {
		return nil, err
	}
	opMu.Lock()
	defer opMu.Unlock()
	return listLocked()
}

func listLocked() ([]Device, error) {
	const max = 32
	list := call("fido_dev_info_new", max)
	if list == 0 {
		return nil, errors.New("security keys: out of memory")
	}
	n := new(uintptr)
	sink = n
	defer func() {
		call("fido_dev_info_free", ptr(cell(list)), *n)
		runtime.KeepAlive(n)
	}()
	if r := call("fido_dev_info_manifest", list, max, ptr(n)); cint(r) != 0 {
		return nil, fail(r)
	}
	var out []Device
	for i := uintptr(0); i < *n; i++ {
		e := call("fido_dev_info_ptr", list, i)
		out = append(out, Device{
			Path:         readCString(call("fido_dev_info_path", e)),
			Product:      readCString(call("fido_dev_info_product_string", e)),
			Manufacturer: readCString(call("fido_dev_info_manufacturer_string", e)),
		})
	}
	return out, nil
}

// pick returns the device paths to try: the requested one, or all of them.
func pick(dev string) ([]string, error) {
	if dev != "" {
		return []string{dev}, nil
	}
	ds, err := listLocked()
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		return nil, errors.New("no security key found. Plug it in and try again")
	}
	paths := make([]string, 0, len(ds))
	// Prefer real keys over Windows Hello.
	for _, d := range ds {
		if d.Path != "windows://hello" {
			paths = append(paths, d.Path)
		}
	}
	for _, d := range ds {
		if d.Path == "windows://hello" {
			paths = append(paths, d.Path)
		}
	}
	return paths, nil
}

func openDev(path string) (uintptr, error) {
	dev := call("fido_dev_new")
	if dev == 0 {
		return 0, errors.New("security keys: out of memory")
	}
	p := cstr(path)
	if r := call("fido_dev_open", dev, bptr(p)); cint(r) != 0 {
		call("fido_dev_free", ptr(cell(dev)))
		return 0, fail(r)
	}
	runtime.KeepAlive(p)
	return dev, nil
}

func closeDev(dev uintptr) {
	call("fido_dev_close", dev)
	call("fido_dev_free", ptr(cell(dev)))
}

func setActive(dev uintptr) {
	activeMu.Lock()
	activeDev = dev
	activeMu.Unlock()
}

// CancelActive aborts the operation currently waiting for a touch.
func CancelActive() {
	activeMu.Lock()
	d := activeDev
	activeMu.Unlock()
	if d != 0 {
		call("fido_dev_cancel", d)
	}
}

// watch cancels the active device when ctx ends. Call the returned func when
// the operation is over.
func watch(ctx context.Context) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			CancelActive()
		case <-done:
		}
	}()
	return func() { close(done) }
}

// ---- enrol -----------------------------------------------------------------

// MakeCredential creates a new credential on a security key. dev may be "" to
// use whichever key answers first. application is the relying-party id
// (OpenSSH uses "ssh:").
func MakeCredential(ctx context.Context, dev, alg, application, user string, resident bool, pin string) (*Credential, error) {
	if err := Available(); err != nil {
		return nil, err
	}
	var typ uintptr
	switch alg {
	case AlgEd25519:
		typ = 0xfffffff8 // COSE_EDDSA (-8), as a 32-bit int
	case AlgECDSA:
		typ = 0xfffffff9 // COSE_ES256 (-7)
	default:
		return nil, fmt.Errorf("unknown key type %q", alg)
	}
	if application == "" {
		application = "ssh:"
	}
	if user == "" {
		user = "openssh"
	}
	opMu.Lock()
	defer opMu.Unlock()
	paths, err := pick(dev)
	if err != nil {
		return nil, err
	}
	stop := watch(ctx)
	defer stop()

	var lastErr error
	for _, path := range paths {
		if ctx.Err() != nil {
			return nil, ErrCancelled
		}
		c, err := makeOn(path, typ, alg, application, user, resident, pin)
		if err == nil {
			return c, nil
		}
		lastErr = err
		var fe *Error
		if errors.As(err, &fe) && (fe.NeedsPIN() || fe.BadPIN() || fe.PINBlocked() || fe.Cancelled()) {
			if fe.Cancelled() || ctx.Err() != nil {
				return nil, ErrCancelled
			}
			return nil, err
		}
	}
	if ctx.Err() != nil {
		return nil, ErrCancelled
	}
	return nil, lastErr
}

func makeOn(path string, typ uintptr, alg, application, user string, resident bool, pin string) (*Credential, error) {
	dev, err := openDev(path)
	if err != nil {
		return nil, err
	}
	defer closeDev(dev)
	setActive(dev)
	defer setActive(0)

	cred := call("fido_cred_new")
	if cred == 0 {
		return nil, errors.New("security keys: out of memory")
	}
	defer call("fido_cred_free", ptr(cell(cred)))

	hash := heapBytes(randomBytes(32))
	uid := heapBytes(randomBytes(32))
	rp := cstr(application)
	name := cstr(user)

	for _, step := range []struct {
		what string
		r    uintptr
	}{
		{"type", call("fido_cred_set_type", cred, typ)},
		{"challenge", call("fido_cred_set_clientdata_hash", cred, bptr(hash), 32)},
		{"relying party", call("fido_cred_set_rp", cred, bptr(rp), bptr(rp))},
		{"user", call("fido_cred_set_user", cred, bptr(uid), 32, bptr(name), bptr(name), 0)},
		{"resident", call("fido_cred_set_rk", cred, optOf(resident))},
	} {
		if cint(step.r) != 0 {
			return nil, fmt.Errorf("security keys: set %s: %w", step.what, fail(step.r))
		}
	}

	var pinp uintptr
	var pinb []byte
	if pin != "" {
		pinb = cstr(pin)
		pinp = bptr(pinb)
	}
	r := call("fido_dev_make_cred", dev, cred, pinp)
	runtime.KeepAlive(hash)
	runtime.KeepAlive(uid)
	runtime.KeepAlive(rp)
	runtime.KeepAlive(name)
	runtime.KeepAlive(pinb)
	if cint(r) != 0 {
		return nil, fail(r)
	}

	id := readC(call("fido_cred_id_ptr", cred), int(call("fido_cred_id_len", cred)))
	pub := readC(call("fido_cred_pubkey_ptr", cred), int(call("fido_cred_pubkey_len", cred)))
	flags := byte(call("fido_cred_flags", cred) & 0xff)
	if len(id) == 0 || len(pub) == 0 {
		return nil, errors.New("security key returned an empty credential")
	}
	want := 32
	if alg == AlgECDSA {
		want = 64
	}
	if len(pub) != want {
		return nil, fmt.Errorf("security key returned a %d-byte public key, expected %d", len(pub), want)
	}
	// The flags stored in an OpenSSH key file say what to ask for when
	// signing. User presence is always required; resident keys add 0x20.
	keyFlags := byte(FlagUserPresent)
	if resident {
		keyFlags |= 0x20
	}
	_ = flags
	return &Credential{Handle: id, PublicKey: pub, Alg: alg, Flags: keyFlags}, nil
}

func optOf(b bool) uintptr {
	if b {
		return 2 // FIDO_OPT_TRUE
	}
	return 1 // FIDO_OPT_FALSE
}

// ---- sign ------------------------------------------------------------------

// Assert signs hash (32 bytes) with the credential handle. dev may be "" to try
// every connected key until one recognises the credential.
func Assert(ctx context.Context, dev, application string, handle, hash []byte, pin string) (*Assertion, error) {
	if err := Available(); err != nil {
		return nil, err
	}
	if len(hash) != 32 {
		return nil, errors.New("client data hash must be 32 bytes")
	}
	if application == "" {
		application = "ssh:"
	}
	opMu.Lock()
	defer opMu.Unlock()
	paths, err := pick(dev)
	if err != nil {
		return nil, err
	}
	stop := watch(ctx)
	defer stop()

	var lastErr error
	for _, path := range paths {
		if ctx.Err() != nil {
			return nil, ErrCancelled
		}
		a, err := assertOn(path, application, handle, hash, pin)
		if err == nil {
			return a, nil
		}
		lastErr = err
		if fe, ok := errors.AsType[*Error](err); ok {
			if fe.Cancelled() {
				return nil, ErrCancelled
			}
			// "No credentials" means this key is not the one; try the next.
			if fe.NoCredential() {
				continue
			}
			if fe.NeedsPIN() || fe.BadPIN() || fe.PINBlocked() {
				return nil, err
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ErrCancelled
	}
	if lastErr == nil {
		lastErr = errors.New("no security key found")
	}
	return nil, lastErr
}

func assertOn(path, application string, handle, hash []byte, pin string) (*Assertion, error) {
	dev, err := openDev(path)
	if err != nil {
		return nil, err
	}
	defer closeDev(dev)
	setActive(dev)
	defer setActive(0)

	as := call("fido_assert_new")
	if as == 0 {
		return nil, errors.New("security keys: out of memory")
	}
	defer call("fido_assert_free", ptr(cell(as)))

	h := heapBytes(hash)
	id := heapBytes(handle)
	rp := cstr(application)
	for _, step := range []struct {
		what string
		r    uintptr
	}{
		{"challenge", call("fido_assert_set_clientdata_hash", as, bptr(h), 32)},
		{"relying party", call("fido_assert_set_rp", as, bptr(rp))},
		{"credential", call("fido_assert_allow_cred", as, bptr(id), uintptr(len(id)))},
	} {
		if cint(step.r) != 0 {
			return nil, fmt.Errorf("security keys: set %s: %w", step.what, fail(step.r))
		}
	}
	var pinp uintptr
	var pinb []byte
	if pin != "" {
		pinb = cstr(pin)
		pinp = bptr(pinb)
	}
	r := call("fido_dev_get_assert", dev, as, pinp)
	runtime.KeepAlive(h)
	runtime.KeepAlive(id)
	runtime.KeepAlive(rp)
	runtime.KeepAlive(pinb)
	if cint(r) != 0 {
		return nil, fail(r)
	}
	if call("fido_assert_count", as) < 1 {
		return nil, errors.New("security key returned no assertion")
	}
	sig := readC(call("fido_assert_sig_ptr", as, 0), int(call("fido_assert_sig_len", as, 0)))
	if len(sig) == 0 {
		return nil, errors.New("security key returned an empty signature")
	}
	return &Assertion{
		Signature: sig,
		Flags:     byte(call("fido_assert_flags", as, 0) & 0xff),
		Counter:   uint32(call("fido_assert_sigcount", as, 0)), //nolint:gosec // a uint32_t in C
	}, nil
}
