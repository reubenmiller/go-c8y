package core

import (
	"errors"
	"io"
	"os"
)

// UploadFileOptions are the fields shared by the options of the upload
// methods. The content is read from FilePath or Reader; a call which sets
// neither fails with [ErrNoUploadSource] and sends no request.
type UploadFileOptions struct {
	// FilePath is the file to upload. It is opened again for each attempt, so
	// the upload is sent again when it is retried.
	FilePath string
	// Reader is the content to upload. A reader which can seek (an io.ReadSeeker
	// such as *os.File or *bytes.Reader) is rewound for a retry. A reader which
	// cannot seek is read once: the upload is sent once, is not retried, and its
	// result is not Retryable. The SDK closes a Reader which is an io.Closer
	// when the request is done.
	Reader      io.Reader
	Name        string
	ContentType string

	// Properties are extra fields merged into the multipart "object" metadata
	// (e.g. custom fragments on a binary). An explicit Name/ContentType takes
	// precedence over a "name"/"type" supplied here.
	Properties map[string]any

	// ObjectIndent, when non-empty, pretty-prints the "object" metadata part with
	// this indent string (e.g. "   "). Empty keeps the compact single-line form.
	// The CLI sets it for a template-built object so the dry-run multipart shows
	// the same indented JSON v1 produced, while a plain --data object stays
	// compact.
	ObjectIndent string

	// Progress, when set, is called with the number of file bytes uploaded so
	// far and the file size (-1 when the size of a Reader is not known). It
	// counts the file content only, not the multipart envelope. It is called
	// from the goroutine that sends the request, and is also called when the
	// body is read for a dry run.
	Progress ProgressFunc
}

// IsZero checks if a read is defined or not. Either the FilePath or Reader must be set
func (s *UploadFileOptions) IsZero() bool {
	return s.FilePath == "" && s.Reader == nil
}

// Validate returns [ErrNoUploadSource] when neither FilePath nor Reader is
// set. Upload methods call it before anything is built or sent.
func (s UploadFileOptions) Validate() error {
	if s.IsZero() {
		return ErrNoUploadSource
	}
	return nil
}

// IsSet reports whether FilePath or Reader is set; it is the opposite of IsZero.
func (s *UploadFileOptions) IsSet() bool {
	return !s.IsZero()
}

// GetReader returns what the upload sends as the content of the file: the file
// at FilePath, opened on every call, or else Reader. A file opened here is an
// io.ReadCloser which whoever reads it closes; Close of the options does not
// close it. When Progress is set the content is wrapped so that it reports the
// bytes read. A file which cannot be opened gives a reader which returns the
// error when it is read.
func (s *UploadFileOptions) GetReader() any {
	r := s.Reader
	if s.FilePath != "" {
		r = SafeOpenFile(s.FilePath)
	}
	if s.Progress != nil && r != nil {
		if f, ok := r.(*os.File); ok {
			return NewProgressReader(f, ReaderSize(f), s.Progress)
		}
		if _, isErr := r.(ReaderError); !isErr {
			return NewProgressReader(r, ReaderSize(r), s.Progress)
		}
	}
	return r
}

// Close closes the Reader when it is a file which the caller opened; it does
// nothing for other readers.
func (s *UploadFileOptions) Close() error {
	if reader, ok := s.Reader.(*os.File); ok {
		return reader.Close()
	}
	return nil
}

// ReaderError is a reader which fails with Err on every Read. SafeOpenFile
// returns it for a file which cannot be opened, so that the error is reported
// when the request body is read instead of before.
type ReaderError struct {
	Err error
}

// Read returns the error of the reader and no data.
func (r ReaderError) Read(p []byte) (n int, err error) {
	return 0, r.Err
}

// Close does nothing and returns nil.
func (r ReaderError) Close() error {
	return nil
}

// SafeOpenFile opens the file at path for reading. It never fails: a file which
// cannot be opened gives a ReaderError, so the error surfaces when the content
// is read.
func SafeOpenFile(path string) io.ReadCloser {
	file, err := os.Open(path)
	if err != nil {
		return ReaderError{Err: err}
	}
	return file
}

// ErrNoUploadSource is the error of an upload whose options set neither
// FilePath nor Reader. The call fails before any request is sent.
var ErrNoUploadSource = errors.New("upload: set FilePath or Reader")
