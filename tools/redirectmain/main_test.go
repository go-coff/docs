package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// listed is versions.json as pagespublish writes it while main/ exists.
const listed = `[
  {
    "version": "0.7",
    "title": "0.7",
    "aliases": [
      "latest"
    ]
  },
  {
    "version": "main",
    "title": "main",
    "aliases": [],
    "properties": {
      "development": true
    }
  }
]
`

// published is a gh-pages checkout that has its version list.
func published(t *testing.T) string {
	t.Helper()
	pages := t.TempDir()
	write(t, pages, "versions.json", listed)
	return pages
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// First in the file: without the walk's error check, the tests below would
// panic on an absent directory before this one could fail by its assertion.
func TestUnreadableMain(t *testing.T) {
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	write(t, pages, "main/index.html", "old")
	locked := filepath.Join(pages, "main", "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	lock(t, locked, 0)
	if err := run([]string{"0.7", site, pages}, io.Discard); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v, want permission", err)
	}
	if got := read(t, pages, "main/index.html"); got != "old" {
		t.Errorf("main/index.html = %q", got)
	}
}

func TestRedirects(t *testing.T) {
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	write(t, site, "components/peln/index.html", "new")
	write(t, site, "404.html", "new")
	write(t, pages, "main/index.html", "old")
	write(t, pages, "main/gone/index.html", "old")
	write(t, pages, "main/sitemap.xml", "old")

	// Twice: a later deploy finds the redirect pages and must keep them.
	for range 2 {
		if err := run([]string{"0.7", site, pages}, io.Discard); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{
			"main/index.html":                 `href="../0.7/"`,
			"main/components/peln/index.html": `href="../../../0.7/components/peln/"`,
			"main/404.html":                   `href="../0.7/404.html"`,
			"main/gone/index.html":            `href="../../0.7/"`,
		} {
			got := read(t, pages, name)
			if !strings.Contains(got, want) || !strings.Contains(got, "location.hash") {
				t.Errorf("%s: want %s in\n%s", name, want, got)
			}
		}
		if _, err := os.Stat(filepath.Join(pages, "main", "sitemap.xml")); err == nil {
			t.Error("the old build's sitemap is still served under main/")
		}
	}
}

func TestNoMainYet(t *testing.T) {
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	if err := run([]string{"0.7", site, pages}, io.Discard); err != nil {
		t.Fatal(err)
	}
	read(t, pages, "main/index.html")
}

func TestMainIsLeftAlone(t *testing.T) {
	pages := t.TempDir()
	write(t, pages, "main/index.html", "old")
	if err := run([]string{"main", t.TempDir(), pages}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := read(t, pages, "main/index.html"); got != "old" {
		t.Errorf("main/index.html = %q", got)
	}
}

func TestRefusalsLeaveMain(t *testing.T) {
	site, empty, pages := t.TempDir(), t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	write(t, pages, "main/index.html", "old")
	for _, args := range [][]string{
		{"0.7", site, pages, "extra"},
		{"v0.7.0", site, pages},
		{"0.7", empty, pages},
		{"0.7", filepath.Join(empty, "absent"), pages},
	} {
		if err := run(args, io.Discard); err == nil {
			t.Errorf("run(%q) accepted", args)
		}
	}
	if got := read(t, pages, "main/index.html"); got != "old" {
		t.Errorf("main/index.html = %q", got)
	}
}

func TestEscaping(t *testing.T) {
	got := string(stub(relative(`a"<b/index.html`, "0.7", `a"<b/index.html`)))
	if strings.Contains(got, `"<b`) {
		t.Errorf("unescaped name in\n%s", got)
	}
}

func TestCommand(t *testing.T) {
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"main", "site", "pages"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "stay where they are") {
		t.Errorf("output = %q", out.String())
	}
}

func TestMainExit(t *testing.T) {
	oldArgs, oldExit := os.Args, osExit
	defer func() { os.Args, osExit = oldArgs, oldExit }()
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"redirectmain", "main", "site", "pages"}, -1},
		{[]string{"redirectmain"}, 1},
	} {
		got := -1
		os.Args, osExit = tc.args, func(code int) { got = code }
		main()
		if got != tc.want {
			t.Errorf("%q: exit %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestMissingSiteIsNamed(t *testing.T) {
	err := run([]string{"0.7", filepath.Join(t.TempDir(), "absent"), t.TempDir()}, io.Discard)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want not-exist", err)
	}
}

// lock makes dir unreadable or unwritable for the test, and skips it for a user
// whom the mode does not stop.
func lock(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestMainCannotBeRemoved(t *testing.T) {
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	write(t, pages, "main/index.html", "old")
	lock(t, pages, 0o555)
	// versions.json itself stays readable and writable.
	if err := run([]string{"0.7", site, pages}, io.Discard); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v, want permission", err)
	}
}

func TestDirectoryCannotBeMade(t *testing.T) {
	// A page that was a directory and is now a file: main/a.html/b.html.
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	write(t, site, "a.html", "new")
	write(t, pages, "main/a.html/b.html", "old")
	var pe *fs.PathError
	err := run([]string{"0.7", site, pages}, io.Discard)
	if !errors.As(err, &pe) || pe.Op != "mkdir" {
		t.Errorf("err = %v, want a mkdir error", err)
	}
}

func TestSeamErrors(t *testing.T) {
	boom := errors.New("boom")
	site := t.TempDir()
	write(t, site, "index.html", "new")

	oldRel := relPath
	relPath = func(string, string) (string, error) { return "", boom }
	_, err := htmlFiles(site)
	relPath = oldRel
	if !errors.Is(err, boom) {
		t.Errorf("relative path: err = %v", err)
	}

	oldWrite := writeFile
	defer func() { writeFile = oldWrite }()
	// One kind of write fails at a time: a redirect page, then the list.
	for _, failing := range []string{"index.html", "versions.json"} {
		writeFile = func(name string, b []byte, mode os.FileMode) error {
			if filepath.Base(name) == failing {
				return boom
			}
			return oldWrite(name, b, mode)
		}
		if err := run([]string{"0.7", site, published(t)}, io.Discard); !errors.Is(err, boom) {
			t.Errorf("write of %s: err = %v", failing, err)
		}
	}
}

func TestMainIsNoLongerListed(t *testing.T) {
	site, pages := t.TempDir(), published(t)
	write(t, site, "index.html", "new")
	// Twice: a later deploy may find the list already without main.
	for range 2 {
		if err := run([]string{"0.7", site, pages}, io.Discard); err != nil {
			t.Fatal(err)
		}
		want := "[\n  {\n    \"version\": \"0.7\",\n    \"title\": \"0.7\",\n    \"aliases\": [\n      \"latest\"\n    ]\n  }\n]\n"
		if got := read(t, pages, "versions.json"); got != want {
			t.Errorf("versions.json = %q, want %q", got, want)
		}
	}
}

func TestListThatCannotBeReadLeavesMain(t *testing.T) {
	site := t.TempDir()
	write(t, site, "index.html", "new")
	for _, list := range []string{"", "not json", "{}", "[1]"} {
		pages := t.TempDir()
		write(t, pages, "main/index.html", "old")
		if list != "" {
			write(t, pages, "versions.json", list)
		}
		err := run([]string{"0.7", site, pages}, io.Discard)
		if list == "" && !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("absent list: err = %v, want not-exist", err)
		}
		if err == nil || !strings.Contains(err.Error(), "versions.json") {
			t.Errorf("list %q: err = %v", list, err)
		}
		if got := read(t, pages, "main/index.html"); got != "old" {
			t.Errorf("list %q: main/index.html = %q", list, got)
		}
	}
}
