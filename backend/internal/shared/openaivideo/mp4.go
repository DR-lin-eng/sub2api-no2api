package openaivideo

import (
	"encoding/binary"
	"errors"
)

// MP4 validation walks ISO BMFF boxes. It accepts both faststart (moov before
// mdat) and non-faststart layouts and requires at least one video track.

var mp4Brands = map[string]bool{
	"isom": true, "iso2": true, "iso3": true, "iso4": true, "iso5": true, "iso6": true,
	"iso7": true, "iso8": true, "iso9": true, "mp41": true, "mp42": true, "avc1": true,
	"M4V ": true, "dash": true,
}

type mp4Box struct {
	typ  string
	body []byte
}

func nextBox(b []byte) (mp4Box, int, error) {
	if len(b) < 8 {
		return mp4Box{}, 0, errors.New("truncated box header")
	}
	size := uint64(binary.BigEndian.Uint32(b[0:4]))
	typ := string(b[4:8])
	for i := range 4 {
		if typ[i] < 0x20 || typ[i] > 0x7e {
			return mp4Box{}, 0, errors.New("invalid box type")
		}
	}
	header := uint64(8)
	switch size {
	case 0:
		size = uint64(len(b))
	case 1:
		if len(b) < 16 {
			return mp4Box{}, 0, errors.New("truncated box header")
		}
		size = binary.BigEndian.Uint64(b[8:16])
		header = 16
	}
	if size < header || size > uint64(len(b)) {
		return mp4Box{}, 0, errors.New("invalid or truncated box size")
	}
	return mp4Box{typ: typ, body: b[header:size]}, int(size), nil
}

func childBoxes(b []byte, visit func(mp4Box) error) error {
	for len(b) > 0 {
		box, n, err := nextBox(b)
		if err != nil {
			return err
		}
		if errVisit := visit(box); errVisit != nil {
			return errVisit
		}
		b = b[n:]
	}
	return nil
}

// ValidateMP4 checks that data is a valid ISO BMFF MP4 container carrying a video track.
func ValidateMP4(data []byte) error {
	var boxes []mp4Box
	if err := childBoxes(data, func(box mp4Box) error {
		if len(boxes) >= 4096 {
			return errors.New("too many top-level MP4 boxes")
		}
		boxes = append(boxes, box)
		return nil
	}); err != nil {
		return err
	}
	if len(boxes) == 0 || boxes[0].typ != "ftyp" {
		return errors.New("missing ftyp box")
	}
	ftyp := boxes[0].body
	if len(ftyp) < 8 || (len(ftyp)-8)%4 != 0 {
		return errors.New("invalid ftyp box")
	}
	branded := mp4Brands[string(ftyp[0:4])]
	for i := 8; i+4 <= len(ftyp) && !branded; i += 4 {
		branded = mp4Brands[string(ftyp[i:i+4])]
	}
	if !branded {
		return errors.New("unsupported brand")
	}
	var moov []byte
	moovCount, mdatCount := 0, 0
	for _, box := range boxes[1:] {
		switch box.typ {
		case "ftyp":
			return errors.New("duplicate ftyp box")
		case "moov":
			moovCount++
			moov = box.body
		case "mdat":
			mdatCount++
		}
	}
	if moovCount != 1 {
		return errors.New("expected exactly one moov box")
	}
	if mdatCount == 0 {
		return errors.New("missing mdat box")
	}
	hasVideo := false
	errVideo := childBoxes(moov, func(trak mp4Box) error {
		if trak.typ != "trak" {
			return nil
		}
		return childBoxes(trak.body, func(mdia mp4Box) error {
			if mdia.typ != "mdia" {
				return nil
			}
			return childBoxes(mdia.body, func(hdlr mp4Box) error {
				if hdlr.typ == "hdlr" && len(hdlr.body) >= 12 && string(hdlr.body[8:12]) == "vide" {
					hasVideo = true
				}
				return nil
			})
		})
	})
	if errVideo != nil {
		return errVideo
	}
	if !hasVideo {
		return errors.New("missing video track")
	}
	return nil
}
