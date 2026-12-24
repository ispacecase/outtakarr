package fsx

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Local works on this machine's disks, inside the approved roots only.
type Local struct {
	Roots func() []Root
	mu    sync.Mutex // one change at a time
}

func clean(p string) string { return filepath.Clean("/" + p) }

func under(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimRight(dir, "/")+"/")
}

func (l *Local) find(p string) (Root, string, error) {
	if p != clean(p) || strings.ContainsRune(p, 0) {
		return Root{}, "", ErrOutside
	}
	best := -1
	rs := l.Roots()
	for i, r := range rs {
		if p != clean(r.Path) && under(p, clean(r.Path)) && (best < 0 || len(r.Path) > len(rs[best].Path)) {
			best = i
		}
	}
	if best < 0 {
		return Root{}, "", ErrOutside
	}
	rel := strings.TrimPrefix(p, strings.TrimRight(clean(rs[best].Path), "/")+"/")
	return rs[best], rel, nil
}

// change is find plus every rule that must hold before anything is altered.
func (l *Local) change(p string) (Root, string, error) {
	r, rel, err := l.find(p)
	if err != nil {
		return r, rel, err
	}
	return r, rel, l.rules(p)
}

// rules refuses a path with a look-only or protected folder anywhere above it.
func (l *Local) rules(p string) error {
	for _, any := range l.Roots() {
		if any.LookOnly && under(p, clean(any.Path)) {
			return ErrLookOnly
		}
		for _, s := range any.Protected {
			if under(p, clean(any.Path+"/"+s)) {
				return ErrProtected
			}
		}
	}
	return nil
}

func rootIdent(fd int) (string, error) {
	var s unix.Stat_t
	var f unix.Statfs_t
	if err := unix.Fstat(fd, &s); err != nil {
		return "", err
	}
	if err := unix.Fstatfs(fd, &f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x-%x-%d", uint32(f.Fsid.Val[0]), uint32(f.Fsid.Val[1]), s.Ino), nil
}

func openRoot(r Root) (int, error) {
	fd, err := unix.Open(clean(r.Path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("%w (%v)", ErrRoot, err)
	}
	if id, err := rootIdent(fd); err != nil || r.Ident == "" || id != r.Ident { // never approved counts as wrong
		unix.Close(fd)
		return -1, ErrRoot
	}
	return fd, nil
}

// walk opens the folder rel (relative to fd) one component at a time. make creates missing folders.
func walk(fd int, rel string, make bool) (int, error) {
	cur, err := unix.Dup(fd)
	if err != nil {
		return -1, err
	}
	unix.CloseOnExec(cur)
	for _, c := range strings.Split(rel, "/") {
		if c == "" || c == "." {
			continue
		}
		if c == ".." {
			unix.Close(cur)
			return -1, ErrOutside
		}
		next, err := unix.Openat(cur, c, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENOENT) && make {
			if err = unix.Mkdirat(cur, c, 0o775); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(cur, c, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			}
		}
		unix.Close(cur)
		if err != nil {
			if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
				return -1, ErrSymlink
			}
			if errors.Is(err, unix.ENOENT) {
				return -1, ErrGone
			}
			return -1, err
		}
		cur = next
	}
	return cur, nil
}

func ident(s *unix.Stat_t) Ident {
	return Ident{Dev: uint64(s.Dev), Ino: s.Ino, Size: s.Size, Mtime: s.Mtim.Nano()}
}

func statAt(fd int, name string) (unix.Stat_t, error) {
	var s unix.Stat_t
	err := unix.Fstatat(fd, name, &s, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		err = ErrGone
	}
	return s, err
}

// check confirms name in fd is still the wanted regular file.
func check(fd int, name string, want Ident) (unix.Stat_t, error) {
	s, err := statAt(fd, name)
	if err != nil {
		return s, err
	}
	if s.Mode&unix.S_IFMT == unix.S_IFLNK {
		return s, ErrSymlink
	}
	if s.Mode&unix.S_IFMT != unix.S_IFREG || ident(&s) != want {
		return s, ErrChanged
	}
	return s, nil
}

func entry(root string, path string, s *unix.Stat_t, p *unix.Stat_t) Entry {
	return Entry{Path: path, Root: root, ID: ident(s), Nlink: uint64(s.Nlink), Alloc: s.Blocks * 512, PDev: uint64(p.Dev), PIno: p.Ino, Link: s.Mode&unix.S_IFMT == unix.S_IFLNK}
}

// fixed asks the system whether this user may take names out of a folder. A cleanup starts by letting go of the
// download, so finding this out only when the file will not move would be too late.
func fixed(dir int) bool {
	return unix.Faccessat(dir, ".", unix.W_OK|unix.X_OK, unix.AT_EACCESS) != nil
}

// fixedRoot: every removal passes through the recycle bin at the top of the chosen folder.
func fixedRoot(root int) bool {
	if b, err := unix.Openat(root, BinDir, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0); err == nil {
		defer unix.Close(b)
		return fixed(b)
	}
	return fixed(root)
}

// sticky folders, like /tmp, only let the owner of a file or of the folder take it out.
func sticky(s, dir *unix.Stat_t) bool {
	me := uint32(os.Geteuid())
	return dir.Mode&unix.S_ISVTX != 0 && me != 0 && s.Uid != me && dir.Uid != me
}

type mount struct{ point, fstype, source string }

func mounts() []mount {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []mount
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	un := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for sc.Scan() {
		a, z, ok := strings.Cut(sc.Text(), " - ")
		f, g := strings.Fields(a), strings.Fields(z)
		if ok && len(f) > 4 && len(g) > 1 {
			out = append(out, mount{un.Replace(f[4]), g[0], un.Replace(g[1])})
		}
	}
	return out
}

// pool names the storage a path lives on, so two folders on one disk are never added together.
func pool(ms []mount, p string, dev uint64) (string, string, bool) {
	best := mount{}
	for _, m := range ms {
		if under(p, m.point) && len(m.point) >= len(best.point) {
			best = m
		}
	}
	id := fmt.Sprintf("dev-%x", dev)
	fuzzy := false
	switch best.fstype {
	case "btrfs":
		id, fuzzy = "btrfs-"+filepath.Base(best.source), true
	case "zfs":
		id, fuzzy = "zfs-"+strings.Split(best.source, "/")[0], true
	case "fuse.mergerfs", "overlay", "nfs", "nfs4", "cifs", "fuse.sshfs", "fuse.rclone":
		fuzzy = true
	}
	return id, best.fstype, fuzzy
}

func (l *Local) Info(ctx context.Context) ([]RootInfo, error) {
	ms := mounts()
	var out []RootInfo
	for _, r := range l.Roots() {
		i := RootInfo{Root: r}
		fd, err := unix.Open(clean(r.Path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			i.Problem = "This folder cannot be opened: " + plain(err)
			out = append(out, i)
			continue
		}
		var f unix.Statfs_t
		var s unix.Stat_t
		unix.Fstatfs(fd, &f)
		unix.Fstat(fd, &s)
		i.Now, _ = rootIdent(fd)
		i.Fixed = fixedRoot(fd)
		unix.Close(fd)
		i.Pool, i.FSType, i.Fuzzy = pool(ms, clean(r.Path), uint64(s.Dev))
		i.Free, i.Total = int64(f.Bavail)*int64(f.Bsize), int64(f.Blocks-f.Bfree+f.Bavail)*int64(f.Bsize)
		i.OK = r.Ident != "" && r.Ident == i.Now
		if r.Ident == "" {
			i.Problem = "You have not approved this folder yet."
		} else if !i.OK {
			i.Problem = "This is not the folder you approved. The disk may not be mounted."
		}
		out = append(out, i)
	}
	return out, nil
}

func plain(err error) string {
	switch {
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		return "permission denied"
	case errors.Is(err, unix.ENOENT):
		return "it does not exist"
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func (l *Local) Scan(ctx context.Context, rootID string) ([]Entry, error) {
	for _, r := range l.Roots() {
		if r.ID != rootID {
			continue
		}
		fd, err := openRoot(r)
		if err != nil {
			return nil, err
		}
		defer unix.Close(fd)
		var out []Entry
		err = scan(ctx, fd, r.ID, strings.TrimRight(clean(r.Path), "/"), fixedRoot(fd), &out)
		return out, err
	}
	return nil, ErrOutside
}

func scan(ctx context.Context, fd int, root, path string, stuck bool, out *[]Entry) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ps unix.Stat_t
	if err := unix.Fstat(fd, &ps); err != nil {
		return err
	}
	d, err := unix.Dup(fd)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(d), path)
	names, err := f.Readdirnames(-1)
	f.Close()
	if err != nil {
		return err
	}
	here := stuck || fixed(fd)
	for _, n := range names {
		if n == BinDir || n == OldBin {
			continue
		}
		s, err := statAt(fd, n)
		if errors.Is(err, ErrGone) {
			continue // vanished while we looked
		}
		if err != nil {
			return err
		}
		switch s.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			c, err := unix.Openat(fd, n, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			if errors.Is(err, unix.EACCES) || errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ELOOP) {
				continue // unreadable; its links will show up as unlocated
			}
			if err != nil {
				return err
			}
			err = scan(ctx, c, root, path+"/"+n, stuck, out)
			unix.Close(c)
			if err != nil {
				return err
			}
		case unix.S_IFREG, unix.S_IFLNK:
			e := entry(root, path+"/"+n, &s, &ps)
			if here || sticky(&s, &ps) {
				e.Stuck = ErrNotOurs.Error()
			}
			*out = append(*out, e)
		}
	}
	return nil
}

func (l *Local) Stat(ctx context.Context, paths []string) ([]Stat, error) {
	out := make([]Stat, len(paths))
	for i, p := range paths {
		out[i].Path = p
		r, rel, err := l.find(p)
		if err != nil {
			out[i].Err = err.Error()
			continue
		}
		err = func() error {
			fd, err := openRoot(r)
			if err != nil {
				return err
			}
			defer unix.Close(fd)
			d, err := walk(fd, filepath.Dir(rel), false)
			if err != nil {
				return err
			}
			defer unix.Close(d)
			var ps unix.Stat_t
			if err := unix.Fstat(d, &ps); err != nil {
				return err
			}
			s, err := statAt(d, filepath.Base(rel))
			if err != nil {
				return err
			}
			out[i].Entry = entry(r.ID, p, &s, &ps)
			if fixedRoot(fd) || fixed(d) || sticky(&s, &ps) {
				out[i].Stuck = ErrNotOurs.Error()
			}
			out[i].Exists = true
			if s.Mode&unix.S_IFMT == unix.S_IFREG {
				if f, err := unix.Openat(d, filepath.Base(rel), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0); err == nil {
					out[i].Shared = shared(f, s.Size)
					unix.Close(f)
				}
			}
			return nil
		}()
		if err != nil && !errors.Is(err, ErrGone) {
			out[i].Err = err.Error()
		}
	}
	return out, nil
}

// shared asks the disk whether any of the file's blocks also belong to another file (reflinks, snapshots).
func shared(fd int, size int64) bool {
	const ext = 256
	type extent struct {
		logical, physical, length uint64
		r64                       [2]uint64
		flags                     uint32
		r                         [3]uint32
	}
	var m struct {
		start, length                  uint64
		flags, mapped, count, reserved uint32
		e                              [ext]extent
	}
	pos := uint64(0)
	for n := 0; n < 4096; n++ {
		m.start, m.length, m.flags, m.mapped, m.count = pos, uint64(size)-pos, 1, 0, ext
		if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), 0xC020660B, uintptr(unsafe.Pointer(&m))); e != 0 || m.mapped == 0 {
			return false
		}
		for i := uint32(0); i < m.mapped; i++ {
			if m.e[i].flags&0x2000 != 0 {
				return true
			}
			pos = m.e[i].logical + m.e[i].length
			if m.e[i].flags&1 != 0 {
				return false
			}
		}
		if pos >= uint64(size) {
			return false
		}
	}
	return false
}

func safeOp(op string) bool {
	if op == "" || len(op) > 120 {
		return false
	}
	for _, c := range op {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// ErrOwner: Linux gives a second name only to files that are one's own, or that one may write to.
var ErrOwner = errors.New("this file belongs to another user on the server, so no second name could be made for it. Run Outtakarr as the user that owns the media, or let its group write to the files")

func link(ofd int, on string, nfd int, nn string) error {
	err := unix.Linkat(ofd, on, nfd, nn, 0)
	if errors.Is(err, unix.EPERM) {
		return ErrOwner
	}
	return err
}

func rename(ofd int, on string, nfd int, nn string) error {
	err := unix.Renameat2(ofd, on, nfd, nn, unix.RENAME_NOREPLACE)
	switch {
	case errors.Is(err, unix.EEXIST):
		return ErrOccupied
	case errors.Is(err, unix.ENOENT):
		return ErrGone
	case errors.Is(err, unix.EXDEV):
		return ErrOtherDisk
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS):
		// Some network disks lack the no-replace rename. A hard link fails if the place is taken, so it is as safe.
		if e := unix.Linkat(ofd, on, nfd, nn, 0); e != nil {
			if errors.Is(e, unix.EEXIST) {
				return ErrOccupied
			}
			return fmt.Errorf("this disk cannot move files safely: %w", e)
		}
		// Take the old name away under a random name first, so what gets removed is certainly the linked file.
		var r [8]byte
		rand.Read(r[:])
		tmp := ".outtakarr-" + hex.EncodeToString(r[:])
		if e := unix.Renameat(ofd, on, ofd, tmp); e != nil {
			return Unsure{e}
		}
		a, e1 := statAt(ofd, tmp)
		b, e2 := statAt(nfd, nn)
		if e1 != nil || e2 != nil || a.Ino != b.Ino || a.Dev != b.Dev {
			unix.Linkat(ofd, tmp, ofd, on, 0) // never overwrites
			if s, e := statAt(ofd, on); e == nil && s.Ino == a.Ino {
				unix.Unlinkat(ofd, tmp, 0)
			}
			unix.Unlinkat(nfd, nn, 0)
			return ErrChanged
		}
		return unix.Unlinkat(ofd, tmp, 0)
	}
	return err
}

// media servers skip a folder with these in it
var marks = []string{".ignore", ".plexignore", ".nomedia"}

// binFor opens (creating if needed) the private folder for one operation inside the root's recycle bin.
func binFor(root int, op string, mk bool) (int, error) {
	if !safeOp(op) {
		return -1, ErrOutside
	}
	if mk {
		if err := unix.Mkdirat(root, BinDir, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
			return -1, err
		}
		if b, err := walk(root, BinDir, false); err == nil {
			for _, n := range marks {
				if f, err := unix.Openat(b, n, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600); err == nil {
					unix.Write(f, []byte("*\n"))
					unix.Close(f)
				}
			}
			unix.Close(b)
		}
	}
	return walk(root, binName(root, op)+"/"+op, mk)
}

// binName says which of the two folders an operation's files are in, or would go in.
func binName(root int, op string) string {
	if d, err := walk(root, OldBin+"/"+op, false); err == nil {
		unix.Close(d)
		return OldBin
	}
	return BinDir
}

type spot struct {
	r    Root
	root int
	dir  int
	name string
}

func (s *spot) close() { unix.Close(s.dir); unix.Close(s.root) }

func (l *Local) spot(p string, mk bool) (*spot, error) {
	r, rel, err := l.change(p)
	if err != nil {
		return nil, err
	}
	if under("/"+rel, "/"+BinDir) || under("/"+rel, "/"+OldBin) {
		return nil, ErrOutside
	}
	root, err := openRoot(r)
	if err != nil {
		return nil, err
	}
	d, err := walk(root, filepath.Dir(rel), mk)
	if err != nil {
		unix.Close(root)
		return nil, err
	}
	return &spot{r, root, d, filepath.Base(rel)}, nil
}

func (l *Local) Discard(ctx context.Context, d Discard) (Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out Outcome
	if strings.HasPrefix(d.Op, workshop) {
		return out, ErrOutside
	}
	s, err := l.spot(d.Path, false)
	if err != nil {
		return out, err
	}
	defer s.close()
	out.BinPath = clean(s.r.Path) + "/" + binName(s.root, d.Op) + "/" + d.Op + "/" + s.name
	st, err := check(s.dir, s.name, d.Want)
	if errors.Is(err, ErrGone) {
		// Perhaps an earlier try did it. The bin tells.
		if b, e := binFor(s.root, d.Op, false); e == nil {
			defer unix.Close(b)
			if _, e := check(b, s.name, d.Want); e == nil {
				out.Already = true
				if d.Permanent {
					return Outcome{Already: true}, unix.Unlinkat(b, s.name, 0)
				}
				return out, nil
			}
		}
	}
	if err != nil {
		return out, err
	}
	if d.Nlink != 0 && uint64(st.Nlink) != d.Nlink {
		return out, ErrChanged
	}
	b, err := binFor(s.root, d.Op, true)
	if err != nil {
		return out, err
	}
	defer unix.Close(b)
	if err := rename(s.dir, s.name, b, s.name); err != nil {
		return out, err
	}
	// Now nobody else can swap it. Look again; if it is not the previewed file, put it straight back.
	if _, err := check(b, s.name, d.Want); err != nil {
		if e := rename(b, s.name, s.dir, s.name); e != nil {
			return out, Unsure{fmt.Errorf("%v, and it could not be put back: %v", err, e)}
		}
		return out, ErrChanged
	}
	if d.Permanent {
		if err := unix.Unlinkat(b, s.name, 0); err != nil {
			return out, Unsure{err}
		}
		out.BinPath = ""
		dropBin(s.root, d.Op)
	}
	unix.Fsync(s.dir)
	return out, nil
}

func dropBin(root int, op string) {
	n := binName(root, op)
	b, err := walk(root, n, false)
	if err != nil {
		return
	}
	defer unix.Close(b)
	unix.Unlinkat(b, op, unix.AT_REMOVEDIR) // only works when empty
	if n != OldBin {
		return
	}
	d, _ := unix.Dup(b)
	f := os.NewFile(uintptr(d), n)
	defer f.Close()
	unix.Seek(d, 0, 0)
	if left, err := f.Readdirnames(-1); err == nil && !slices.ContainsFunc(left, func(x string) bool { return !slices.Contains(marks, x) }) {
		for _, x := range left {
			unix.Unlinkat(b, x, 0)
		}
		unix.Unlinkat(root, n, unix.AT_REMOVEDIR)
	}
}

// inBin splits a recycle bin path into its root, operation and name.
func (l *Local) inBin(p string) (Root, string, string, error) {
	r, rel, err := l.find(p)
	if err != nil {
		return r, "", "", err
	}
	f := strings.Split(rel, "/")
	if len(f) != 3 || f[0] != BinDir && f[0] != OldBin || !safeOp(f[1]) {
		return r, "", "", ErrOutside
	}
	return r, f[1], f[2], nil
}

func (l *Local) Restore(ctx context.Context, m Move) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, op, name, err := l.inBin(m.Bin)
	if err != nil {
		return err
	}
	dest, err := l.spot(m.Dest, true)
	if err != nil {
		return err
	}
	defer dest.close()
	if dest.r.ID != r.ID {
		return ErrOutside
	}
	b, err := binFor(dest.root, op, false)
	if errors.Is(err, ErrGone) {
		b = -1
	} else if err != nil {
		return err
	} else {
		defer unix.Close(b)
	}
	if b < 0 {
		_, err = check(dest.dir, dest.name, m.Want)
		return err
	}
	if _, err := check(b, name, m.Want); err != nil {
		if errors.Is(err, ErrGone) {
			if _, e := check(dest.dir, dest.name, m.Want); e == nil {
				return nil // already back
			}
		}
		return err
	}
	if err := rename(b, name, dest.dir, dest.name); err != nil {
		return err
	}
	// dest.dir has been open since it was checked. Make sure it is still where the owner expects it.
	if again, err := walk(dest.root, relDir(r, m.Dest), false); err == nil {
		var a, z unix.Stat_t
		unix.Fstat(again, &a)
		unix.Fstat(dest.dir, &z)
		unix.Close(again)
		if a.Ino != z.Ino || a.Dev != z.Dev {
			return backToBin(dest.dir, dest.name, b, name)
		}
	} else {
		return backToBin(dest.dir, dest.name, b, name)
	}
	if _, err := check(dest.dir, dest.name, m.Want); err != nil {
		return Unsure{err}
	}
	unix.Fsync(dest.dir)
	dropBin(dest.root, op)
	return nil
}

func relDir(r Root, p string) string {
	return filepath.Dir(strings.TrimPrefix(clean(p), strings.TrimRight(clean(r.Path), "/")+"/"))
}

func backToBin(d int, dn string, b int, bn string) error {
	if err := rename(d, dn, b, bn); err != nil {
		return Unsure{fmt.Errorf("the destination folder was moved during the restore: %w", err)}
	}
	return ErrChanged
}

func (l *Local) Purge(ctx context.Context, m Move) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, op, name, err := l.inBin(m.Bin)
	if err != nil {
		return err
	}
	// rules may have been added since it went into the bin: they hold for the bin and for where it came from
	for _, p := range []string{m.Bin, m.Dest} {
		if err := l.rules(p); p != "" && err != nil {
			return err
		}
	}
	root, err := openRoot(r)
	if err != nil {
		return err
	}
	defer unix.Close(root)
	b, err := binFor(root, op, false)
	if errors.Is(err, ErrGone) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(b)
	if _, err := check(b, name, m.Want); err != nil {
		if errors.Is(err, ErrGone) {
			return nil
		}
		return err
	}
	if err := unix.Unlinkat(b, name, 0); err != nil {
		return err
	}
	dropBin(root, op)
	return nil
}

func (l *Local) Same(ctx context.Context, p Pair) (bool, error) {
	fa, fb, done, err := l.openPair(p)
	if err != nil {
		return false, err
	}
	defer done()
	return sameBytes(ctx, fa, fb)
}

func (l *Local) openPair(p Pair) (*os.File, *os.File, func(), error) {
	var fs []*os.File
	done := func() {
		for _, f := range fs {
			f.Close()
		}
	}
	for i, path := range []string{p.Keep, p.Other} {
		want := []Ident{p.KeepI, p.OthI}[i]
		r, rel, err := l.find(path)
		if err != nil {
			done()
			return nil, nil, nil, err
		}
		root, err := openRoot(r)
		if err != nil {
			done()
			return nil, nil, nil, err
		}
		d, err := walk(root, filepath.Dir(rel), false)
		unix.Close(root)
		if err != nil {
			done()
			return nil, nil, nil, err
		}
		fd, err := unix.Openat(d, filepath.Base(rel), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		unix.Close(d)
		if err != nil {
			done()
			return nil, nil, nil, err
		}
		fs = append(fs, os.NewFile(uintptr(fd), path))
		var s unix.Stat_t
		if unix.Fstat(fd, &s); ident(&s) != want {
			done()
			return nil, nil, nil, ErrChanged
		}
	}
	return fs[0], fs[1], done, nil
}

func sameBytes(ctx context.Context, a, b io.Reader) (bool, error) {
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		n, e1 := io.ReadFull(a, x)
		m, e2 := io.ReadFull(b, y)
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			return false, nil
		}
		if e1 != nil || e2 != nil {
			if (e1 == io.EOF || e1 == io.ErrUnexpectedEOF) && (e2 == io.EOF || e2 == io.ErrUnexpectedEOF) {
				return true, nil
			}
			return false, fmt.Errorf("could not read both files: %v %v", e1, e2)
		}
	}
}

func (l *Local) Join(ctx context.Context, p Pair) (Outcome, error) {
	var out Outcome
	if strings.HasPrefix(p.Op, workshop) {
		return out, ErrOutside
	}
	if p.KeepI.Dev != p.OthI.Dev {
		return out, ErrOtherDisk
	}
	if p.KeepI.Ino == p.OthI.Ino {
		return Outcome{Already: true}, nil
	}
	ok, err := l.Same(ctx, p)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, ErrDiffer
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	k, err := l.spot(p.Keep, false)
	if err != nil {
		return out, err
	}
	defer k.close()
	o, err := l.spot(p.Other, false)
	if err != nil {
		return out, err
	}
	defer o.close()
	if _, err := check(k.dir, k.name, p.KeepI); err != nil {
		return out, err
	}
	if _, err := check(o.dir, o.name, p.OthI); err != nil {
		return out, err
	}
	b, err := binFor(o.root, p.Op, true)
	if err != nil {
		return out, err
	}
	defer unix.Close(b)
	// Build the new link in the bin, then swap the two in one step, so the path is never missing.
	if err := link(k.dir, k.name, b, o.name); err != nil {
		return out, err
	}
	if err := unix.Renameat2(b, o.name, o.dir, o.name, unix.RENAME_EXCHANGE); err != nil {
		unix.Unlinkat(b, o.name, 0)
		return out, fmt.Errorf("this disk cannot swap files safely: %w", err)
	}
	if _, err := check(b, o.name, p.OthI); err != nil { // someone swapped it at the last moment
		if e := unix.Renameat2(b, o.name, o.dir, o.name, unix.RENAME_EXCHANGE); e != nil {
			return out, Unsure{e}
		}
		unix.Unlinkat(b, o.name, 0)
		return out, ErrChanged
	}
	s, err := statAt(o.dir, o.name)
	if err != nil || s.Ino != p.KeepI.Ino {
		return out, Unsure{fmt.Errorf("the new link could not be confirmed")}
	}
	out.BinPath = clean(o.r.Path) + "/" + binName(o.root, p.Op) + "/" + p.Op + "/" + o.name
	return out, nil
}

func (l *Local) Hold(ctx context.Context, d Discard) (Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out Outcome
	if strings.HasPrefix(d.Op, workshop) {
		return out, ErrOutside
	}
	s, err := l.spot(d.Path, false)
	if err != nil {
		return out, err
	}
	defer s.close()
	if _, err := check(s.dir, s.name, d.Want); err != nil {
		return out, err
	}
	b, err := binFor(s.root, d.Op, true)
	if err != nil {
		return out, err
	}
	defer unix.Close(b)
	if err := link(s.dir, s.name, b, s.name); err != nil && !errors.Is(err, unix.EEXIST) {
		return out, err
	}
	if _, err := check(b, s.name, d.Want); err != nil {
		return out, err
	}
	return Outcome{BinPath: clean(s.r.Path) + "/" + binName(s.root, d.Op) + "/" + d.Op + "/" + s.name}, nil
}

func (l *Local) Tidy(ctx context.Context, dirs []string) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	var gone []string
	for _, p := range dirs {
		s, err := l.spot(p, false)
		if err != nil {
			continue
		}
		if unix.Unlinkat(s.dir, s.name, unix.AT_REMOVEDIR) == nil { // refuses anything not empty
			gone = append(gone, p)
		}
		s.close()
	}
	return gone, nil
}
