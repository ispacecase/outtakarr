package adapter

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// Books with no program running beside them: a Calibre library, which keeps its own list, and a plain folder, where
// the books say who they are themselves. Both are only ever read.

func init() {
	reg(Kind{ID: "calibre", Name: "Calibre", Family: "player", Shelf: "books", Fields: []string{"folder", "web"}, Hint: "The folder your Calibre library is in, the one with metadata.db. If you read in Calibre-Web, add its app.db too, and who has read what is known as well. Calibre itself is never changed: a book removed here stays on Calibre's list, without its file, until you remove it there.", New: func(c Conn) Adapter { return &calibre{c} }})
	reg(Kind{ID: "books", Name: "A folder of books", Family: "player", Shelf: "books", Fields: []string{"folder"}, Hint: "Any folder with books, audiobooks or comics in it. They are asked who they are. Nobody keeps track of what has been read here, so that stays unknown.", New: func(c Conn) Adapter { return &folder{c} }})
}

var (
	errFolder = errors.New("that folder cannot be read from here")
	errNone   = errors.New("there are no books, audiobooks or comics in that folder")
)

// ---- Calibre

type calibre struct{ c Conn }

func readDB(p string) (*sql.DB, error) {
	if s, err := os.Stat(p); err != nil || !s.Mode().IsRegular() {
		return nil, fmt.Errorf("there is no %s there that can be read", filepath.Base(p))
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout(8000)&_pragma=query_only(1)"}
	return sql.Open("sqlite", u.String())
}

func (k *calibre) root() string { return filepath.Clean(k.c.Options["folder"]) }

func (k *calibre) Probe(ctx context.Context) (Probe, error) {
	db, err := readDB(filepath.Join(k.root(), "metadata.db"))
	if err != nil {
		return Probe{}, err
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, "select count(*) from books").Scan(&n); err != nil {
		return Probe{}, errors.New("this does not look like a Calibre library")
	}
	var v int
	db.QueryRowContext(ctx, "pragma user_version").Scan(&v)
	p := Probe{Product: "Calibre", Version: "library " + strconv.Itoa(v), Sample: []string{k.root()}, Can: map[string]string{"read": "yes", "reading history": "add Calibre-Web's app.db, if you use it"}}
	if k.c.Options["web"] != "" {
		us, _, err := k.web(ctx)
		if err != nil {
			return p, err
		}
		p.Can["reading history"] = "yes"
		p.Notes = append(p.Notes, fmt.Sprintf("Calibre-Web knows %d readers.", len(us)))
	}
	return p, nil
}

// web reads who has read what from Calibre-Web, by the number of the book in Calibre.
func (k *calibre) web(ctx context.Context) (us []model.User, by map[string]map[string]model.Watch, err error) {
	p := k.c.Options["web"]
	if p == "" {
		return nil, nil, nil
	}
	if filepath.Base(p) != "app.db" {
		return nil, nil, errors.New("Calibre-Web's own file is called app.db")
	}
	db, err := readDB(p)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	odd := errors.New("this does not look like Calibre-Web's app.db")
	rs, err := db.QueryContext(ctx, "select id, name from user where role & 32 = 0") // 32 is the guest who has not signed in
	if err != nil {
		return nil, nil, odd
	}
	defer rs.Close()
	for rs.Next() {
		var id int
		var name string
		if err := rs.Scan(&id, &name); err != nil {
			return nil, nil, err
		}
		us = append(us, model.User{Conn: k.c.ID, ID: strconv.Itoa(id), Name: name})
	}
	if err := rs.Err(); err != nil {
		return nil, nil, err
	}
	ws, err := db.QueryContext(ctx, "select book_id, user_id, read_status, coalesce(last_modified, '') from book_read_link")
	if err != nil {
		return nil, nil, odd
	}
	defer ws.Close()
	by = map[string]map[string]model.Watch{}
	for ws.Next() {
		var b, u, st int
		var at string
		if err := ws.Scan(&b, &u, &st, &at); err != nil {
			return nil, nil, err
		}
		w := model.Watch{Played: model.P(st == 1), Last: iso(at)}
		if st == 1 {
			w.Percent = model.P(100.0)
		} else if st == 0 {
			w.Percent, w.Last = model.P(0.0), nil
		} // 2 is somewhere in the middle, and it does not say where
		id := strconv.Itoa(b)
		if by[id] == nil {
			by[id] = map[string]model.Watch{}
		}
		by[id][strconv.Itoa(u)] = w
	}
	return us, by, ws.Err()
}

func (k *calibre) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	s := &model.Snapshot{Sections: []model.Section{{ID: "1", Name: k.c.Name, Paths: []string{k.root()}}}}
	us, read, err := k.web(ctx)
	if err != nil {
		return nil, err
	}
	s.Users = us
	db, err := readDB(filepath.Join(k.root(), "metadata.db"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var lib string
	if db.QueryRowContext(ctx, "select uuid from library_id limit 1").Scan(&lib) == nil && lib != "" {
		s.Machine = "calibre|" + lib + "|" + k.c.Options["web"]
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true}) // everything from one moment
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var order []string
	by, dirs := map[string]*model.Item{}, map[string]string{}
	rows := func(q string, f func(id, a, b, c string, n int64) error) error {
		rs, err := tx.QueryContext(ctx, q)
		if err != nil {
			return errors.New("this Calibre library is kept in a way that is not known here")
		}
		defer rs.Close()
		for rs.Next() {
			var id, a, b, c string
			var n int64
			if err := rs.Scan(&id, &a, &b, &c, &n); err != nil {
				return err
			}
			if err := f(id, a, b, c, n); err != nil {
				return err
			}
		}
		return rs.Err()
	}
	tie := func(kind string) func(id, a, b, c string, n int64) error {
		return func(id, a, _, _ string, _ int64) error {
			if it := by[id]; it != nil {
				if kind == "genre" {
					a = strings.Join(subjects(a), "\x00")
					if a == "" {
						return nil
					}
				}
				it.Ties = model.Tie(it.Ties, kind, strings.Split(a, "\x00")...)
			}
			return nil
		}
	}
	for _, x := range []struct {
		q string
		f func(id, a, b, c string, n int64) error
	}{
		{"select cast(id as text), title, path, coalesce(pubdate,'')||'|'||coalesce(timestamp,''), 0 from books order by id", func(id, title, dir, when string, _ int64) error {
			pub, added, _ := strings.Cut(when, "|")
			it := &model.Item{Conn: k.c.ID, ID: id, Kind: model.Book, Name: title, Section: "1", AddedAt: iso(strings.SplitN(added, "+", 2)[0]), IDs: map[string]string{}}
			if y := firstYear(pub); y > 101 { // Calibre writes the year 101 when it does not know
				it.Year = y
			}
			if us != nil {
				it.Watch = map[string]model.Watch{}
				for _, u := range us { // nobody ticked it, so they have not
					w, ok := read[id][u.ID]
					if !ok {
						w = model.Watch{Played: model.P(false), Percent: model.P(0.0)}
					}
					it.Watch[u.ID] = w
				}
			}
			by[id], dirs[id], order = it, dir, append(order, id)
			return nil
		}},
		{"select cast(book as text), name, format, '', coalesce(uncompressed_size,0) from data order by book, format", func(id, name, format, _ string, n int64) error {
			it := by[id]
			if it == nil {
				return nil
			}
			f := strings.ToLower(format)
			p := filepath.Join(k.root(), filepath.FromSlash(dirs[id]), name+"."+f)
			if !strings.HasPrefix(p, k.root()+string(filepath.Separator)) {
				return errors.New("this library names a file outside its own folder")
			}
			if drawn[f] {
				it.Form = model.Comic
			} else if sung[f] {
				it.Form = model.Audiobook
			}
			it.Paths, it.Sizes = append(it.Paths, p), append(it.Sizes, n)
			return nil
		}},
		{"select cast(l.book as text), a.name, '', '', 0 from books_authors_link l join authors a on a.id = l.author order by l.id", tie("by")},
		{"select cast(l.book as text), t.name, '', '', 0 from books_tags_link l join tags t on t.id = l.tag order by l.id", tie("genre")},
		{"select cast(l.book as text), s.name, '', '', 0 from books_series_link l join series s on s.id = l.series", tie("set")},
		{"select cast(book as text), coalesce(text,''), '', '', 0 from comments", func(id, a, _, _ string, _ int64) error {
			if it := by[id]; it != nil {
				it.Gist = model.Gist(plain(a))
			}
			return nil
		}},
	} {
		if err := rows(x.q, x.f); err != nil {
			return nil, err
		}
	}
	for _, id := range order {
		if it := by[id]; len(it.Paths) > 0 {
			for i, a := range it.Ties { // Calibre keeps "Verne| Jules" for a comma in a name
				it.Ties[i] = strings.ReplaceAll(a, "|", ",")
			}
			it.Motifs = motif.Of(it.Name, it.Gist, tied(it.Ties, "genre")...)
			s.Items = append(s.Items, *it)
		}
	}
	return s, nil
}

func tied(ts []string, kind string) (out []string) {
	for _, t := range ts {
		if x, ok := strings.CutPrefix(t, kind+":"); ok {
			out = append(out, x)
		}
	}
	return
}

func (k *calibre) Streams(context.Context) ([]model.Stream, error) { return nil, nil }
func (k *calibre) Refresh(context.Context, []string) error         { return nil }
func (k *calibre) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	s, err := k.Fetch(ctx, nil)
	if err != nil {
		return nil, err
	}
	return only(s.Items, ids), nil
}

func (k *calibre) Art(ctx context.Context, id string) ([]byte, error) {
	db, err := readDB(filepath.Join(k.root(), "metadata.db"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var dir string
	if err := db.QueryRowContext(ctx, "select path from books where cast(id as text) = ? and has_cover", id).Scan(&dir); err != nil {
		return nil, status{code: 404}
	}
	return inside(k.root(), filepath.Join(filepath.FromSlash(dir), "cover.jpg"), 20<<20)
}

// inside reads a small file without ever leaving the folder, not even by a link.
func inside(root, name string, most int64) ([]byte, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, errFolder
	}
	defer r.Close()
	f, err := r.Open(name)
	if err != nil {
		return nil, status{code: 404}
	}
	defer f.Close()
	if s, err := f.Stat(); err != nil || !s.Mode().IsRegular() || s.Size() > most {
		return nil, status{code: 404}
	}
	return io.ReadAll(io.LimitReader(f, most))
}

// ---- a folder

type folder struct{ c Conn }

var (
	drawn   = map[string]bool{"cbz": true, "cbr": true, "cb7": true, "cbt": true}
	sung    = map[string]bool{"mp3": true, "m4b": true, "m4a": true, "flac": true, "opus": true, "ogg": true, "aac": true, "aax": true}
	printed = map[string]bool{"epub": true, "pdf": true, "mobi": true, "azw": true, "azw3": true, "kepub": true, "fb2": true, "djvu": true, "txt": true, "rtf": true, "docx": true, "lit": true}
	disc    = regexp.MustCompile(`(?i)^(cd|dis[ck]|part|side|volume|vol)[ ._-]*\d+$`)
	bracket = regexp.MustCompile(`\s*[\[(](\d{4})?[^\])]*[\])]`)
	issue   = regexp.MustCompile(`(?i)(?:#|\bno\.? ?|\bv(?:ol(?:ume)?)?\.? ?|\bc(?:h(?:apter)?)?\.? ?|\b)(\d{1,4}(?:\.\d+)?)\b`)
	anyYear = regexp.MustCompile(`[\[(](\d{4})[\])]`)
)

func ext(p string) string { return strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".") }

func (k *folder) root() string { return filepath.Clean(k.c.Options["folder"]) }

type found struct {
	rel  string
	size int64
	mod  time.Time
}

func (k *folder) walk(ctx context.Context, f func(found) error) error {
	if !filepath.IsAbs(k.root()) {
		return errFolder
	}
	r, err := os.OpenRoot(k.root())
	if err != nil {
		return errFolder
	}
	defer r.Close()
	return fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil { // half a list would look as if the rest were gone
			return fmt.Errorf("part of that folder cannot be read: %s", p)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if p != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if e := ext(p); !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") || !drawn[e] && !sung[e] && !printed[e] {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return fmt.Errorf("part of that folder cannot be read: %s", p)
		}
		return f(found{p, i.Size(), i.ModTime()})
	})
}

func (k *folder) Probe(ctx context.Context) (Probe, error) {
	n, enough := 0, errors.New("enough")
	err := k.walk(ctx, func(found) error {
		if n++; n > 2000 {
			return enough
		}
		return nil
	})
	if err != nil && err != enough {
		return Probe{}, err
	}
	if n == 0 {
		return Probe{}, errNone
	}
	return Probe{Product: "This folder", Version: "", Sample: []string{k.root()}, Can: map[string]string{"read": "yes", "reading history": "nobody keeps track of it here"}}, nil
}

// pack gathers files that are one book: the tracks of an audiobook, or the same book in two formats.
func pack(fs []found) (out [][]found) {
	at := map[string]int{}
	m4b := map[string]int{}
	for _, f := range fs {
		if ext(f.rel) == "m4b" {
			m4b[path.Dir(f.rel)]++
		}
	}
	for _, f := range fs {
		key, d := strings.TrimSuffix(f.rel, path.Ext(f.rel)), path.Dir(f.rel)
		if e := ext(f.rel); sung[e] && !(e == "m4b" && (m4b[d] > 1 && strings.Count(d, "/") == 0)) {
			if disc.MatchString(path.Base(d)) {
				d = path.Dir(d)
			}
			if d != "." {
				key = "tracks:" + d
			}
		}
		if i, ok := at[key]; ok {
			out[i] = append(out[i], f)
		} else {
			at[key] = len(out)
			out = append(out, []found{f})
		}
	}
	return
}

func (k *folder) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	s := &model.Snapshot{Sections: []model.Section{{ID: "1", Name: k.c.Name, Paths: []string{k.root()}}}}
	var all []found
	if err := k.walk(ctx, func(f found) error { all = append(all, f); return nil }); err != nil {
		return nil, err
	}
	if len(all) == 0 { // a drive that is not there today looks just like this
		return nil, errNone
	}
	old := map[string]*model.Item{}
	if prev != nil {
		for i := range prev.Items {
			old[prev.Items[i].ID] = &prev.Items[i]
		}
	}
	comics := map[string]int{}
	for _, f := range all {
		if drawn[ext(f.rel)] {
			comics[path.Dir(f.rel)]++
		}
	}
	for _, p := range pack(all) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		it := model.Item{Conn: k.c.ID, ID: p[0].rel, Kind: model.Book, Section: "1", AddedAt: &p[0].mod}
		for _, f := range p {
			it.Paths, it.Sizes = append(it.Paths, filepath.Join(k.root(), filepath.FromSlash(f.rel))), append(it.Sizes, f.size)
		}
		if o := old[it.ID]; o != nil && slices.Equal(o.Paths, it.Paths) && slices.Equal(o.Sizes, it.Sizes) && o.AddedAt != nil && o.AddedAt.Equal(p[0].mod) {
			s.Items = append(s.Items, *o) // it has not changed, so it need not be opened again
			continue
		}
		k.name(&it, p, comics)
		s.Items = append(s.Items, it)
	}
	return s, nil
}

func tidyName(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(bracket.ReplaceAllString(s, ""), "_", " "))
}

// name asks a book who it is, and falls back on the folders around it.
func (k *folder) name(it *model.Item, p []found, comics map[string]int) {
	rel, e := p[0].rel, ext(p[0].rel)
	dir, base := path.Dir(rel), strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	whole := base
	if sung[e] {
		it.Form = model.Audiobook
		if disc.MatchString(path.Base(dir)) {
			dir = path.Dir(dir)
		}
		if len(p) > 1 && dir != "." {
			whole, dir = path.Base(dir), path.Dir(dir)
		}
	} else if strings.EqualFold(path.Base(dir), base) || strings.HasPrefix(base, path.Base(dir)) || !drawn[e] && strings.Count(dir, "/") > 0 {
		whole, dir = path.Base(dir), path.Dir(dir)
	}
	if m := anyYear.FindStringSubmatch(whole); m != nil {
		it.Year = firstYear(m[1])
	}
	it.Name = tidyName(whole)
	author := ""
	if dir != "." && !drawn[e] {
		author = tidyName(strings.Split(dir, "/")[0])
	}
	if drawn[e] {
		it.Form = model.Comic
		if d := path.Dir(rel); comics[d] > 1 && d != "." { // several in one folder run on
			it.Name, it.Show, it.ShowID, it.Group = tidyName(base), tidyName(path.Base(d)), "s:"+d, "Issues"
			rest := strings.TrimPrefix(it.Name, it.Show)
			if m := issue.FindStringSubmatch(rest); m != nil {
				if it.UnitKey = strings.TrimLeft(m[1], "0"); it.UnitKey == "" {
					it.UnitKey = "0"
				}
			}
		}
	}
	for _, f := range p {
		m, ok := k.ask(f.rel)
		if !ok {
			continue
		}
		if m.Title != "" {
			it.Name = m.Title
		}
		if it.Show != "" && m.Series != "" {
			it.Show = m.Series
			if m.Number != "" {
				it.UnitKey = m.Number
			}
		} else if m.Series != "" {
			it.Ties = model.Tie(it.Ties, "set", m.Series)
		}
		if m.Year > 0 {
			it.Year = m.Year
		}
		if len(m.By) > 0 {
			author = ""
			it.Ties = model.Tie(it.Ties, "by", m.By...)
		}
		it.Ties = model.Tie(it.Ties, "genre", subjects(m.Genres...)...)
		it.Gist = model.Gist(plain(m.About))
		break
	}
	if author != "" && author != "unsorted" {
		it.Ties = model.Tie(it.Ties, "by", author)
	}
	it.Motifs = motif.Of(it.Name, it.Gist, tied(it.Ties, "genre")...)
}

type card struct {
	Title, Series, Number, About string
	Year                         int
	By, Genres                   []string
}

func (k *folder) zip(rel string) (*zip.Reader, func(), error) {
	r, err := os.OpenRoot(k.root())
	if err != nil {
		return nil, nil, errFolder
	}
	f, err := r.Open(filepath.FromSlash(rel))
	r.Close()
	if err != nil {
		return nil, nil, status{code: 404}
	}
	s, err := f.Stat()
	if err != nil || !s.Mode().IsRegular() {
		f.Close()
		return nil, nil, status{code: 404}
	}
	z, err := zip.NewReader(f, s.Size())
	if err != nil {
		f.Close()
		return nil, nil, status{code: 404}
	}
	return z, func() { f.Close() }, nil
}

func unzip(z *zip.Reader, name string, most int64) []byte {
	for _, x := range z.File {
		if x.Name == name {
			if x.UncompressedSize64 > uint64(most) {
				return nil
			}
			f, err := x.Open()
			if err != nil {
				return nil
			}
			defer f.Close()
			b, err := io.ReadAll(io.LimitReader(f, most+1))
			if err != nil || int64(len(b)) > most {
				return nil
			}
			return b
		}
	}
	return nil
}

type opf struct {
	Titles   []string `xml:"metadata>title"`
	Creators []struct {
		Role string `xml:"role,attr"`
		Name string `xml:",chardata"`
	} `xml:"metadata>creator"`
	Dates    []string `xml:"metadata>date"`
	About    []string `xml:"metadata>description"`
	Subjects []string `xml:"metadata>subject"`
	Meta     []struct {
		Name    string `xml:"name,attr"`
		Content string `xml:"content,attr"`
	} `xml:"metadata>meta"`
	Items []struct {
		ID    string `xml:"id,attr"`
		Href  string `xml:"href,attr"`
		Type  string `xml:"media-type,attr"`
		Props string `xml:"properties,attr"`
	} `xml:"manifest>item"`
}

func bookOf(z *zip.Reader) (o opf, dir string, ok bool) {
	var box struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(unzip(z, "META-INF/container.xml", 1<<20), &box) != nil || len(box.Roots) == 0 {
		return
	}
	p := box.Roots[0].Path
	return o, path.Dir(p), xml.Unmarshal(unzip(z, p, 4<<20), &o) == nil
}

func (k *folder) ask(rel string) (c card, ok bool) {
	e := ext(rel)
	if e != "epub" && e != "kepub" && e != "cbz" {
		return
	}
	z, shut, err := k.zip(rel)
	if err != nil {
		return
	}
	defer shut()
	if e == "cbz" {
		var x struct {
			Title, Series, Number, Summary, Writer, Genre string
			Year                                          int
		}
		if b := unzip(z, "ComicInfo.xml", 1<<20); b == nil || xml.Unmarshal(b, &x) != nil {
			return
		}
		split := func(s string) (out []string) {
			for _, p := range strings.Split(s, ",") {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
			return
		}
		return card{Title: x.Title, Series: x.Series, Number: x.Number, About: x.Summary, Year: firstYear(strconv.Itoa(x.Year)), By: split(x.Writer), Genres: split(x.Genre)}, true
	}
	o, _, ok := bookOf(z)
	if !ok {
		return c, false
	}
	if len(o.Titles) > 0 {
		c.Title = strings.Join(strings.Fields(o.Titles[0]), " ")
	}
	for _, x := range o.Creators {
		if x.Role == "" || x.Role == "aut" {
			c.By = append(c.By, strings.Join(strings.Fields(x.Name), " "))
		}
	}
	if len(o.About) > 0 {
		c.About = o.About[0]
	}
	c.Genres = o.Subjects
	for _, m := range o.Meta {
		if m.Name == "calibre:series" {
			c.Series = m.Content
		}
	}
	return c, true // its date is often when the file was made, not when the book was written, so it is not used
}

func (k *folder) Streams(context.Context) ([]model.Stream, error) { return nil, nil }
func (k *folder) Refresh(context.Context, []string) error         { return nil }
func (k *folder) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	s, err := k.Fetch(ctx, nil)
	if err != nil {
		return nil, err
	}
	return only(s.Items, ids), nil
}

func (k *folder) Art(ctx context.Context, id string) ([]byte, error) {
	none := status{code: 404}
	id, series := strings.CutPrefix(id, "s:")
	id = path.Clean("/" + id)[1:]
	d := path.Dir(id)
	if series {
		d = id
	}
	for _, x := range []string{d, path.Dir(d)} {
		for _, n := range []string{"cover.jpg", "folder.jpg", "cover.png", "poster.jpg", "Cover.jpg", "Folder.jpg"} {
			if b, err := inside(k.root(), filepath.FromSlash(path.Join(x, n)), 20<<20); err == nil {
				return b, nil
			}
		}
		if !disc.MatchString(path.Base(d)) {
			break
		}
	}
	if series { // the first in the folder stands for all
		r, err := os.OpenRoot(k.root())
		if err != nil {
			return nil, errFolder
		}
		es, _ := fs.ReadDir(r.FS(), id)
		r.Close()
		first := ""
		for _, e := range es {
			if ext(e.Name()) == "cbz" {
				first = path.Join(id, e.Name())
				break
			}
		}
		if id = first; id == "" {
			return nil, none
		}
	}
	e := ext(id)
	if e != "cbz" && e != "epub" && e != "kepub" {
		return nil, none
	}
	z, shut, err := k.zip(id)
	if err != nil {
		return nil, err
	}
	defer shut()
	pic := func(n string) bool { return slices.Contains([]string{"jpg", "jpeg", "png", "gif"}, ext(n)) }
	if e == "cbz" {
		first := ""
		for _, x := range z.File {
			if pic(x.Name) && !strings.Contains(x.Name, "__MACOSX") && (first == "" || x.Name < first) {
				first = x.Name
			}
		}
		if b := unzip(z, first, 24<<20); b != nil {
			return b, nil
		}
		return nil, none
	}
	o, dir, _ := bookOf(z)
	want := ""
	for _, m := range o.Meta {
		if m.Name == "cover" {
			want = m.Content
		}
	}
	tried := map[string]bool{} // a book can come from anywhere, and may name a thousand covers
	for _, i := range o.Items {
		if len(tried) >= 3 || tried[i.Href] {
			continue
		}
		if strings.HasPrefix(i.Type, "image/") && (i.ID == want || strings.Contains(i.Props, "cover-image")) {
			tried[i.Href] = true
			if b := unzip(z, path.Join(dir, i.Href), 24<<20); b != nil {
				return b, nil
			}
		}
	}
	return nil, none
}

// subjects turns a library catalogue's headings into the few words a reader would say: "Whaling -- Fiction" is
// whaling, and people who do not exist are left out.
func subjects(ss ...string) (out []string) {
	for _, s := range ss {
		if strings.Contains(strings.ToLower(s), "(fictitious") || strings.EqualFold(s, "victor") {
			continue
		}
		s, _, _ = strings.Cut(s, " -- ")
		if s = strings.TrimSpace(s); s != "" && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, s) }) {
			out = append(out, s)
		}
	}
	return out[:min(len(out), 6)]
}
