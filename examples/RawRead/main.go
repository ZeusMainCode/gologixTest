package main

import (
	"log"
	"os"

	"github.com/danomagnum/gologix"
)

// Demo program for reading tag links (any tag path) as raw bytes, without
// needing to know the data type or define a matching Go struct.
//
// usage: RawRead <plc ip> <tag link> [<tag link> ...]
func main() {
	if len(os.Args) < 3 {
		log.Fatalf("usage: %s <plc ip> <tag link> [<tag link> ...]", os.Args[0])
	}

	client := gologix.NewClient(os.Args[1])
	if err := client.Connect(); err != nil {
		log.Fatalf("Error opening client: %v", err)
	}
	defer client.Disconnect()

	for _, tag := range os.Args[2:] {
		raw, err := client.ReadRaw(tag, 1)
		if err != nil {
			log.Printf("%s: error: %v", tag, err)
			continue
		}
		if raw.IsStruct() {
			log.Printf("%s: struct handle %#04x, %d bytes: % x", tag, raw.StructHandle, len(raw.Data), raw.Data)
		} else {
			log.Printf("%s: type %v, %d bytes: % x", tag, raw.Type, len(raw.Data), raw.Data)
		}
	}
}
