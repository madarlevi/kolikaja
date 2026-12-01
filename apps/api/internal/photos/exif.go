// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import "encoding/binary"

// exifOrientation returns the orientation tag (0x0112) of a JPEG's EXIF block, or 1 when there
// is none or it cannot be read. It reads only the first IFD and checks every offset, so a
// malformed or hostile header can only make it return 1.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for steps := 0; steps < 64 && i+4 <= len(data); steps++ {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		switch {
		case marker == 0xFF: // fill byte
			i++
			continue
		case marker == 0xD9 || marker == 0xDA: // end of image, start of scan: no EXIF before it
			return 1
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7): // no length
			i += 2
			continue
		}
		length := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if length < 2 || i+2+length > len(data) {
			return 1
		}
		segment := data[i+4 : i+2+length]
		if marker == 0xE1 && len(segment) >= 6 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		i += 2 + length
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(t[2:4]) != 42 {
		return 1
	}
	ifd := int64(order.Uint32(t[4:8]))
	if ifd < 8 || ifd+2 > int64(len(t)) {
		return 1
	}
	n := int64(order.Uint16(t[ifd : ifd+2]))
	for k := int64(0); k < n && k < 512; k++ {
		e := ifd + 2 + k*12
		if e+12 > int64(len(t)) {
			return 1
		}
		if order.Uint16(t[e:e+2]) != 0x0112 {
			continue
		}
		// SHORT, count 1: the value is in the first two bytes of the value field.
		if order.Uint16(t[e+2:e+4]) != 3 || order.Uint32(t[e+4:e+8]) != 1 {
			return 1
		}
		v := int(order.Uint16(t[e+8 : e+10]))
		if v < 1 || v > 8 {
			return 1
		}
		return v
	}
	return 1
}
