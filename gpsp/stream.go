package gpsp

import (
	"bufio"
	"bytes"
	"io"
)

// ReadPackets forwards complete GameSpy requests in order, buffering at most
// 64 KiB per connection. The handler must consume each packet before returning.
func ReadPackets(reader io.Reader, handle func([]byte) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1024), bufio.MaxScanTokenSize)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		const terminator = `\final\`
		if end := bytes.Index(data, []byte(terminator)); end >= 0 {
			end += len(terminator)
			return end, data[:end], nil
		}
		if atEOF && len(data) > 0 {
			return 0, nil, io.ErrUnexpectedEOF
		}
		return 0, nil, nil
	})

	for scanner.Scan() {
		if err := handle(scanner.Bytes()); err != nil {
			return err
		}
	}
	return scanner.Err()
}
