// Passthrough FUSE view of a Claude Code state dir (~/.claude/jobs or
// ~/.claude/sessions) that hides top-level entries whose recorded cwd is
// outside the given roots.  Contents pass through untouched.
//
// usage: view SRC MOUNTPOINT ROOT...
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// node is a loopback node whose files bypass the page cache, so readers
// always see what Claude Code last wrote to the real file.
type node struct{ fs.LoopbackNode }

func (n *node) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	fh, fl, errno := n.LoopbackNode.Open(ctx, flags)
	return fh, fl | fuse.FOPEN_DIRECT_IO, errno
}

func (n *node) Create(ctx context.Context, name string, flags, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	in, fh, fl, errno := n.LoopbackNode.Create(ctx, name, flags, mode, out)
	return in, fh, fl | fuse.FOPEN_DIRECT_IO, errno
}

// root filters its own listing; everything below it is plain loopback.
type root struct {
	node
	src   string
	roots []string
}

type dirHandle interface {
	fs.FileReaddirenter
	fs.FileReleasedirer
	fs.FileSeekdirer
	fs.FileFsyncdirer
}

type filteredDir struct {
	dirHandle
	keep func(string) bool
}

func (d *filteredDir) Readdirent(ctx context.Context) (*fuse.DirEntry, syscall.Errno) {
	for {
		de, errno := d.dirHandle.Readdirent(ctx)
		if de == nil || errno != 0 || d.keep(de.Name) {
			return de, errno
		}
	}
}

func (r *root) OpendirHandle(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	fh, fl, errno := r.node.OpendirHandle(ctx, flags)
	if errno != 0 {
		return fh, fl, errno
	}
	return &filteredDir{dirHandle: fh.(dirHandle), keep: r.visible}, fl, 0
}

// record is jobs/<id>/state.json, or sessions/<pid>.json for
// <pid>.json and <pid>.<hash>.key.
func (r *root) record(name string) string {
	p := filepath.Join(r.src, name)
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return filepath.Join(p, "state.json")
	}
	pid, _, _ := strings.Cut(name, ".")
	return filepath.Join(r.src, pid+".json")
}

func (r *root) visible(name string) bool {
	if name == "." || name == ".." {
		return true
	}
	b, err := os.ReadFile(r.record(name))
	if err != nil {
		return true // no record yet (being created): show it
	}
	var rec struct {
		Cwd string `json:"cwd"`
	}
	if json.Unmarshal(b, &rec) != nil || rec.Cwd == "" {
		return true // not a session record (e.g. pins.json is a list)
	}
	for _, p := range r.roots {
		if rec.Cwd == p || strings.HasPrefix(rec.Cwd, p+"/") {
			return true
		}
	}
	return false
}

func main() {
	if len(os.Args) < 4 {
		log.Fatal("usage: view SRC MOUNTPOINT ROOT...")
	}
	src, err := filepath.EvalSymlinks(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var st syscall.Stat_t
	if err := syscall.Stat(src, &st); err != nil {
		log.Fatal(err)
	}
	var roots []string
	for _, p := range os.Args[3:] {
		roots = append(roots, strings.TrimRight(p, "/"))
	}

	data := &fs.LoopbackRoot{
		Path: src,
		Dev:  uint64(st.Dev),
		NewNode: func(rd *fs.LoopbackRoot, _ *fs.Inode, _ string, _ *syscall.Stat_t) fs.InodeEmbedder {
			return &node{fs.LoopbackNode{RootData: rd}}
		},
	}
	r := &root{node: node{fs.LoopbackNode{RootData: data}}, src: src, roots: roots}
	data.RootNode = r

	zero := time.Duration(0)
	server, err := fs.Mount(os.Args[2], r, &fs.Options{
		EntryTimeout:    &zero,
		AttrTimeout:     &zero,
		NegativeTimeout: &zero,
		// No splice: the files are small, and each splice pipe counts against
		// the per-user pipe budget (fs.pipe-user-pages-soft).  Past it, every
		// read logs "trySplice: ... operation not permitted" over the TUI.
		MountOptions: fuse.MountOptions{FsName: "claude-agents-scoped", Name: "claude-agents-scoped", DisableSplice: true},
	})
	if err != nil {
		log.Fatal(err)
	}
	server.Wait()
}
