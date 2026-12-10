package httpcore

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"unsafe"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"resty.dev/v3"
)

// The HTTP client sends the parts of a multipart request again on a retry by
// seeking every part reader to its start. It closes the readers after each
// attempt, and it fails the retry for a part without a seekable reader (also a
// plain form field, which has none): the error of the response is then lost.
// PrepareUpload makes the parts safe to send more than once, and tells the
// caller when that is not possible, so the request is sent once.

// UploadState is what PrepareUpload found out about a multipart request.
type UploadState struct {
	// OneShot is true when a part reader cannot be read again (it has no Seek).
	// The request is then sent once, and a failure is not Retryable.
	OneShot bool

	closers []io.Closer
}

// IsOneShot reports whether the upload cannot be read again. It is false for a
// nil state (a request without an upload).
func (u *UploadState) IsOneShot() bool {
	return u != nil && u.OneShot
}

// Close closes the readers which the request opened or was given. Call it
// when the request is done.
func (u *UploadState) Close() {
	if u == nil {
		return
	}
	for _, c := range u.closers {
		_ = c.Close()
	}
	u.closers = nil
}

// PrepareUpload makes the parts of a multipart request readable once per
// attempt, as a retry needs:
//
//   - a part with a file path and no reader reads the file, which is opened
//     again for each attempt
//   - a reader with Seek is not closed by the HTTP client between the attempts
//     (Close of the state closes it), and its content type is detected once,
//     not on every attempt
//   - a file path of a pipe or a device cannot be read again: the request is
//     sent once, as for a reader without Seek
//   - a reader as the request body (the new content of a binary) is handled
//     the same way
//   - a plain form field gets an empty reader, which the HTTP client wants to
//     seek on a retry
//   - a reader without Seek (or whose Seek fails, as for a pipe) cannot be
//     read again: the request is sent once (RetryCount 0), and the state is
//     OneShot
//
// A request without multipart parts or a reader body is not changed.
func PrepareUpload(req *resty.Request) *UploadState {
	state := &UploadState{}
	for _, mf := range multipartFieldsOf(req) {
		if mf == nil {
			continue
		}
		switch {
		case len(mf.Values) > 0:
			if mf.Reader == nil {
				mf.Reader = bytes.NewReader(nil)
			}
		case mf.Reader == nil && mf.FilePath != "":
			st, err := os.Stat(mf.FilePath)
			if err != nil {
				// The HTTP client reports the file when the request is sent
				continue
			}
			if !st.Mode().IsRegular() {
				// A pipe or a device (such as /dev/stdin) cannot be read again
				state.OneShot = true
				continue
			}
			rf := &reopenFile{path: mf.FilePath}
			mf.Reader = rf
			mf.FileSize = st.Size()
			if mf.FileName == "" {
				mf.FileName = filepath.Base(mf.FilePath)
			}
			state.closers = append(state.closers, rf)
		case mf.Reader != nil:
			rs, ok := seekable(mf.Reader)
			if !ok {
				state.OneShot = true
				continue
			}
			if mf.FileSize == 0 {
				if n := core.ReaderSize(mf.Reader); n > 0 {
					mf.FileSize = n
				}
			}
			mf.Reader = state.keepOpen(rs)
		default:
			continue
		}
		if mf.ContentType == "" && len(mf.Values) == 0 {
			// The HTTP client would read the first bytes to detect the type, and
			// send them twice when the part is read again
			if rs, ok := mf.Reader.(io.ReadSeeker); ok {
				mf.ContentType = sniffContentType(rs)
			}
		}
	}
	// A reader as the request body (the new content of a binary) is read again
	// the same way. net/http closes it after each attempt too.
	if body, ok := req.Body.(io.Reader); ok {
		if _, isBuffer := body.(*bytes.Buffer); !isBuffer {
			if rs, ok := seekable(body); ok {
				req.Body = state.keepOpen(rs)
			} else {
				state.OneShot = true
			}
		}
	}
	if state.OneShot {
		req.SetRetryCount(0)
	}
	return state
}

// seekable returns r as an io.ReadSeeker when it can seek. A reader with a Seek
// method which fails (an *os.File of a pipe, such as os.Stdin) cannot.
func seekable(r io.Reader) (io.ReadSeeker, bool) {
	rs, ok := r.(io.ReadSeeker)
	if !ok {
		return nil, false
	}
	if _, err := rs.Seek(0, io.SeekCurrent); err != nil {
		return nil, false
	}
	return rs, true
}

// keepOpen returns a reader which the HTTP client does not close after an
// attempt, as the next one must read it again. A reader with Close is wrapped
// to hide it and is closed by Close of the state. Any other reader is returned
// as it is, so the HTTP client still sees its type (the Content-Length of a
// *bytes.Reader or *strings.Reader body is set from it).
func (u *UploadState) keepOpen(rs io.ReadSeeker) io.ReadSeeker {
	c, ok := rs.(io.Closer)
	if !ok {
		return rs
	}
	u.closers = append(u.closers, c)
	return seekOnly{rs}
}

// seekOnly hides the Close method of a reader, so the HTTP client does not
// close it after an attempt: it must be read again by the next one.
type seekOnly struct {
	io.ReadSeeker
}

// sniffContentType detects the content type from the first bytes the same way
// the HTTP client does, and puts the reader back to where it was. It returns
// "" when the reader cannot be read, which leaves the detection to the client.
func sniffContentType(rs io.ReadSeeker) string {
	pos, err := rs.Seek(0, io.SeekCurrent)
	if err != nil {
		return ""
	}
	buf := make([]byte, 512)
	n, err := io.ReadFull(rs, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return ""
	}
	if _, err := rs.Seek(pos, io.SeekStart); err != nil {
		return ""
	}
	return http.DetectContentType(buf[:n])
}

// reopenFile reads a file which is opened on the first read and again after
// a Seek to the start, so the file can be sent again after the HTTP client
// closed it. After Close it fails to read until it is rewound.
type reopenFile struct {
	path string

	mu     sync.Mutex
	f      *os.File
	closed bool
}

func (r *reopenFile) file() (*os.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, os.ErrClosed
	}
	if r.f == nil {
		f, err := os.Open(r.path)
		if err != nil {
			return nil, err
		}
		r.f = f
	}
	return r.f, nil
}

// Read reads the file from its current position.
func (r *reopenFile) Read(p []byte) (int, error) {
	f, err := r.file()
	if err != nil {
		return 0, err
	}
	return f.Read(p)
}

// Seek moves in the file. A seek to the start closes the file, which is opened
// again by the next read, and also clears the closed state.
func (r *reopenFile) Seek(offset int64, whence int) (int64, error) {
	if offset == 0 && whence == io.SeekStart {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.f != nil {
			_ = r.f.Close()
			r.f = nil
		}
		r.closed = false
		return 0, nil
	}
	f, err := r.file()
	if err != nil {
		return 0, err
	}
	return f.Seek(offset, whence)
}

// Close closes the file.
func (r *reopenFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
}

// multipartFieldsOf returns the multipart parts of a request. The HTTP client
// keeps them private.
func multipartFieldsOf(req *resty.Request) []*resty.MultipartField {
	field := reflect.ValueOf(req).Elem().FieldByName("multipartFields")
	if !field.IsValid() || !field.CanAddr() || field.IsNil() {
		return nil
	}
	slice := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
	fields, _ := slice.Interface().([]*resty.MultipartField)
	return fields
}
