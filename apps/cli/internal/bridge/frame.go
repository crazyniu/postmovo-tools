package bridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// frame is one message as it came. With a length it came behind header lines,
// as older programs send it, and its answer goes back in the same way.
type frame struct {
	data       []byte
	withLength bool
}

// nextFrame answers io.EOF only where a message could have begun.
func nextFrame(input *bufio.Reader) (*frame, error) {
	for {
		line, err := readLine(input)
		text := bytes.TrimSpace(line)
		switch {
		case len(text) == 0 && err != nil:
			return nil, err
		case len(text) == 0:
			continue
		case text[0] != '{' && text[0] != '[' && bytes.Contains(text, []byte(":")):
			if err != nil {
				return nil, cutOff(err)
			}
			return readWithLength(input, string(text))
		case err != nil && !json.Valid(text):
			return nil, cutOff(err)
		default:
			return &frame{data: text}, nil
		}
	}
}

func cutOff(err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("the input ended inside of a message: %w", err)
}

// readLine reads up to a line end, and not more than a message may have.
func readLine(input *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := input.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxMessage {
			return nil, errTooLarge
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

func readWithLength(input *bufio.Reader, header string) (*frame, error) {
	length := -1
	for header != "" {
		name, value, _ := strings.Cut(header, ":")
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			var err error
			if length, err = strconv.Atoi(strings.TrimSpace(value)); err != nil || length < 0 {
				return nil, fmt.Errorf("the Content-Length %q is no number", strings.TrimSpace(value))
			}
		}
		line, err := readLine(input)
		if err != nil {
			return nil, cutOff(err)
		}
		header = string(bytes.TrimSpace(line))
	}
	if length < 0 {
		return nil, errors.New("a message has header lines but no Content-Length")
	}
	if length > maxMessage {
		return nil, errTooLarge
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(input, data); err != nil {
		return nil, cutOff(err)
	}
	return &frame{data: data, withLength: true}, nil
}

// write sends a message in the way of the one it belongs to.
func (b *Bridge) write(to *frame, data []byte) {
	var text bytes.Buffer
	if to.withLength {
		_, _ = fmt.Fprintf(&text, "Content-Length: %d\r\n\r\n%s", len(data), data)
	} else {
		// A line end inside of the JSON would end the message.
		if err := json.Compact(&text, data); err != nil {
			return
		}
		text.WriteByte('\n')
	}
	b.writing.Lock()
	defer b.writing.Unlock()
	if b.broken == nil {
		_, b.broken = b.out.Write(text.Bytes())
	}
}
