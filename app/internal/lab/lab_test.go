package lab

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpsertLinkAndList(t *testing.T) {
	r := New(t.TempDir())
	e := &Entry{Slug: "mercury", Title: "单滴汞实验", Summary: "流体同步试验", Tag: "实验 · 未通过", Href: "/experiments/mercury/"}
	if err := r.UpsertLink(e); err != nil {
		t.Fatal(err)
	}
	got := r.List(true)
	if len(got) != 1 || got[0].URL() != "/experiments/mercury/" {
		t.Fatalf("list=%+v", got)
	}
	if _, err := r.SetStatus("mercury", "draft"); err != nil {
		t.Fatal(err)
	}
	if len(r.List(true)) != 0 || len(r.List(false)) != 1 {
		t.Fatal("draft filter broken")
	}
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallZipAndResolve(t *testing.T) {
	r := New(t.TempDir())
	data := makeZip(t, map[string]string{
		"lab.json":    `{"slug":"demo","title":"Demo","summary":"s","type":"experiment"}`,
		"index.html":  "<h1>hi</h1>",
		"assets/a.js": "console.log(1)",
	})
	e, err := r.InstallZip(data)
	if err != nil {
		t.Fatal(err)
	}
	if e.URL() != "/lab/demo/" {
		t.Fatalf("url=%s", e.URL())
	}
	if _, err := r.ResolveFile(e, "assets/a.js"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ResolveFile(e, "../lab.json"); err == nil {
		t.Fatal("traversal must fail")
	}
	// 同 slug 重装原子替换。
	data2 := makeZip(t, map[string]string{
		"lab.json":   `{"slug":"demo","title":"Demo2","summary":"s","type":"experiment"}`,
		"index.html": "<h1>v2</h1>",
	})
	e2, err := r.InstallZip(data2)
	if err != nil || e2.Title != "Demo2" {
		t.Fatalf("reinstall: %v %+v", err, e2)
	}
	if _, err := os.Stat(filepath.Join(e2.Dir, "assets/a.js")); !os.IsNotExist(err) {
		t.Fatal("old files must be replaced")
	}
}

func TestInstallZipRejects(t *testing.T) {
	r := New(t.TempDir())
	cases := map[string]map[string]string{
		"no manifest":   {"index.html": "x"},
		"bad ext":       {"lab.json": `{"slug":"x","title":"X","type":"experiment"}`, "index.html": "x", "evil.exe": "x"},
		"reserved":      {"lab.json": `{"slug":"review","title":"X","type":"experiment"}`, "index.html": "x"},
		"missing entry": {"lab.json": `{"slug":"x","title":"X","type":"experiment"}`, "other.html": "x"},
	}
	for name, files := range cases {
		if _, err := r.InstallZip(makeZip(t, files)); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

func TestMergeDynamicOverridesBuiltin(t *testing.T) {
	out := Merge([]*Entry{{Slug: "zensync", Title: "新版", Type: "link", Href: "/x", Status: "published", Sort: 40}})
	found := 0
	for _, e := range out {
		if e.Slug == "zensync" {
			found++
			if e.Title != "新版" {
				t.Fatal("dynamic must override builtin")
			}
		}
	}
	if found != 1 {
		t.Fatalf("found=%d", found)
	}
}
