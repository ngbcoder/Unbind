package platform

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

// SendHandoffMessage dials the handoff transport and sends a length-prefixed
// UTF-8 message. It is used by a secondary instance to forward its request to
// the primary instance.
func SendHandoffMessage(msg string) error {
	conn, err := HandoffDial()
	if err != nil {
		return err
	}
	defer conn.Close()
	b := []byte(msg)
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(b)))
	if _, err := conn.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := conn.Write(b); err != nil {
		return err
	}
	return nil
}

// ReceiveHandoffMessage reads one length-prefixed message from conn.
func ReceiveHandoffMessage(conn net.Conn) (string, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > 8<<20 {
		return "", fmt.Errorf("message too large")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}
