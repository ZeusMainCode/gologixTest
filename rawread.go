package gologix

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
)

// RawTagData is the undecoded result of a ReadRaw call.
//
// Data holds the tag's bytes exactly as the controller sent them (little endian,
// packed the same way the controller stores them). For structured tags (UDTs,
// AOIs, strings, module-defined types, ...) Type is CIPTypeStruct and
// StructHandle carries the 2-byte structure handle (template CRC) the
// controller prefixed the data with; that handle is NOT part of Data.
type RawTagData struct {
	Type         CIPType
	StructHandle uint16
	Data         []byte
}

// IsStruct reports whether the controller returned structured (UDT/AOI/string) data.
func (r *RawTagData) IsStruct() bool {
	return r != nil && r.Type == CIPTypeStruct
}

// ReadRaw reads a tag (or a tag link / member path such as
// "Program:MainProgram.MyUDT.Member[3]") and returns the bytes the controller
// sent without any type decoding.
//
// This is useful when you only know the tag path (for example from an HMI or
// configuration "tag link") but not its data type, or when the tag is a UDT
// you don't have a matching Go struct for. elements is the number of array
// elements to read (use 1 for scalars and single structures).
//
// Large responses that the controller splits up (partial transfer, status
// 0x06) are followed up automatically with Read Tag Fragmented requests. For
// structured types the per-fragment structure handle is stripped so Data is
// one contiguous byte slice.
func (client *Client) ReadRaw(tag string, elements uint16) (*RawTagData, error) {
	return client.ReadRawWithContext(context.Background(), tag, elements)
}

// ReadRawWithContext is ReadRaw with a caller-supplied context.
func (client *Client) ReadRawWithContext(ctx context.Context, tag string, elements uint16) (*RawTagData, error) {
	if elements == 0 {
		elements = 1
	}
	if err := client.checkConnection(); err != nil {
		return nil, fmt.Errorf("could not start raw read: %w", err)
	}

	ioi, err := client.newIOI(tag, CIPTypeUnknown)
	if err != nil {
		return nil, err
	}

	reqItems := make([]CIPItem, 2)
	reqItems[0] = newItem(cipItem_ConnectionAddress, &client.OTNetworkConnectionID)
	readMsg := msgCIPConnectedServiceReq{
		SequenceCount: uint16(sequencer()),
		Service:       CIPService_Read,
		PathLength:    byte(len(ioi.Bytes()) / 2),
	}
	reqItems[1] = newItem(cipItem_ConnectedData, readMsg)
	if err := reqItems[1].Serialize(ioi, elements); err != nil {
		return nil, fmt.Errorf("problem serializing ioi: %w", err)
	}

	itemData, err := serializeItems(reqItems)
	if err != nil {
		return nil, err
	}
	_, data, err := client.send_recv_data(ctx, cipCommandSendUnitData, itemData)
	if err != nil {
		return nil, err
	}

	var resultHdr msgCIPResultHeader
	if err := binary.Read(data, binary.LittleEndian, &resultHdr); err != nil {
		return nil, fmt.Errorf("raw read of %s: result header: %w", tag, err)
	}
	items, err := readItems(data)
	if err != nil {
		return nil, fmt.Errorf("raw read of %s: items: %w", tag, err)
	}
	if len(items) != 2 {
		return nil, fmt.Errorf("raw read of %s: expected 2 items, got %d", tag, len(items))
	}

	var hdr msgCIPReadResultData
	if err := items[1].DeSerialize(&hdr); err != nil {
		return nil, fmt.Errorf("raw read of %s: read header: %w", tag, err)
	}
	status := hdr.Status[1]
	if status != 0 && status != byte(CIPStatus_PartialTransfer) {
		return nil, fmt.Errorf("raw read of %s returned status %v", tag, CIPStatus(status))
	}

	result := &RawTagData{Type: hdr.Type}
	payload := items[1].Data[items[1].Pos:]
	if result.Type == CIPTypeStruct {
		if len(payload) < 2 {
			return nil, fmt.Errorf("raw read of %s: struct response too short for structure handle", tag)
		}
		result.StructHandle = binary.LittleEndian.Uint16(payload[:2])
		payload = payload[2:]
	}

	buf := bytes.NewBuffer(append([]byte(nil), payload...))
	for status == byte(CIPStatus_PartialTransfer) {
		offset := uint32(buf.Len())
		frag, fragStatus, err := client.sendFragReadRequest(ctx, ioi, elements, offset)
		if err != nil {
			return nil, fmt.Errorf("raw read of %s: %w", tag, err)
		}
		if fragStatus != 0 && fragStatus != byte(CIPStatus_PartialTransfer) {
			return nil, fmt.Errorf("raw read of %s: FragRead at offset %d returned status %v", tag, offset, CIPStatus(fragStatus))
		}
		if result.Type == CIPTypeStruct {
			// every fragment repeats the structure handle in front of its data.
			if len(frag) < 2 {
				return nil, fmt.Errorf("raw read of %s: FragRead at offset %d too short for structure handle", tag, offset)
			}
			if h := binary.LittleEndian.Uint16(frag[:2]); h != result.StructHandle {
				return nil, fmt.Errorf("raw read of %s: structure handle changed between fragments (%#04x != %#04x)", tag, h, result.StructHandle)
			}
			frag = frag[2:]
		}
		if len(frag) == 0 && fragStatus == byte(CIPStatus_PartialTransfer) {
			return nil, fmt.Errorf("raw read of %s: FragRead at offset %d returned no data", tag, offset)
		}
		buf.Write(frag)
		status = fragStatus
	}

	result.Data = buf.Bytes()
	return result, nil
}
