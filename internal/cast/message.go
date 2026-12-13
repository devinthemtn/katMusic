// Package cast is a small Google Cast sender: it finds Cast devices (Google
// Home / Nest speakers, speaker groups, Chromecasts) on the LAN and plays
// audio on them through the Default Media Receiver.
//
// A Cast device doesn't take a stream pushed to it: the sender gives it a URL
// and the device fetches the file itself. The caller serves the files.
package cast

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Namespaces of the Cast V2 protocol.
const (
	nsConnection = "urn:x-cast:com.google.cast.tp.connection"
	nsHeartbeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsReceiver   = "urn:x-cast:com.google.cast.receiver"
	nsMedia      = "urn:x-cast:com.google.cast.media"
)

// message is a CastMessage (cast_channel.proto) with a UTF-8 payload, the
// only kind the media protocol uses.
//
//	message CastMessage {
//	  required ProtocolVersion protocol_version = 1;  // CASTV2_1_0 = 0
//	  required string source_id = 2;
//	  required string destination_id = 3;
//	  required string namespace = 4;
//	  required PayloadType payload_type = 5;          // STRING = 0, BINARY = 1
//	  optional string payload_utf8 = 6;
//	  optional bytes payload_binary = 7;
//	}
type message struct {
	Source, Dest, Namespace string
	Payload                 string
}

// maxFrame bounds a frame's size; real messages are a few KB.
const maxFrame = 1 << 20

// marshal encodes m as protobuf. It is written by hand, as the message is
// tiny: required proto2 fields are always written, zero or not.
func (m message) marshal() []byte {
	b := make([]byte, 0, 64+len(m.Source)+len(m.Dest)+len(m.Namespace)+len(m.Payload))
	b = appendVarintField(b, 1, 0) // CASTV2_1_0
	b = appendStringField(b, 2, m.Source)
	b = appendStringField(b, 3, m.Dest)
	b = appendStringField(b, 4, m.Namespace)
	b = appendVarintField(b, 5, 0) // STRING
	b = appendStringField(b, 6, m.Payload)
	return b
}

func appendVarintField(b []byte, field int, v uint64) []byte {
	b = binary.AppendUvarint(b, uint64(field)<<3|0)
	return binary.AppendUvarint(b, v)
}

func appendStringField(b []byte, field int, s string) []byte {
	b = binary.AppendUvarint(b, uint64(field)<<3|2)
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

// unmarshal decodes a CastMessage. Unknown fields are skipped; a binary
// payload is returned as an error, since nothing here sends one.
func unmarshal(b []byte) (message, error) {
	var m message
	binaryPayload := false
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return m, errors.New("cast: bad field tag")
		}
		b = b[n:]
		field, wire := tag>>3, tag&7
		switch wire {
		case 0: // varint
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return m, errors.New("cast: bad varint")
			}
			b = b[n:]
			if field == 5 && v == 1 {
				binaryPayload = true
			}
		case 2: // length-delimited
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return m, errors.New("cast: bad length")
			}
			s := string(b[n : n+int(l)])
			b = b[n+int(l):]
			switch field {
			case 2:
				m.Source = s
			case 3:
				m.Dest = s
			case 4:
				m.Namespace = s
			case 6:
				m.Payload = s
			}
		case 1: // 64-bit
			if len(b) < 8 {
				return m, errors.New("cast: short fixed64")
			}
			b = b[8:]
		case 5: // 32-bit
			if len(b) < 4 {
				return m, errors.New("cast: short fixed32")
			}
			b = b[4:]
		default:
			return m, fmt.Errorf("cast: unsupported wire type %d", wire)
		}
	}
	if binaryPayload {
		return m, errors.New("cast: binary payloads aren't supported")
	}
	return m, nil
}

// writeFrame writes m with its 4-byte big-endian length prefix.
func writeFrame(w io.Writer, m message) error {
	body := m.marshal()
	frame := make([]byte, 4, 4+len(body))
	binary.BigEndian.PutUint32(frame, uint32(len(body)))
	_, err := w.Write(append(frame, body...))
	return err
}

// readFrame reads one length-prefixed message.
func readFrame(r io.Reader) (message, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return message{}, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > maxFrame {
		return message{}, fmt.Errorf("cast: frame of %d bytes is too big", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return message{}, err
	}
	return unmarshal(body)
}
