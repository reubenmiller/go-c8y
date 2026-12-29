package microservices

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidManifest is wrapped by the errors of [ReadManifest] and
// [PatchManifest] when the manifest (cumulocity.json) is missing or is not a
// JSON object.
var ErrInvalidManifest = errors.New("invalid microservice manifest")

// ReadManifest returns the manifest (cumulocity.json) of a microservice. The
// path is a zip file with the manifest in its root folder, or else the manifest
// itself. All properties are returned, also the ones which [Manifest] does not
// have. A missing manifest, or one which is not a JSON object, is an
// [ErrInvalidManifest].
func ReadManifest(path string) (json.RawMessage, error) {
	if !strings.HasSuffix(path, ".zip") {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return checkManifest(path, raw)
	}

	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("could not read the zip file. path=%s. %w", path, err)
	}
	defer archive.Close()

	// as GetManifestContents: the last one is used if there are several
	var manifest *zip.File
	for _, file := range archive.File {
		if isManifest(file) {
			manifest = file
		}
	}
	if manifest == nil {
		return nil, fmt.Errorf("%w: %s has no %s", ErrInvalidManifest, path, ManifestFile)
	}
	content, err := manifest.Open()
	if err != nil {
		return nil, err
	}
	defer content.Close()
	raw, err := io.ReadAll(content)
	if err != nil {
		return nil, err
	}
	return checkManifest(path, raw)
}

func checkManifest(path string, raw []byte) (json.RawMessage, error) {
	if _, err := decodeObject(raw); err != nil {
		return nil, fmt.Errorf("%w: path=%s. %w", ErrInvalidManifest, path, err)
	}
	return raw, nil
}

func isManifest(file *zip.File) bool {
	return strings.EqualFold(file.Name, ManifestFile)
}

// PatchManifest applies a JSON merge patch (RFC 7396) to a manifest: objects
// are merged, null removes a property, and any other value, also a list,
// replaces the one of the manifest. The patch is a value which encodes to a JSON
// object, or the JSON itself as a json.RawMessage or []byte. Properties which
// are not in the patch are kept, also the ones which [Manifest] does not have.
//
// Do not use a [Manifest] as the patch: it always has requiredRoles, so the
// required roles would be removed. Use a map with the properties to change:
//
//	map[string]any{"resources": microservices.Resources{CPU: "0.5"}}
func PatchManifest(manifest []byte, patch any) ([]byte, error) {
	target, err := decodeObject(manifest)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	raw, ok := patch.([]byte)
	if !ok {
		if raw, err = json.Marshal(patch); err != nil {
			return nil, fmt.Errorf("could not encode the manifest patch. %w", err)
		}
	}
	changes, err := decodeObject(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid manifest patch. %w", err)
	}

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(mergePatch(target, changes)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// mergePatch is MergePatch of RFC 7396 for a patch which is an object.
func mergePatch(target, patch map[string]any) map[string]any {
	if target == nil {
		target = make(map[string]any, len(patch))
	}
	for key, value := range patch {
		switch value := value.(type) {
		case nil:
			delete(target, key)
		case map[string]any:
			current, _ := target[key].(map[string]any)
			target[key] = mergePatch(current, value)
		default:
			target[key] = value
		}
	}
	return target
}

// decodeObject decodes one JSON object. Numbers keep their text.
func decodeObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var out map[string]any
	if err := decoder.Decode(&out); err != nil {
		return nil, fmt.Errorf("expected a JSON object: %w", err)
	}
	if out == nil {
		return nil, errors.New("expected a JSON object, got null")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("expected one JSON object, got more")
	}
	return out, nil
}

// repackWithManifest writes a copy of the zip file with another manifest to a
// new temporary folder. The copy has the same file name. The other files, such
// as the docker image, are copied without packing them again. Call remove when
// the copy is not needed anymore.
func repackWithManifest(path string, manifest []byte) (copied string, remove func(), err error) {
	dir, err := os.MkdirTemp("", "c8y-microservice-")
	if err != nil {
		return "", nil, err
	}
	remove = func() { _ = os.RemoveAll(dir) }
	copied = filepath.Join(dir, filepath.Base(path))
	if err := writeWithManifest(copied, path, manifest); err != nil {
		remove()
		return "", nil, fmt.Errorf("could not change the manifest in a copy of the zip file. path=%s. %w", path, err)
	}
	return copied, remove, nil
}

func writeWithManifest(dst, src string, manifest []byte) (err error) {
	in, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, out.Close())
	}()

	writer := zip.NewWriter(out)
	for _, file := range in.File {
		if !isManifest(file) {
			if err := writer.Copy(file); err != nil {
				return err
			}
			continue
		}
		entry, err := writer.CreateHeader(&zip.FileHeader{
			Name:     file.Name,
			Method:   zip.Deflate,
			Modified: file.Modified,
		})
		if err != nil {
			return err
		}
		if _, err := entry.Write(manifest); err != nil {
			return err
		}
	}
	return writer.Close()
}
