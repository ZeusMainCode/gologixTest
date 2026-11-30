package gologix

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

type rawResult struct {
	val *RawTagData
	err error
}

func startRawRead(client *Client, tag string, elements uint16) chan rawResult {
	done := make(chan rawResult, 1)
	go func() {
		v, e := client.ReadRaw(tag, elements)
		done <- rawResult{v, e}
	}()
	return done
}

func awaitRaw(t *testing.T, done chan rawResult) rawResult {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for ReadRaw")
		return rawResult{}
	}
}

func TestReadRawAtomic(t *testing.T) {
	client, fs := newFakeCIPClient(t)
	done := startRawRead(client, "MyDint", 1)

	req := fs.awaitRequest(time.Second)
	if req.service != CIPService_Read || req.elements != 1 {
		t.Fatalf("unexpected request: service %v elements %d", req.service, req.elements)
	}
	payload := []byte{0x2A, 0x00, 0x00, 0x00}
	fs.replyConnectedRead(CIPService_Read, req.seq, 0, CIPTypeDINT, payload)

	r := awaitRaw(t, done)
	if r.err != nil {
		t.Fatalf("ReadRaw error: %v", r.err)
	}
	if r.val.Type != CIPTypeDINT || r.val.IsStruct() {
		t.Fatalf("type: got %v", r.val.Type)
	}
	if !bytes.Equal(r.val.Data, payload) {
		t.Fatalf("data: got % x want % x", r.val.Data, payload)
	}
}

func TestReadRawStruct(t *testing.T) {
	client, fs := newFakeCIPClient(t)
	done := startRawRead(client, "Program:Main.MyUDT", 1)

	req := fs.awaitRequest(time.Second)
	body := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	var data bytes.Buffer
	_ = binary.Write(&data, binary.LittleEndian, uint16(0xBEEF))
	data.Write(body)
	fs.replyConnectedRead(CIPService_Read, req.seq, 0, CIPTypeStruct, data.Bytes())

	r := awaitRaw(t, done)
	if r.err != nil {
		t.Fatalf("ReadRaw error: %v", r.err)
	}
	if !r.val.IsStruct() || r.val.StructHandle != 0xBEEF {
		t.Fatalf("got type %v handle %#x", r.val.Type, r.val.StructHandle)
	}
	if !bytes.Equal(r.val.Data, body) {
		t.Fatalf("data: got % x want % x", r.val.Data, body)
	}
}

func TestReadRawStructFragmented(t *testing.T) {
	client, fs := newFakeCIPClient(t)
	done := startRawRead(client, "BigUDT", 1)

	frags := [][]byte{
		bytes.Repeat([]byte{0xAA}, 400),
		bytes.Repeat([]byte{0xBB}, 400),
		bytes.Repeat([]byte{0xCC}, 100),
	}
	var want []byte
	for i, f := range frags {
		req := fs.awaitRequest(time.Second)
		if i == 0 && req.service != CIPService_Read {
			t.Fatalf("fragment 0: expected Read, got %v", req.service)
		}
		if i > 0 {
			if req.service != CIPService_FragRead {
				t.Fatalf("fragment %d: expected FragRead, got %v", i, req.service)
			}
			if req.offset != uint32(len(want)) {
				t.Fatalf("fragment %d: offset got %d want %d", i, req.offset, len(want))
			}
		}
		status := byte(CIPStatus_PartialTransfer)
		if i == len(frags)-1 {
			status = 0
		}
		var data bytes.Buffer
		_ = binary.Write(&data, binary.LittleEndian, uint16(0x1234))
		data.Write(f)
		fs.replyConnectedRead(req.service, req.seq, status, CIPTypeStruct, data.Bytes())
		want = append(want, f...)
	}

	r := awaitRaw(t, done)
	if r.err != nil {
		t.Fatalf("ReadRaw error: %v", r.err)
	}
	if r.val.StructHandle != 0x1234 {
		t.Fatalf("handle: got %#x", r.val.StructHandle)
	}
	if !bytes.Equal(r.val.Data, want) {
		t.Fatalf("data mismatch: got %d bytes want %d", len(r.val.Data), len(want))
	}
}

func TestReadRawErrorStatus(t *testing.T) {
	client, fs := newFakeCIPClient(t)
	done := startRawRead(client, "Missing", 1)
	req := fs.awaitRequest(time.Second)
	fs.replyConnectedRead(CIPService_Read, req.seq, byte(CIPStatus_PathDestinationUnknown), CIPTypeUnknown, nil)
	if r := awaitRaw(t, done); r.err == nil {
		t.Fatalf("expected error, got %+v", r.val)
	}
}
