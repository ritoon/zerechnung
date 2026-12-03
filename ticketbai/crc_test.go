package ticketbai

import "testing"

// TestCRCTable compares the table of the CRC-8 with rows of the table of
// the Java class of section 4 of annex V of Orden Foral 802/2021 of Álava:
// the first, the ninth and the last of its 32 rows of 8 entries.
func TestCRCTable(t *testing.T) {
	rows := map[int][8]byte{
		0:  {0x00, 0x07, 0x0E, 0x09, 0x1C, 0x1B, 0x12, 0x15},
		8:  {0xC7, 0xC0, 0xC9, 0xCE, 0xDB, 0xDC, 0xD5, 0xD2},
		31: {0xE6, 0xE1, 0xE8, 0xEF, 0xFA, 0xFD, 0xF4, 0xF3},
	}
	for r, want := range rows {
		if got := [8]byte(crcTable[8*r : 8*r+8]); got != want {
			t.Errorf("row %d: % X, want % X", r, got, want)
		}
	}
}
