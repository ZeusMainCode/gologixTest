package gologix

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// buildSTRINGI encodes test data in the CIP STRINGI wire format.
func buildSTRINGI() []byte {
	var b bytes.Buffer
	b.WriteByte(4) // 4 entries
	// eng, SHORT_STRING, ISO-8859-1
	b.WriteString("eng")
	b.WriteByte(byte(CIPTypeSTRING_SHORT))
	_ = binary.Write(&b, binary.LittleEndian, uint16(4))
	b.WriteByte(5)
	b.WriteString("Hello")
	// deu, STRING, UTF-8
	b.WriteString("deu")
	b.WriteByte(byte(CIPTypeSTRING_UNKNOWN))
	_ = binary.Write(&b, binary.LittleEndian, uint16(106))
	_ = binary.Write(&b, binary.LittleEndian, uint16(len("Grüße")))
	b.WriteString("Grüße")
	// fra, STRING2, UCS-2
	b.WriteString("fra")
	b.WriteByte(byte(CIPTypeSTRING_UNKNOWN2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1000))
	_ = binary.Write(&b, binary.LittleEndian, uint16(3))
	_ = binary.Write(&b, binary.LittleEndian, []uint16{'ç', 'a', '!'})
	// spa, STRINGN with 1 byte chars
	b.WriteString("spa")
	b.WriteByte(byte(CIPTypeSTRING_UNKNOWN3))
	_ = binary.Write(&b, binary.LittleEndian, uint16(4))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // char size
	_ = binary.Write(&b, binary.LittleEndian, uint16(4)) // length
	b.WriteString("Hola")
	return b.Bytes()
}

func TestReadValueSTRINGI(t *testing.T) {
	v, err := readValue(CIPTypeSTRINGI, bytes.NewReader(buildSTRINGI()))
	if err != nil {
		t.Fatalf("readValue: %v", err)
	}
	s, ok := v.(STRINGI)
	if !ok {
		t.Fatalf("got %T, want STRINGI", v)
	}
	want := map[string]string{"eng": "Hello", "deu": "Grüße", "fra": "ça!", "spa": "Hola"}
	if len(s) != len(want) {
		t.Fatalf("got %d entries, want %d", len(s), len(want))
	}
	for lang, text := range want {
		got, ok := s.Lookup(lang)
		if !ok || got != text {
			t.Errorf("%s: got %q (found %v), want %q", lang, got, ok, text)
		}
	}
	if s.String() != "Hello" {
		t.Errorf("String(): got %q", s.String())
	}
	if s[1].CharSet != 106 || s[1].CharStringType != CIPTypeSTRING_UNKNOWN {
		t.Errorf("deu entry metadata: %+v", s[1])
	}
}

func TestReadValueSTRINGITruncated(t *testing.T) {
	data := buildSTRINGI()
	for _, n := range []int{0, 1, 5, 9, 12} {
		if _, err := readValue(CIPTypeSTRINGI, bytes.NewReader(data[:n])); err == nil {
			t.Errorf("expected error for %d bytes", n)
		}
	}
}

func TestReadSTRINGITag(t *testing.T) {
	client, fs := newFakeCIPClient(t)
	done := make(chan error, 1)
	var got STRINGI
	go func() { done <- client.Read("MyStringI", &got) }()

	req := fs.awaitRequest(time.Second)
	fs.replyConnectedRead(CIPService_Read, req.seq, 0, CIPTypeSTRINGI, buildSTRINGI())

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
	if got.String() != "Hello" || len(got) != 4 {
		t.Fatalf("got %+v", got)
	}

	// reading into an any must also yield a STRINGI
	done2 := make(chan error, 1)
	var anyVal any
	go func() { done2 <- client.Read("MyStringI", &anyVal) }()
	req = fs.awaitRequest(time.Second)
	fs.replyConnectedRead(CIPService_Read, req.seq, 0, CIPTypeSTRINGI, buildSTRINGI())
	if err := <-done2; err != nil {
		t.Fatalf("Read any: %v", err)
	}
	if _, ok := anyVal.(STRINGI); !ok {
		t.Fatalf("any read got %T", anyVal)
	}
}

func TestCIPTypeSTRINGIString(t *testing.T) {
	if CIPTypeSTRINGI.String() != "0xDE - STRINGI" {
		t.Fatalf("got %q", CIPTypeSTRINGI.String())
	}
}
