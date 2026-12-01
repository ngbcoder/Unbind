//go:build windows

package metadata

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// registryCodes reads activation codes from the Windows registry.
//
// The C# original reads HKLM\SOFTWARE\Audible\SWGIDMAP (and the Wow6432Node
// variant). Value names 0-8 are 4-byte activation blobs; 0xffffffff is
// skipped.
func registryCodes() []string {
	var codes []string

	keys := []string{
		`SOFTWARE\Audible\SWGIDMAP`,
		`SOFTWARE\Wow6432Node\Audible\SWGIDMAP`,
	}

	for _, keyPath := range keys {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		defer key.Close()

		names, err := key.ReadValueNames(0)
		if err != nil {
			continue
		}

		for _, name := range names {
			// Only value names 0-8.
			if len(name) != 1 || name[0] < '0' || name[0] > '8' {
				continue
			}

			// Read the value as binary.
			val, _, err := key.GetBinaryValue(name)
			if err != nil || len(val) < 4 {
				continue
			}

			code := binary.LittleEndian.Uint32(val[:4])
			if code == 0xFFFFFFFF {
				continue
			}
			codes = append(codes, fmt.Sprintf("%08X", code))
		}
	}

	return codes
}
