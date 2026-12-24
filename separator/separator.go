// Package separator fetches what the AI vocal cut runs on: the Open-Unmix
// vocals model and the onnxruntime-web files that run it, both MIT licensed
// (see THIRD_PARTY_NOTICES.md). They are kept in the cache directory, and
// nothing is used that does not match its checksum.
package separator

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"
)

const (
	// ModelURL is an asset of an amtui release of its own, so that new versions
	// of amtui do not have to publish the model again.
	ModelURL = "https://github.com/YU08142010/applemusic-tui/releases/download/models-umxhq-1/umxhq-vocals.onnx"
	ortURL   = "https://registry.npmjs.org/onnxruntime-web/-/onnxruntime-web-1.31.1.tgz"

	modelName = "umxhq-vocals.onnx"
	// onnxruntime's own names: its script looks for the .mjs beside it
	jsName   = "ort.wasm.min.js"
	mjsName  = "ort-wasm-simd-threaded.mjs"
	wasmName = "ort-wasm-simd-threaded.wasm"

	modelSum = "8fb0685dbdbbc4a9345641c1d5e5ec6b1ae2293fce63a5a390d19072508e1652"
	jsSum    = "b8a78c408c40da65fdc8ba0846f7b2948e92a4c6d6b23cc8e4165e428ad95443"
	mjsSum   = "30ed0b5cd1182ede931fea448afb567d4dc705ec957af09f108a2be5f770dac3"
	wasmSum  = "4b884c203b0fa48d057be3332c65513ff85aa3c5bddd6946acc0fab7ecda001d"

	maxFile = 100 << 20 // more than any of them, or the archive, is
)

// Files are the fetched files. The .mjs lies beside OrtJS.
type Files struct{ Model, OrtJS, OrtWasm string }

// Source is where the files come from, what they must be and where they go.
type Source struct {
	Dir, ModelURL, OrtURL            string
	ModelSum, JSSum, MJSSum, WasmSum string
}

// Default is the published files, in the user's cache directory.
func Default() (Source, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Source{}, err
	}
	return Source{
		Dir: filepath.Join(cache, "amtui", "vocal-cut"), ModelURL: ModelURL, OrtURL: ortURL,
		ModelSum: modelSum, JSSum: jsSum, MJSSum: mjsSum, WasmSum: wasmSum,
	}, nil
}

// Fetch returns the files, downloading the ones that are not there or not
// right.
func (s Source) Fetch(ctx context.Context) (Files, error) {
	at := func(name string) string { return filepath.Join(s.Dir, name) }
	f := Files{Model: at(modelName), OrtJS: at(jsName), OrtWasm: at(wasmName)}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return Files{}, err
	}
	sweep(s.Dir)
	if !matches(f.Model, s.ModelSum) {
		err := download(ctx, s.ModelURL, func(r io.Reader) error { return keep(f.Model, s.ModelSum, r) })
		if err != nil {
			return Files{}, fmt.Errorf("%s: %w", modelName, err)
		}
	}
	want := map[string]string{jsName: s.JSSum, mjsName: s.MJSSum, wasmName: s.WasmSum}
	for name, sum := range want {
		if matches(at(name), sum) {
			delete(want, name)
		}
	}
	if len(want) == 0 {
		return f, nil
	}
	err := download(ctx, s.OrtURL, func(r io.Reader) error { return s.unpack(r, want) })
	if err != nil {
		return Files{}, fmt.Errorf("onnxruntime-web: %w", err)
	}
	return f, nil
}

// sweep removes what a download cut short has left. One that is still being
// written, by another amtui, is not old.
func sweep(dir string) {
	parts, _ := filepath.Glob(filepath.Join(dir, "*.part*"))
	for _, p := range parts {
		if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > 10*time.Minute {
			_ = os.Remove(p)
		}
	}
}

// unpack keeps the wanted files of the npm archive. Only their known names are
// ever written.
func (s Source) unpack(r io.Reader, want map[string]string) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	t := tar.NewReader(z)
	for len(want) > 0 {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("files missing from the archive")
		}
		if err != nil {
			return err
		}
		name := path.Base(h.Name)
		sum, ok := want[name]
		if !ok || h.Name != "package/dist/"+name || h.Typeflag != tar.TypeReg {
			continue
		}
		if err := keep(filepath.Join(s.Dir, name), sum, t); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		delete(want, name)
	}
	return nil
}

func download(ctx context.Context, url string, use func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "amtui")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return use(io.LimitReader(resp.Body, maxFile))
}

// keep writes what r holds to file, if it is what sum says, in one step.
func keep(file, sum string, r io.Reader) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".part*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // gone already once renamed
	defer tmp.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, maxFile)); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return errors.New("checksum does not match")
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

func matches(file, sum string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == sum
}
