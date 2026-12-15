package gpsp_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"openpak/wfc-common/common"
	"openpak/wfc-gpsp/gpsp"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func collectPackets(reader io.Reader) ([]string, error) {
	var packets []string
	err := gpsp.ReadPackets(reader, func(packet []byte) error {
		packets = append(packets, string(packet))
		return nil
	})
	return packets, err
}

func TestReadPackets(t *testing.T) {
	keepalive := `\ka\\final\`
	search := `\search\\profileid\42\nick\caf` + "\u00e9" + `\final\`
	tests := []struct {
		name   string
		reader io.Reader
		want   []string
		err    error
	}{
		{"empty", strings.NewReader(""), nil, nil},
		{"complete", strings.NewReader(keepalive), []string{keepalive}, nil},
		{"one byte reads", iotest.OneByteReader(strings.NewReader(search)), []string{search}, nil},
		{"consecutive", strings.NewReader(keepalive + search), []string{keepalive, search}, nil},
		{"unfinished tail", strings.NewReader(keepalive + `\search\`), []string{keepalive}, io.ErrUnexpectedEOF},
		{"disconnect mid request", strings.NewReader(`\search\`), nil, io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := collectPackets(tt.reader)
			if !errors.Is(err, tt.err) {
				t.Errorf("ReadPackets error = %v, want %v", err, tt.err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("packets = %q, want %q", got, tt.want)
			}
			for _, packet := range got {
				commands, err := common.ParseGameSpyMessage(packet)
				if err != nil || len(commands) != 1 {
					t.Errorf("packet %q parsed as %v, %v; want one valid command", packet, commands, err)
				}
			}
		})
	}
}

func TestReadPacketsEverySplit(t *testing.T) {
	message := `\search\\profileid\42\final\`
	for split := 1; split < len(message); split++ {
		t.Run(fmt.Sprint(split), func(t *testing.T) {
			reader := io.MultiReader(strings.NewReader(message[:split]), strings.NewReader(message[split:]))
			got, err := collectPackets(reader)
			if err != nil || !reflect.DeepEqual(got, []string{message}) {
				t.Fatalf("packets = %q, %v; want %q, nil", got, err, []string{message})
			}
		})
	}
}

func TestReadPacketsBound(t *testing.T) {
	t.Run("at limit", func(t *testing.T) {
		prefix, suffix := `\search\\nick\`, `\final\`
		message := prefix + strings.Repeat("x", bufio.MaxScanTokenSize-len(prefix)-len(suffix)) + suffix
		keepalive := `\ka\\final\`
		want := []string{keepalive, message, message}
		got, err := collectPackets(strings.NewReader(strings.Join(want, "")))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("at-limit requests: packets = %d, error = %v", len(got), err)
		}
	})
	for _, suffix := range []string{"", `\final\`} {
		t.Run("oversize"+suffix, func(t *testing.T) {
			reader := strings.NewReader(strings.Repeat("x", 2*bufio.MaxScanTokenSize) + suffix)
			got, err := collectPackets(reader)
			if !errors.Is(err, bufio.ErrTooLong) {
				t.Errorf("error = %v, want %v", err, bufio.ErrTooLong)
			}
			if len(got) != 0 {
				t.Errorf("forwarded %d packets from an oversized request", len(got))
			}
			if reader.Size()-int64(reader.Len()) > bufio.MaxScanTokenSize {
				t.Error("read beyond the per-request buffer limit")
			}
		})
	}
}

func TestReadPacketsHandlerError(t *testing.T) {
	want := errors.New("backend stopped")
	message := `\ka\\final\`
	var got []string
	err := gpsp.ReadPackets(strings.NewReader(message+message), func(packet []byte) error {
		got = append(got, string(packet))
		return want
	})
	if !errors.Is(err, want) || !reflect.DeepEqual(got, []string{message}) {
		t.Fatalf("packets = %q, %v; want one packet and %v", got, err, want)
	}
}

type finalRead struct {
	data string
	err  error
}

func (r *finalRead) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

func TestReadPacketsDataWithReadError(t *testing.T) {
	message := `\ka\\final\`
	failure := errors.New("connection interrupted")
	for _, readErr := range []error{io.EOF, failure} {
		t.Run(readErr.Error(), func(t *testing.T) {
			got, err := collectPackets(&finalRead{data: message, err: readErr})
			wantErr := readErr
			if readErr == io.EOF {
				wantErr = nil
			}
			if !errors.Is(err, wantErr) || !reflect.DeepEqual(got, []string{message}) {
				t.Fatalf("packets = %q, %v; want %q, %v", got, err, []string{message}, wantErr)
			}
		})
	}
}

func TestReadPacketsInterleavedConnections(t *testing.T) {
	left, leftClient := net.Pipe()
	right, rightClient := net.Pipe()
	t.Cleanup(func() {
		left.Close()
		leftClient.Close()
		right.Close()
		rightClient.Close()
	})
	for _, conn := range []net.Conn{left, leftClient, right, rightClient} {
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		packets []string
		err     error
	}
	leftResult, rightResult := make(chan result, 1), make(chan result, 1)
	go func() {
		packets, err := collectPackets(left)
		leftResult <- result{packets, err}
	}()
	go func() {
		packets, err := collectPackets(right)
		rightResult <- result{packets, err}
	}()
	write := func(conn net.Conn, data string) {
		t.Helper()
		if _, err := io.WriteString(conn, data); err != nil {
			t.Fatal(err)
		}
	}
	write(leftClient, `\search\\profileid\42\fin`)
	write(rightClient, `\ka\\final\`)
	rightClient.Close()
	if got := <-rightResult; got.err != nil || !reflect.DeepEqual(got.packets, []string{`\ka\\final\`}) {
		t.Fatalf("right connection = %q, %v", got.packets, got.err)
	}
	write(leftClient, `al\\ka\\final\\unfinished\`)
	leftClient.Close()
	if got := <-leftResult; !errors.Is(got.err, io.ErrUnexpectedEOF) || !reflect.DeepEqual(got.packets, []string{`\search\\profileid\42\final\`, `\ka\\final\`}) {
		t.Fatalf("left connection = %q, %v", got.packets, got.err)
	}
	// A later connection starts with an empty buffer after the previous disconnect.
	got, err := collectPackets(strings.NewReader(`\ka\\final\`))
	if err != nil || !reflect.DeepEqual(got, []string{`\ka\\final\`}) {
		t.Fatalf("new connection = %q, %v", got, err)
	}
}
