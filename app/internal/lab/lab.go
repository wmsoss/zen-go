// Package lab: Lab 动态注册表。
//
// 设计目标：新增 Lab 条目/实验页不再改 Go 代码、不再重建部署。
// 每个条目是一个目录：<root>/<slug>/lab.json（清单）+ 可选静态文件
// （index.html 及 js/css/图片/glb 等）。注册表每次请求时扫描目录，
// 丢目录、改 lab.json、调管理接口都立即生效，无需重启。
//
// 三种条目类型：
//   - experiment：目录内有入口文件，公开路径 /lab/<slug>/ 直接打开实验页
//   - link：只有清单，卡片跳 href（站内路径如 /experiments/mercury/ 或外链）
//   - page：同 link，语义上是介绍页（保留给内置 review/zensync 这类）
package lab

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound   = errors.New("lab: not found")
	ErrValidation = errors.New("lab: validation failed")
	ErrConflict   = errors.New("lab: conflict")
)

// 上传限额：防误传大包与 zip 炸弹。
const (
	MaxZipBytes      = 50 << 20  // zip 本体 50MB
	MaxUnpackedBytes = 200 << 20 // 解压后 200MB
	MaxFiles         = 2000
	MaxManifestBytes = 64 << 10
)

// ReservedSlugs: 与内置路由冲突、禁止动态条目占用的 slug。
var ReservedSlugs = map[string]bool{
	"review": true, "zensync": true, "api": true, "admin": true,
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Entry: 一个 Lab 条目（lab.json 内容）。
type Entry struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Tag     string `json:"tag,omitempty"`    // 卡片角标，如「实验 · 未通过」
	Type    string `json:"type"`             // experiment | link | page
	Href    string `json:"href,omitempty"`   // link/page 的跳转目标
	Entry   string `json:"entry,omitempty"`  // experiment 入口文件，默认 index.html
	Status  string `json:"status,omitempty"` // published | draft，默认 published
	Sort    int    `json:"sort,omitempty"`   // 小的在前；同值按创建时间倒序
	Created string `json:"created,omitempty"`

	// 以下为运行时填充，不进 lab.json。
	Dir     string `json:"-"`
	Builtin bool   `json:"-"`
}

// URL: 卡片点击目标。
func (e *Entry) URL() string {
	if e.Type == "experiment" {
		return "/lab/" + e.Slug + "/"
	}
	return e.Href
}

// Validate: 校验清单字段。
func (e *Entry) Validate() error {
	if len(e.Slug) == 0 || len(e.Slug) > 64 || !slugRe.MatchString(e.Slug) {
		return fmt.Errorf("%w: invalid slug %q", ErrValidation, e.Slug)
	}
	if ReservedSlugs[e.Slug] {
		return fmt.Errorf("%w: slug %q is reserved", ErrValidation, e.Slug)
	}
	e.Title = strings.TrimSpace(e.Title)
	if e.Title == "" || len(e.Title) > 120 {
		return fmt.Errorf("%w: invalid title", ErrValidation)
	}
	if len(e.Summary) > 500 || len(e.Tag) > 60 {
		return fmt.Errorf("%w: summary/tag too long", ErrValidation)
	}
	switch e.Type {
	case "experiment":
		if e.Entry == "" {
			e.Entry = "index.html"
		}
		if err := validateRelPath(e.Entry); err != nil {
			return err
		}
	case "link", "page":
		if !validHref(e.Href) {
			return fmt.Errorf("%w: invalid href %q", ErrValidation, e.Href)
		}
	default:
		return fmt.Errorf("%w: invalid type %q", ErrValidation, e.Type)
	}
	if e.Status == "" {
		e.Status = "published"
	}
	if e.Status != "published" && e.Status != "draft" {
		return fmt.Errorf("%w: invalid status %q", ErrValidation, e.Status)
	}
	return nil
}

func validHref(h string) bool {
	if strings.HasPrefix(h, "/") && !strings.HasPrefix(h, "//") {
		return true
	}
	return strings.HasPrefix(h, "https://") || strings.HasPrefix(h, "http://")
}

// validateRelPath: 只允许干净的相对路径，防目录穿越。
func validateRelPath(p string) error {
	if p == "" || path.IsAbs(p) || strings.Contains(p, "\\") {
		return fmt.Errorf("%w: invalid path %q", ErrValidation, p)
	}
	clean := path.Clean(p)
	if clean != p || clean == "." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("%w: invalid path %q", ErrValidation, p)
	}
	return nil
}

// Registry: 以目录为数据源的注册表。root 不存在时视为空（不报错）。
type Registry struct {
	root string
}

func New(root string) *Registry { return &Registry{root: root} }

func (r *Registry) Root() string { return r.root }

// List: 扫描全部条目。坏清单跳过不拖垮整页；publishedOnly 过滤草稿。
func (r *Registry) List(publishedOnly bool) []*Entry {
	dirs, err := os.ReadDir(r.root)
	if err != nil {
		return nil
	}
	var out []*Entry
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		e, err := r.load(d.Name())
		if err != nil {
			continue
		}
		if publishedOnly && e.Status != "published" {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sort != out[j].Sort {
			return out[i].Sort < out[j].Sort
		}
		return out[i].Created > out[j].Created
	})
	return out
}

// Get: 按 slug 取条目。
func (r *Registry) Get(slug string) (*Entry, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrNotFound
	}
	return r.load(slug)
}

func (r *Registry) load(slug string) (*Entry, error) {
	dir := filepath.Join(r.root, slug)
	raw, err := os.ReadFile(filepath.Join(dir, "lab.json"))
	if err != nil {
		return nil, ErrNotFound
	}
	if len(raw) > MaxManifestBytes {
		return nil, fmt.Errorf("%w: manifest too large", ErrValidation)
	}
	var e Entry
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, fmt.Errorf("%w: bad lab.json: %v", ErrValidation, err)
	}
	if e.Slug == "" {
		e.Slug = slug
	}
	if e.Slug != slug {
		return nil, fmt.Errorf("%w: slug mismatch dir=%s manifest=%s", ErrValidation, slug, e.Slug)
	}
	if err := e.Validate(); err != nil {
		return nil, err
	}
	e.Dir = dir
	return &e, nil
}

// ResolveFile: 把条目内相对路径解析为磁盘路径，防穿越与符号链接逃逸。
func (r *Registry) ResolveFile(e *Entry, rel string) (string, error) {
	if rel == "" {
		rel = e.Entry
	}
	if err := validateRelPath(rel); err != nil {
		return "", ErrNotFound
	}
	full := filepath.Join(e.Dir, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrNotFound
	}
	absDir, _ := filepath.Abs(e.Dir)
	absFull, _ := filepath.Abs(full)
	if absFull != absDir && !strings.HasPrefix(absFull, absDir+string(os.PathSeparator)) {
		return "", ErrNotFound
	}
	return full, nil
}

// UpsertLink: 创建/更新一个 link/page 条目（只写 lab.json）。
// 这是「给已有页面挂 Lab 入口」的最短路径，如单滴汞实验页。
func (r *Registry) UpsertLink(e *Entry) error {
	if e.Type == "" {
		e.Type = "link"
	}
	if err := e.Validate(); err != nil {
		return err
	}
	if e.Created == "" {
		if old, err := r.load(e.Slug); err == nil {
			e.Created = old.Created
		} else {
			e.Created = time.Now().UTC().Format("2006-01-02")
		}
	}
	dir := filepath.Join(r.root, e.Slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeManifest(dir, e)
}

func writeManifest(dir string, e *Entry) error {
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".lab.json.tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "lab.json"))
}

// allowedExt: 实验页静态资产白名单。可执行文件一律不进。
var allowedExt = map[string]bool{
	".html": true, ".htm": true, ".js": true, ".mjs": true, ".css": true,
	".json": true, ".txt": true, ".md": true, ".svg": true, ".png": true,
	".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".ico": true,
	".glb": true, ".gltf": true, ".bin": true, ".wasm": true,
	".woff": true, ".woff2": true, ".ttf": true, ".mp3": true, ".mp4": true,
	".webm": true, ".hdr": true, ".ktx2": true, ".basis": true,
}

// InstallZip: 安装实验包。zip 根目录须有 lab.json；解压到临时目录校验
// 通过后原子替换同 slug 旧目录，失败不影响线上旧版。
func (r *Registry) InstallZip(data []byte) (*Entry, error) {
	if len(data) > MaxZipBytes {
		return nil, fmt.Errorf("%w: zip too large", ErrValidation)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: bad zip", ErrValidation)
	}
	if len(zr.File) > MaxFiles {
		return nil, fmt.Errorf("%w: too many files", ErrValidation)
	}
	if err := os.MkdirAll(r.root, 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(r.root, ".install-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	var total int64
	var manifest *Entry
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		if err := validateRelPath(name); err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlink not allowed: %s", ErrValidation, name)
		}
		if !allowedExt[strings.ToLower(path.Ext(name))] {
			return nil, fmt.Errorf("%w: file type not allowed: %s", ErrValidation, name)
		}
		total += int64(f.UncompressedSize64)
		if total > MaxUnpackedBytes {
			return nil, fmt.Errorf("%w: unpacked too large", ErrValidation)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(tmp, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			rc.Close()
			return nil, err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, MaxUnpackedBytes))
		rc.Close()
		out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if name == "lab.json" {
			raw, err := os.ReadFile(dst)
			if err != nil {
				return nil, err
			}
			var e Entry
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil, fmt.Errorf("%w: bad lab.json", ErrValidation)
			}
			manifest = &e
		}
	}
	if manifest == nil {
		return nil, fmt.Errorf("%w: zip root must contain lab.json", ErrValidation)
	}
	if manifest.Type == "" {
		manifest.Type = "experiment"
	}
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	if manifest.Type == "experiment" {
		if _, err := os.Stat(filepath.Join(tmp, filepath.FromSlash(manifest.Entry))); err != nil {
			return nil, fmt.Errorf("%w: entry file %q missing in zip", ErrValidation, manifest.Entry)
		}
	}
	if manifest.Created == "" {
		manifest.Created = time.Now().UTC().Format("2006-01-02")
	}
	if err := writeManifest(tmp, manifest); err != nil {
		return nil, err
	}
	// 原子替换：旧目录先改名备份，新目录就位后删备份。
	dst := filepath.Join(r.root, manifest.Slug)
	backup := filepath.Join(r.root, ".backup-"+manifest.Slug)
	_ = os.RemoveAll(backup)
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, backup); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(backup, dst) // 回滚
		return nil, err
	}
	_ = os.RemoveAll(backup)
	manifest.Dir = dst
	return manifest, nil
}

// SetStatus: 上架/下架（改 lab.json 的 status，不删文件）。
func (r *Registry) SetStatus(slug, status string) (*Entry, error) {
	e, err := r.load(slug)
	if err != nil {
		return nil, err
	}
	e.Status = status
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if err := writeManifest(e.Dir, e); err != nil {
		return nil, err
	}
	return e, nil
}

// Delete: 删除条目目录。调用方须已鉴权；这是真删除，无回收站。
func (r *Registry) Delete(slug string) error {
	if !slugRe.MatchString(slug) {
		return ErrNotFound
	}
	dir := filepath.Join(r.root, slug)
	if _, err := os.Stat(filepath.Join(dir, "lab.json")); err != nil {
		return ErrNotFound
	}
	return os.RemoveAll(dir)
}

// Builtins: 内置条目（介绍页在 Go 模板里）。动态条目同 slug 时覆盖内置，
// 这样以后把 review/zensync 迁出代码也只需丢一个目录。
func Builtins() []*Entry {
	return []*Entry{
		{Slug: "samples", Title: "图文生成样本", Summary: "AI 图文生成器跑出的真实样本，每周更新，成本和效果都摊开写。", Tag: "已上线 · 博客里看", Type: "page", Href: "", Status: "published", Sort: 10, Builtin: true},
		{Slug: "usage", Title: "用量与账单", Summary: "token 用量、剩余百分比、云空间占用，一页看清。", Tag: "自用中", Type: "page", Href: "", Status: "published", Sort: 20, Builtin: true},
		{Slug: "review", Title: "文章过审系统", Summary: "多平台 AI 检测矩阵加改写引擎，文章过审再发布。", Tag: "建设中 · 看介绍", Type: "page", Href: "/lab/review", Status: "published", Sort: 30, Builtin: true},
		{Slug: "zensync", Title: "zensync", Summary: "四个 agent 共用一套规则与 skill，一条命令同步。", Tag: "自用中 · 看介绍", Type: "page", Href: "/lab/zensync", Status: "published", Sort: 40, Builtin: true},
	}
}

// Merge: 内置 + 动态合并，动态同 slug 覆盖内置，统一排序。
func Merge(dynamic []*Entry) []*Entry {
	bySlug := map[string]*Entry{}
	for _, e := range Builtins() {
		bySlug[e.Slug] = e
	}
	for _, e := range dynamic {
		bySlug[e.Slug] = e
	}
	out := make([]*Entry, 0, len(bySlug))
	for _, e := range bySlug {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sort != out[j].Sort {
			return out[i].Sort < out[j].Sort
		}
		return out[i].Created > out[j].Created
	})
	return out
}
