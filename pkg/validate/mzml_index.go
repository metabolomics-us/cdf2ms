package validate

import (
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
)

type mzMLOffset struct {
	ID         string `xml:"idRef,attr"`
	ByteOffset int64  `xml:",chardata"`
}

type mzMLIndex struct {
	spectra        int
	indexOffset    int64
	declaredOffset int64
	checksumEnd    int64
	checksum       string
	mzMLClosed     bool
}

func (idx *mzMLIndex) read(dec *xml.Decoder, element xml.StartElement, offset int64, file *os.File) error {
	switch element.Name.Local {
	case "spectrum":
		if idx.mzMLClosed {
			return fmt.Errorf("mzML spectrum appears after the document payload")
		}
		idx.spectra++
	case "indexList":
		if !idx.mzMLClosed || idx.indexOffset != 0 {
			return fmt.Errorf("unexpected mzML indexList")
		}
		idx.indexOffset = offset
		return idx.readList(dec, element, file)
	case "indexListOffset":
		if idx.indexOffset == 0 || idx.declaredOffset != 0 {
			return fmt.Errorf("unexpected mzML indexListOffset")
		}
		if err := dec.DecodeElement(&idx.declaredOffset, &element); err != nil {
			return err
		}
		if idx.declaredOffset != idx.indexOffset {
			return fmt.Errorf("incorrect mzML indexListOffset")
		}
	case "fileChecksum":
		if idx.declaredOffset == 0 || idx.checksumEnd != 0 {
			return fmt.Errorf("unexpected mzML fileChecksum")
		}
		idx.checksumEnd = dec.InputOffset()
		return dec.DecodeElement(&idx.checksum, &element)
	}
	return nil
}

func (idx *mzMLIndex) readList(dec *xml.Decoder, list xml.StartElement, file *os.File) error {
	if attrInt(list, "count", -1) != 1 || idx.spectra == 0 {
		return fmt.Errorf("expected one nonempty mzML spectrum index")
	}
	index, err := indexStart(dec, "index")
	if err != nil {
		return err
	}
	if attrStr(index, "name") != "spectrum" {
		return fmt.Errorf("expected mzML spectrum index")
	}
	payload := xml.NewDecoder(bufReader(io.NewSectionReader(file, 0, idx.indexOffset)))
	for i := 0; i < idx.spectra; i++ {
		expected, err := nextSpectrumOffset(payload)
		if err != nil {
			return err
		}
		element, err := indexStart(dec, "offset")
		if err != nil {
			return err
		}
		var actual mzMLOffset
		if err := dec.DecodeElement(&actual, &element); err != nil {
			return err
		}
		if expected.ID == "" || actual != expected {
			return fmt.Errorf("mzML spectrum index entry %d: got %+v, want %+v", i, actual, expected)
		}
	}
	for _, expected := range []xml.Name{index.Name, list.Name} {
		if token, err := indexToken(dec); err != nil {
			return err
		} else if end, ok := token.(xml.EndElement); !ok || end.Name != expected {
			return fmt.Errorf("unexpected additional entry in mzML %s", expected.Local)
		}
	}
	return nil
}

func nextSpectrumOffset(dec *xml.Decoder) (mzMLOffset, error) {
	for {
		offset := dec.InputOffset()
		token, err := dec.Token()
		if err != nil {
			return mzMLOffset{}, err
		}
		start, ok := token.(xml.StartElement)
		if ok && start.Name.Local == "spectrum" && start.Name.Space == mzMLNS {
			return mzMLOffset{ID: attrStr(start, "id"), ByteOffset: offset}, dec.Skip()
		}
	}
}

func indexStart(dec *xml.Decoder, name string) (xml.StartElement, error) {
	token, err := indexToken(dec)
	if err != nil {
		return xml.StartElement{}, err
	}
	start, ok := token.(xml.StartElement)
	if !ok || start.Name.Local != name || start.Name.Space != mzMLNS {
		return xml.StartElement{}, fmt.Errorf("expected mzML <%s>", name)
	}
	return start, nil
}

func indexToken(dec *xml.Decoder) (xml.Token, error) {
	for {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch value := token.(type) {
		case xml.Comment:
			continue
		case xml.CharData:
			if strings.TrimSpace(string(value)) == "" {
				continue
			}
		}
		return token, nil
	}
}

func (idx *mzMLIndex) verify(file *os.File, opts Options, result *Result) error {
	if idx.indexOffset == 0 || idx.indexOffset != idx.declaredOffset || idx.checksumEnd <= idx.indexOffset {
		return fmt.Errorf("indexed mzML has an incomplete or incorrect index trailer")
	}
	result.IndexOK = true
	if opts.SkipSHA1 {
		return nil
	}
	digest := sha1.New()
	if _, err := io.Copy(digest, io.NewSectionReader(file, 0, idx.checksumEnd)); err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(idx.checksum), fmt.Sprintf("%x", digest.Sum(nil))) {
		return fmt.Errorf("indexed mzML fileChecksum mismatch")
	}
	result.SHA1OK = true
	return nil
}
