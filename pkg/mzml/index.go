package mzml

import (
	"bufio"
	"crypto/sha1"
	"fmt"
	"hash"
	"io"
	"os"
)

const indexedSchemaLocation = NamespaceURI + " https://raw.githubusercontent.com/HUPO-PSI/mzML/master/schema/schema_1.1/mzML1.1.0_idx.xsd"

type indexWriter struct {
	io.Writer
	checksum hash.Hash
	written  int64
	spool    *os.File
	offsets  *bufio.Writer
}

func (idx *indexWriter) Write(data []byte) (int, error) {
	n, err := idx.Writer.Write(data)
	idx.written += int64(n)
	_, _ = idx.checksum.Write(data[:n])
	return n, err
}

func (idx *indexWriter) position(buffer *bufio.Writer) int64 {
	return idx.written + int64(buffer.Buffered())
}

func (idx *indexWriter) record(id string, offset int64) error {
	_, err := fmt.Fprintf(idx.offsets, "<offset idRef=%q>%d</offset>\n", id, offset)
	return err
}

func (idx *indexWriter) close(buffer *bufio.Writer) error {
	if err := idx.offsets.Flush(); err != nil {
		return err
	}
	if _, err := idx.spool.Seek(0, io.SeekStart); err != nil {
		return err
	}

	indexOffset := idx.position(buffer)
	fmt.Fprintln(buffer, `<indexList count="1"><index name="spectrum">`)
	if _, err := io.Copy(buffer, idx.spool); err != nil {
		return err
	}
	fmt.Fprintln(buffer, "</index></indexList>")
	fmt.Fprintf(buffer, "<indexListOffset>%d</indexListOffset>\n<fileChecksum>", indexOffset)
	if err := buffer.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(buffer, "%x</fileChecksum>\n</indexedmzML>\n", idx.checksum.Sum(nil))
	return err
}

func (idx *indexWriter) removeSpool() {
	idx.spool.Close()
	os.Remove(idx.spool.Name())
}

func newIndexWriter(sink io.Writer, dir string) (*indexWriter, error) {
	spool, err := os.CreateTemp(dir, "cdf2ms-mzml-index-*")
	if err != nil {
		return nil, err
	}
	return &indexWriter{Writer: sink, checksum: sha1.New(), spool: spool, offsets: bufio.NewWriter(spool)}, nil
}
