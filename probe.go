package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// probeImage reads the size of a picture from its header, upright as its
// EXIF orientation turns it.
func probeImage(path string) (w, h int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 64<<10)
	head, _ := br.Peek(64 << 10)
	cfg, _, err := image.DecodeConfig(br)
	if err != nil {
		return 0, 0, err
	}
	w, h = cfg.Width, cfg.Height
	if o := exifOrientation(head); o >= 5 && o <= 8 {
		w, h = h, w
	}
	return w, h, nil
}

// exifOrientation reads the orientation tag of a JPEG's EXIF data, 1 (as
// shot) when there is none.
func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		if marker == 0xDA || marker == 0xD9 { // start of scan, end of image
			return 1
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		seg := i + 4
		end := i + 2 + size
		if end > len(b) {
			end = len(b)
		}
		if marker == 0xE1 && end-seg > 14 && string(b[seg:seg+6]) == "Exif\x00\x00" {
			return tiffOrientation(b[seg+6 : end])
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off:]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// videoInfo is what probing a video found.
type videoInfo struct {
	W, H     int
	Duration time.Duration
	// HDR says its frames have a high dynamic range: PQ, HLG or Dolby
	// Vision.
	HDR bool
	// unsure says the boxes don't tell HDR for sure.
	unsure bool
}

// probeVideo reads a video's size and length: from the boxes of an MP4 or
// a QuickTime movie, else with ffprobe where it is installed.
func probeVideo(path string) (videoInfo, error) {
	if vi, err := probeMP4(path); err == nil && vi.W > 0 {
		if vi.unsure {
			vi.HDR = videoIsHDR(path)
		}
		return vi, nil
	}
	return probeFFprobe(path)
}

// videoIsHDR asks the system, else ffprobe, whether a video is of HDR.
func videoIsHDR(path string) bool {
	if t := avTools; t != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if hdr, err := t.VideoIsHDR(ctx, path); err == nil {
			return hdr
		}
	}
	vi, err := probeFFprobe(path)
	return err == nil && vi.HDR
}

var errNotMP4 = errors.New("not an MP4")

// probeMP4 walks an MP4's boxes for the movie's duration and the size of
// its video track, turned as the track's matrix turns it.
func probeMP4(path string) (videoInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return videoInfo{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return videoInfo{}, err
	}
	var vi videoInfo
	// Top level: find moov.
	var off int64
	found := false
	for off+8 <= st.Size() {
		typ, start, size, err := readBox(f, off, st.Size())
		if err != nil {
			return vi, err
		}
		if off == 0 && typ != "ftyp" && typ != "moov" && typ != "mdat" && typ != "wide" && typ != "free" && typ != "skip" {
			return vi, errNotMP4
		}
		if typ == "moov" {
			if size > 64<<20 {
				return vi, errNotMP4
			}
			buf := make([]byte, size-(start-off))
			if _, err := f.ReadAt(buf, start); err != nil {
				return vi, err
			}
			parseMoov(buf, &vi)
			found = true
			break
		}
		off += size
	}
	if !found {
		return vi, errNotMP4
	}
	return vi, nil
}

// readBox reads the header of the box at off: its type, where its body
// starts and its whole size.
func readBox(r io.ReaderAt, off, total int64) (string, int64, int64, error) {
	var h [16]byte
	if _, err := r.ReadAt(h[:8], off); err != nil {
		return "", 0, 0, err
	}
	size := int64(binary.BigEndian.Uint32(h[:4]))
	typ := string(h[4:8])
	start := off + 8
	switch size {
	case 1:
		if _, err := r.ReadAt(h[8:16], off+8); err != nil {
			return "", 0, 0, err
		}
		size = int64(binary.BigEndian.Uint64(h[8:16]))
		start = off + 16
	case 0:
		size = total - off
	}
	if size < start-off {
		return "", 0, 0, errNotMP4
	}
	return typ, start, size, nil
}

// boxes iterates the boxes in b.
func boxes(b []byte, fn func(typ string, body []byte)) {
	for len(b) >= 8 {
		size := int(binary.BigEndian.Uint32(b))
		typ := string(b[4:8])
		hdr := 8
		if size == 1 && len(b) >= 16 {
			size = int(binary.BigEndian.Uint64(b[8:]))
			hdr = 16
		} else if size == 0 {
			size = len(b)
		}
		if size < hdr || size > len(b) {
			return
		}
		fn(typ, b[hdr:size])
		b = b[size:]
	}
}

func parseMoov(b []byte, vi *videoInfo) {
	boxes(b, func(typ string, body []byte) {
		switch typ {
		case "mvhd":
			if len(body) < 4 {
				return
			}
			var scale uint32
			var dur uint64
			if body[0] == 1 && len(body) >= 32 {
				scale = binary.BigEndian.Uint32(body[20:])
				dur = binary.BigEndian.Uint64(body[24:])
			} else if len(body) >= 20 {
				scale = binary.BigEndian.Uint32(body[12:])
				dur = uint64(binary.BigEndian.Uint32(body[16:]))
			}
			if scale > 0 {
				vi.Duration = time.Duration(float64(dur) / float64(scale) * float64(time.Second))
			}
		case "trak":
			if vi.W > 0 {
				return
			}
			var w, h int
			var rotated, video, hdr, unsure bool
			boxes(body, func(typ string, body []byte) {
				switch typ {
				case "tkhd":
					// The matrix and the size are the last 44 bytes.
					if len(body) < 44 {
						return
					}
					m := body[len(body)-44:]
					a := int32(binary.BigEndian.Uint32(m[0:]))
					bb := int32(binary.BigEndian.Uint32(m[4:]))
					rotated = a == 0 && bb != 0
					w = int(binary.BigEndian.Uint32(m[36:]) >> 16)
					h = int(binary.BigEndian.Uint32(m[40:]) >> 16)
				case "mdia":
					boxes(body, func(typ string, body []byte) {
						switch typ {
						case "hdlr":
							if len(body) >= 12 && string(body[8:12]) == "vide" {
								video = true
							}
						case "minf":
							h, sure := sampleEntryColors(body)
							hdr = hdr || h
							unsure = unsure || !sure
						}
					})
				}
			})
			if video && w > 0 && h > 0 {
				if rotated {
					w, h = h, w
				}
				vi.W, vi.H = w, h
				vi.HDR, vi.unsure = hdr, unsure && !hdr
			}
		}
	})
}

// sampleEntryHDR reports whether the video sample entry in a track's minf
// box is of HDR: a Dolby Vision entry or configuration, or colors with
// the PQ or HLG transfer.
func sampleEntryHDR(minf []byte) bool {
	hdr, _ := sampleEntryColors(minf)
	return hdr
}

// sampleEntryColors reports whether the video sample entry in a track's
// minf box is of HDR, and whether that is sure: a 10-bit HEVC or AV1
// stream without a colr box says its transfer in its own headers only.
func sampleEntryColors(minf []byte) (hdr, sure bool) {
	sure = true
	boxes(minf, func(typ string, body []byte) {
		if typ != "stbl" {
			return
		}
		boxes(body, func(typ string, body []byte) {
			// stsd: a version, flags and a count, then the entries.
			if typ != "stsd" || len(body) < 8 {
				return
			}
			boxes(body[8:], func(entry string, body []byte) {
				switch entry {
				case "dvh1", "dvhe", "dva1", "dvav":
					hdr = true
					return
				}
				// A visual sample entry's fields take 78 bytes; its boxes
				// follow.
				if len(body) < 78 {
					return
				}
				colr, deep := false, false
				boxes(body[78:], func(typ string, body []byte) {
					switch typ {
					case "hvcC":
						// general_profile_idc: 2 is Main 10.
						deep = len(body) > 1 && body[1]&0x1f == 2
					case "av1C":
						// high_bitdepth.
						deep = len(body) > 2 && body[2]&0x40 != 0
					case "dvcC", "dvvC", "dvwC":
						hdr = true
					case "colr":
						colr = true
						if len(body) >= 10 && (string(body[:4]) == "nclx" || string(body[:4]) == "nclc") {
							switch binary.BigEndian.Uint16(body[6:8]) {
							case 16, 18: // SMPTE ST 2084 (PQ), ARIB STD-B67 (HLG)
								hdr = true
							}
						}
					}
				})
				if !colr && !hdr && deep {
					sure = false
				}
			})
		})
	})
	return hdr, sure
}

// probeFFprobe asks ffprobe, when installed, for what other containers
// hold.
func probeFFprobe(path string) (videoInfo, error) {
	bin := findTool("ffprobe")
	if bin == "" {
		return videoInfo{}, errors.New("ffprobe not found")
	}
	out, err := exec.Command(bin, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,color_transfer:stream_side_data=rotation:format=duration",
		"-of", "json", path).Output()
	if err != nil {
		return videoInfo{}, err
	}
	var r struct {
		Streams []struct {
			Width, Height int
			Transfer      string `json:"color_transfer"`
			SideData      []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&r); err != nil {
		return videoInfo{}, err
	}
	var vi videoInfo
	if len(r.Streams) > 0 {
		s := r.Streams[0]
		vi.W, vi.H = s.Width, s.Height
		vi.HDR = s.Transfer == "smpte2084" || s.Transfer == "arib-std-b67"
		for _, sd := range s.SideData {
			if int(sd.Rotation)%180 != 0 {
				vi.W, vi.H = vi.H, vi.W
			}
		}
	}
	if d, err := strconv.ParseFloat(r.Format.Duration, 64); err == nil {
		vi.Duration = time.Duration(d * float64(time.Second))
	}
	return vi, nil
}

// findTool finds a command line tool on the PATH or where Homebrew puts
// them, since apps started from the Dock get a short PATH.
func findTool(name string) string {
	toolMu.Lock()
	defer toolMu.Unlock()
	if p, ok := toolCache[name]; ok {
		return p
	}
	p, err := exec.LookPath(name)
	if err != nil {
		p = ""
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
			cand := dir + "/" + name
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				p = cand
				break
			}
		}
	}
	toolCache[name] = p
	return p
}

// probeConverted reads the size of a picture Go does not decode, as a
// HEIC, with sips on macOS or ffprobe elsewhere.
func probeConverted(path string) (int, int) {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("/usr/bin/sips", "-g", "pixelWidth", "-g", "pixelHeight", "-g", "orientation", path).Output()
		if err == nil {
			var w, h, o int
			for _, line := range strings.Split(string(out), "\n") {
				f := strings.Fields(line)
				if len(f) != 2 {
					continue
				}
				n, _ := strconv.Atoi(f[1])
				switch f[0] {
				case "pixelWidth:":
					w = n
				case "pixelHeight:":
					h = n
				case "orientation:":
					o = n
				}
			}
			if o >= 5 && o <= 8 {
				w, h = h, w
			}
			return w, h
		}
	}
	if vi, err := probeFFprobe(path); err == nil {
		return vi.W, vi.H
	}
	return 0, 0
}
