package gologix

import (
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf16"
)

// STRINGIEntry is one language variant of a CIP international string (STRINGI, 0xDE).
type STRINGIEntry struct {
	// Language is the 3 character ISO 639-2/T language code, e.g. "eng" or "deu".
	Language string
	// CharStringType is the CIP type the text was encoded with: STRING (0xD0),
	// STRING2 (0xD5), STRINGN (0xD9) or SHORT_STRING (0xDA).
	CharStringType CIPType
	// CharSet is the IANA MIBenum character set identifier (e.g. 4 = ISO-8859-1, 106 = UTF-8, 1000 = UCS-2).
	CharSet uint16
	// Value is the decoded text.
	Value string
}

// STRINGI is the Go representation of a CIP international string (STRINGI, type code 0xDE).
// It can hold the same text in several languages.
type STRINGI []STRINGIEntry

// String returns the text of the first language entry (or "" if there is none).
func (s STRINGI) String() string {
	if len(s) == 0 {
		return ""
	}
	return s[0].Value
}

// Lookup returns the text for the given ISO 639-2/T language code.
func (s STRINGI) Lookup(language string) (string, bool) {
	for _, e := range s {
		if e.Language == language {
			return e.Value, true
		}
	}
	return "", false
}

// readSTRINGI decodes a STRINGI value as defined in CIP Vol. 1 Appendix C:
//
//	USINT  number of internationalized strings
//	then for each string:
//	  USINT[3] language code
//	  USINT    character string type (0xD0, 0xD5, 0xD9 or 0xDA)
//	  UINT     character set (IANA MIBenum)
//	  ...      the string itself, encoded as the given character string type
func readSTRINGI(r io.Reader) (STRINGI, error) {
	var count uint8
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("STRINGI string count: %w", err)
	}
	result := make(STRINGI, 0, count)
	for i := 0; i < int(count); i++ {
		var hdr struct {
			Language [3]byte
			Type     CIPType
			CharSet  uint16
		}
		if err := binary.Read(r, binary.LittleEndian, &hdr); err != nil {
			return nil, fmt.Errorf("STRINGI entry %d header: %w", i, err)
		}
		val, err := readCIPCharString(hdr.Type, r)
		if err != nil {
			return nil, fmt.Errorf("STRINGI entry %d: %w", i, err)
		}
		result = append(result, STRINGIEntry{
			Language:       string(hdr.Language[:]),
			CharStringType: hdr.Type,
			CharSet:        hdr.CharSet,
			Value:          val,
		})
	}
	return result, nil
}

// readCIPCharString decodes one of the elementary CIP character string types
// that may appear inside a STRINGI.
func readCIPCharString(t CIPType, r io.Reader) (string, error) {
	switch t {
	case CIPTypeSTRING_SHORT: // SHORT_STRING: USINT length + 1 byte chars
		var n uint8
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			return "", fmt.Errorf("SHORT_STRING length: %w", err)
		}
		return readCharBytes(r, int(n))
	case CIPTypeSTRING_UNKNOWN: // STRING: UINT length + 1 byte chars
		var n uint16
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			return "", fmt.Errorf("STRING length: %w", err)
		}
		return readCharBytes(r, int(n))
	case CIPTypeSTRING_UNKNOWN2: // STRING2: UINT length + 2 byte chars
		var n uint16
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			return "", fmt.Errorf("STRING2 length: %w", err)
		}
		return readUTF16(r, int(n))
	case CIPTypeSTRING_UNKNOWN3: // STRINGN: UINT char size + UINT length + chars
		var hdr struct {
			CharSize uint16
			Length   uint16
		}
		if err := binary.Read(r, binary.LittleEndian, &hdr); err != nil {
			return "", fmt.Errorf("STRINGN header: %w", err)
		}
		switch hdr.CharSize {
		case 1:
			return readCharBytes(r, int(hdr.Length))
		case 2:
			return readUTF16(r, int(hdr.Length))
		case 4:
			runes := make([]uint32, hdr.Length)
			if err := binary.Read(r, binary.LittleEndian, &runes); err != nil {
				return "", fmt.Errorf("STRINGN data: %w", err)
			}
			out := make([]rune, len(runes))
			for i, c := range runes {
				out[i] = rune(c)
			}
			return string(out), nil
		default:
			return "", fmt.Errorf("STRINGN with unsupported character size %d", hdr.CharSize)
		}
	default:
		return "", fmt.Errorf("unsupported character string type %v", t)
	}
}

func readCharBytes(r io.Reader, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", fmt.Errorf("string data: %w", err)
	}
	return string(buf), nil
}

func readUTF16(r io.Reader, n int) (string, error) {
	buf := make([]uint16, n)
	if err := binary.Read(r, binary.LittleEndian, &buf); err != nil {
		return "", fmt.Errorf("string data: %w", err)
	}
	return string(utf16.Decode(buf)), nil
}
