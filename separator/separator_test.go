package separator

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func tarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for name, body := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func setup(t *testing.T, model, js string) (Source, *int) {
	t.Helper()
	tgz := tarball(t, map[string]string{
		"package/dist/" + jsName: js, "package/dist/" + mjsName: "mjs", "package/dist/" + wasmName: "wasm",
		"package/dist/other": "x", "../evil": "x",
	})
	hits := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		switch r.URL.Path {
		case "/model":
			w.Write([]byte(model))
		case "/ort.tgz":
			w.Write(tgz)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return Source{
		Dir: filepath.Join(t.TempDir(), "c"), ModelURL: srv.URL + "/model", OrtURL: srv.URL + "/ort.tgz",
		ModelSum: sum("model"), JSSum: sum("js"), MJSSum: sum("mjs"), WasmSum: sum("wasm"),
	}, hits
}

func TestFetchGetsTheFilesOnceAndThenNeedsNoNetwork(t *testing.T) {
	s, hits := setup(t, "model", "js")
	f, err := s.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		f.Model: "model", f.OrtJS: "js", f.OrtWasm: "wasm", filepath.Join(filepath.Dir(f.OrtJS), mjsName): "mjs",
	} {
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Errorf("%s holds %q, want %q", path, got, want)
		}
	}
	if all, _ := os.ReadDir(s.Dir); len(all) != 4 {
		t.Errorf("%d files in the cache, want 4", len(all))
	}
	*hits = 0
	if _, err := s.Fetch(context.Background()); err != nil || *hits != 0 {
		t.Fatalf("second time: %d requests, %v", *hits, err)
	}
}

func TestFetchReplacesADamagedFile(t *testing.T) {
	s, _ := setup(t, "model", "js")
	f, err := s.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f.Model, []byte("half"), 0o644)
	if _, err := s.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(f.Model); string(got) != "model" {
		t.Fatalf("model is %q", got)
	}
}

func TestFetchKeepsNothingThatIsNotWhatWasExpected(t *testing.T) {
	for _, c := range []struct{ model, js, bad string }{
		{"other", "js", modelName},
		{"model", "other", jsName},
	} {
		s, _ := setup(t, c.model, c.js)
		_, err := s.Fetch(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.bad) {
			t.Fatalf("error %v, want one naming %s", err, c.bad)
		}
		if _, err := os.Stat(filepath.Join(s.Dir, c.bad)); err == nil {
			t.Errorf("%s was kept", c.bad)
		}
		left, _ := filepath.Glob(filepath.Join(s.Dir, "*.part*"))
		if len(left) != 0 {
			t.Errorf("left behind: %v", left)
		}
	}
}

func TestFetchReportsAMissingFile(t *testing.T) {
	s, _ := setup(t, "model", "js")
	s.ModelURL += "-gone"
	if _, err := s.Fetch(context.Background()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("error %v", err)
	}
}

func TestDefaultIsInTheCacheDir(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/x")
	s, err := Default()
	if err != nil || s.Dir != "/x/amtui/vocal-cut" {
		t.Fatalf("%q, %v", s.Dir, err)
	}
}

func TestFetchClearsWhatWasLeftHalfWritten(t *testing.T) {
	dir := t.TempDir()
	old, live := filepath.Join(dir, modelName+".part1"), filepath.Join(dir, modelName+".part2")
	for _, f := range []string{old, live} {
		if err := os.WriteFile(f, []byte("half"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, long, long); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // only the sweeping is looked at
	_, _ = Source{Dir: dir, ModelURL: "http://127.0.0.1:1", ModelSum: "x"}.Fetch(ctx)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("an abandoned part is still there")
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatal("another download's part is gone")
	}
}
