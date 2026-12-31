package termx

import (
	"errors"
	"io"
	"sort"
	"sync"

	"go.bug.st/serial"

	"sshivo/internal/model"
)

// ListSerialPorts returns the serial ports the OS knows about.
func ListSerialPorts() ([]string, error) {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	sort.Strings(ports)
	return ports, nil
}

// Serial is a terminal on a serial port.
type Serial struct {
	p    serial.Port
	once sync.Once
}

// OpenSerial opens the port and streams its output to out. onExit fires when
// the port closes or the device is unplugged.
func OpenSerial(cfg model.SerialConfig, out io.Writer, onExit func(error)) (*Serial, error) {
	if cfg.Port == "" {
		return nil, errors.New("choose a serial port")
	}
	mode := &serial.Mode{BaudRate: cfg.Baud, DataBits: cfg.DataBits}
	if mode.BaudRate == 0 {
		mode.BaudRate = 115200
	}
	if mode.DataBits == 0 {
		mode.DataBits = 8
	}
	switch cfg.Parity {
	case "odd":
		mode.Parity = serial.OddParity
	case "even":
		mode.Parity = serial.EvenParity
	case "mark":
		mode.Parity = serial.MarkParity
	case "space":
		mode.Parity = serial.SpaceParity
	default:
		mode.Parity = serial.NoParity
	}
	switch cfg.StopBits {
	case "1.5":
		mode.StopBits = serial.OnePointFiveStopBits
	case "2":
		mode.StopBits = serial.TwoStopBits
	default:
		mode.StopBits = serial.OneStopBit
	}
	p, err := serial.Open(cfg.Port, mode)
	if err != nil {
		return nil, err
	}
	s := &Serial{p: p}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				_, _ = out.Write(buf[:n])
			}
			if err != nil || n == 0 {
				onExit(err)
				return
			}
		}
	}()
	return s, nil
}

func (s *Serial) Write(b []byte) (int, error) { return s.p.Write(b) }
func (s *Serial) Resize(cols, rows int) error  { return nil }
func (s *Serial) Close() error {
	var err error
	s.once.Do(func() { err = s.p.Close() })
	return err
}
