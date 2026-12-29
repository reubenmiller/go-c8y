package microservices

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testManifest = `{"name":"my-svc","version":"1.0.0","requiredRoles":["ROLE_A"],"roles":["ROLE_OLD"],` +
	`"resources":{"cpu":"1","memory":"1G"},"livenessProbe":{"httpGet":{"path":"/health"}},"later":{"big":12345678901234567890,"html":"<a&b>"}}`

type zipEntry struct {
	name, content string
	method        uint16
}

func writeZip(t *testing.T, path string, entries ...zipEntry) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for _, e := range entries {
		entry, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: e.method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, e.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPatchManifest(t *testing.T) {
	cases := []struct {
		name  string
		patch any
		want  string
	}{
		{"nested objects are merged", map[string]any{"resources": Resources{CPU: "0.5"}}, `{"a":"x","list":[1],"n":1.0,"resources":{"cpu":"0.5","memory":"1G"}}`},
		{"a new object", map[string]any{"requestedResources": RequestedResources{Memory: "1Mi"}}, `{"a":"x","list":[1],"n":1.0,"requestedResources":{"memory":"1Mi"},"resources":{"cpu":"1","memory":"1G"}}`},
		{"null removes", json.RawMessage(`{"a":null,"resources":{"cpu":null},"missing":null,"new":{"b":null}}`), `{"list":[1],"n":1.0,"new":{},"resources":{"memory":"1G"}}`},
		{"a list is replaced", []byte(`{"list":["b"]}`), `{"a":"x","list":["b"],"n":1.0,"resources":{"cpu":"1","memory":"1G"}}`},
		{"an object replaces a value", json.RawMessage(`{"a":{"b":"<&>"}}`), `{"a":{"b":"<&>"},"list":[1],"n":1.0,"resources":{"cpu":"1","memory":"1G"}}`},
		{"empty", map[string]any{}, `{"a":"x","list":[1],"n":1.0,"resources":{"cpu":"1","memory":"1G"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PatchManifest([]byte(`{"a":"x","list":[1],"n":1.0,"resources":{"cpu":"1","memory":"1G"}}`), tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if compact := strings.NewReplacer("\n", "", " ", "").Replace(string(got)); compact != tc.want {
				t.Errorf("got  %s\nwant %s", compact, tc.want)
			}
		})
	}

	for name, patch := range map[string]any{"list": []string{"a"}, "nil": nil, "text": json.RawMessage(`"x"`), "invalid": []byte(`{`), "two": []byte(`{} {}`)} {
		if _, err := PatchManifest([]byte(`{}`), patch); err == nil {
			t.Errorf("patch %s: expected an error", name)
		}
	}
	if _, err := PatchManifest([]byte(`[]`), map[string]any{}); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("err = %v, want ErrInvalidManifest", err)
	}
}

func TestReadManifest(t *testing.T) {
	dir := t.TempDir()
	good, none, broken := filepath.Join(dir, "good.zip"), filepath.Join(dir, "none.zip"), filepath.Join(dir, "broken.zip")
	writeZip(t, good, zipEntry{"image.tar", "x", zip.Store}, zipEntry{"cumulocity.json", testManifest, zip.Deflate})
	writeZip(t, none, zipEntry{"image.tar", "x", zip.Store}, zipEntry{"sub/cumulocity.json", "{}", zip.Store})
	writeZip(t, broken, zipEntry{"cumulocity.json", "{ broken", zip.Store})
	plain := filepath.Join(dir, "manifest")
	if err := os.WriteFile(plain, []byte(testManifest), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{good, plain} {
		if got, err := ReadManifest(path); err != nil || string(got) != testManifest {
			t.Errorf("%s: got %s, %v", path, got, err)
		}
	}
	for _, path := range []string{none, broken} {
		if _, err := ReadManifest(path); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%s: err = %v, want ErrInvalidManifest", path, err)
		}
	}
	if _, err := ReadManifest(filepath.Join(dir, "missing.zip")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want not exist", err)
	}
}

// deployServer records the requests, and the uploaded file.
type deployServer struct {
	uploaded   []byte
	uploadName string
	roles      map[string]any
	requests   int
	failUpload bool
}

func (d *deployServer) handle(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		d.requests++
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"applications":[],"statistics":{"currentPage":1,"pageSize":1}}`))
		case strings.HasSuffix(r.URL.Path, "/binaries"):
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Errorf("upload: %v", err)
				return
			}
			d.uploaded, _ = io.ReadAll(file)
			d.uploadName = header.Filename
			if d.failUpload {
				w.WriteHeader(http.StatusUnprocessableEntity)
			}
			_, _ = w.Write([]byte(`{"id":"bin1"}`))
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&d.roles)
			_, _ = w.Write([]byte(`{"id":"77"}`))
		default:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"77","name":"my-svc","self":"https://x/application/applications/77"}`))
		}
	}
}

func TestDeployManifestPatch(t *testing.T) {
	image := strings.Repeat("layer ", 5000)
	patch := map[string]any{"resources": Resources{CPU: "0.5"}, "requiredRoles": []string{"ROLE_B"}}

	setup := func(t *testing.T) (file, tmp string) {
		tmp = t.TempDir()
		t.Setenv("TMPDIR", tmp)
		t.Setenv("TMP", tmp)
		file = filepath.Join(t.TempDir(), "my-svc.zip")
		writeZip(t, file, zipEntry{"cumulocity.json", testManifest, zip.Deflate}, zipEntry{"image.tar", image, zip.Deflate}, zipEntry{"stored.txt", "abc", zip.Store})
		return file, tmp
	}
	assertNoCopy := func(t *testing.T, tmp string) {
		t.Helper()
		left, err := filepath.Glob(filepath.Join(tmp, "c8y-microservice-*"))
		if err != nil || len(left) != 0 {
			t.Errorf("temporary files are left: %v %v", left, err)
		}
	}

	t.Run("uploads a copy with the new manifest", func(t *testing.T) {
		file, tmp := setup(t)
		before, _ := os.ReadFile(file)
		server := &deployServer{}
		svc, closeFn := testService(server.handle(t))
		defer closeFn()

		if res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, SkipSubscription: true, ManifestPatch: patch}); res.Err != nil {
			t.Fatal(res.Err)
		}
		if server.uploadName != "my-svc.zip" {
			t.Errorf("file name = %q", server.uploadName)
		}
		if after, _ := os.ReadFile(file); string(after) != string(before) {
			t.Error("the original file was changed")
		}
		assertNoCopy(t, tmp)

		uploaded := filepath.Join(t.TempDir(), "uploaded.zip")
		if err := os.WriteFile(uploaded, server.uploaded, 0o600); err != nil {
			t.Fatal(err)
		}
		manifest, err := ReadManifest(uploaded)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"cpu": "0.5"`, `"memory": "1G"`, `"ROLE_B"`, `12345678901234567890`, `"<a&b>"`, `"path": "/health"`} {
			if !strings.Contains(string(manifest), want) {
				t.Errorf("the manifest has no %s:\n%s", want, manifest)
			}
		}
		original, _ := zip.OpenReader(file)
		defer original.Close()
		repacked, err := zip.OpenReader(uploaded)
		if err != nil {
			t.Fatal(err)
		}
		defer repacked.Close()
		if len(repacked.File) != len(original.File) {
			t.Fatalf("files = %d, want %d", len(repacked.File), len(original.File))
		}
		for i, f := range repacked.File {
			o := original.File[i]
			if f.Name != o.Name {
				t.Errorf("file %d = %s, want %s", i, f.Name, o.Name)
			}
			if f.Name != ManifestFile && (f.CRC32 != o.CRC32 || f.CompressedSize64 != o.CompressedSize64 || f.Method != o.Method) {
				t.Errorf("%s was changed", f.Name)
			}
		}
	})

	t.Run("removes the copy after an error", func(t *testing.T) {
		file, tmp := setup(t)
		server := &deployServer{failUpload: true}
		svc, closeFn := testService(server.handle(t))
		defer closeFn()
		res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, SkipSubscription: true, ManifestPatch: patch})
		if res.Err == nil || !strings.Contains(res.Err.Error(), file) {
			t.Errorf("err = %v, want one with the path of the original file", res.Err)
		}
		assertNoCopy(t, tmp)
	})

	t.Run("without an upload the changed roles are used", func(t *testing.T) {
		file, _ := setup(t)
		server := &deployServer{}
		svc, closeFn := testService(server.handle(t))
		defer closeFn()
		if res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, SkipUpload: true, SkipSubscription: true, ManifestPatch: patch}); res.Err != nil {
			t.Fatal(res.Err)
		}
		if roles, _ := server.roles["requiredRoles"].([]any); len(roles) != 1 || roles[0] != "ROLE_B" {
			t.Errorf("roles = %v", server.roles)
		}
		if server.uploaded != nil {
			t.Error("the file was uploaded")
		}
	})

	t.Run("sends nothing for a manifest which can not be changed", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "broken.zip")
		writeZip(t, file, zipEntry{"cumulocity.json", "{ broken", zip.Store})
		server := &deployServer{}
		svc, closeFn := testService(server.handle(t))
		defer closeFn()
		res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, ManifestPatch: patch})
		if !errors.Is(res.Err, ErrInvalidManifest) || server.requests != 0 {
			t.Errorf("err = %v, requests = %d", res.Err, server.requests)
		}
	})
}
