// Command redirectmain keeps the /docs/main/ addresses working once the pages
// are published under a release: it replaces main/ in a gh-pages checkout with
// one redirect page per page that was published there, or that the new build
// has. It then takes main out of versions.json, so that the version list does
// not offer a version that is only redirects. pagespublish lists every version
// directory, main/ included, so this runs after each publish.
//
//	redirectmain <version> <built site> <gh-pages checkout>
//
// With version "main" nothing has moved, and nothing is changed.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/go-hamadryad/hamadryad/cobra"
)

// Replaceable by the tests: exit, and the two calls whose failure a test cannot
// provoke on a real file system.
var (
	osExit    = os.Exit
	relPath   = filepath.Rel
	writeFile = os.WriteFile
)

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func main() {
	if err := RootCmd().Execute(); err != nil {
		osExit(1)
	}
}

// RootCmd is the redirectmain command.
func RootCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "redirectmain <version> <built site> <gh-pages checkout>",
		Short:        "Redirect the pages published under main/ to a release",
		SilenceUsage: true,
		Args:         cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(args, cmd.OutOrStdout())
		},
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 3 {
		return errors.New("usage: redirectmain <version> <built site> <gh-pages checkout>")
	}
	version, site, pages := args[0], args[1], args[2]
	if version == "main" {
		fmt.Fprintln(out, "the version is main: its pages stay where they are")
		return nil
	}
	if !versionRE.MatchString(version) {
		return fmt.Errorf("version %q is neither MAJOR.MINOR nor main", version)
	}
	built, err := htmlFiles(site)
	if err != nil {
		return err
	}
	if !built["index.html"] {
		return fmt.Errorf("%s/index.html is missing: build the site first", site)
	}
	dir := filepath.Join(pages, "main")
	old, err := htmlFiles(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	all := map[string]bool{}
	for p := range built {
		all[p] = true
	}
	for p := range old {
		all[p] = true
	}
	names := make([]string, 0, len(all))
	for p := range all {
		names = append(names, p)
	}
	sort.Strings(names)

	// Read before anything is replaced, so that a list that cannot be read
	// leaves main/ as it was.
	list := filepath.Join(pages, "versions.json")
	versions, err := withoutMain(list)
	if err != nil {
		return err
	}

	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for _, name := range names {
		// A page the new build no longer has goes to the version's home.
		target := name
		if !built[name] {
			target = "index.html"
		}
		dest := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := writeFile(dest, stub(relative(name, version, target)), 0o644); err != nil {
			return err
		}
	}
	if err := writeFile(list, versions, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "main/: %d redirect page(s) to %s/, no longer listed in versions.json\n", len(names), version)
	return nil
}

// withoutMain is the version list in file without its main entry. The other
// entries keep all their fields, in their order.
func withoutMain(file string) ([]byte, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	kept := []json.RawMessage{}
	for _, raw := range entries {
		var e struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if e.Version != "main" {
			kept = append(kept, raw)
		}
	}
	// Valid JSON values, so this cannot fail.
	out, _ := json.MarshalIndent(kept, "", "  ")
	return append(out, '\n'), nil
}

// htmlFiles lists the .html files under root, as slash-separated relative paths.
func htmlFiles(root string) (map[string]bool, error) {
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".html") {
			return nil
		}
		rel, err := relPath(root, p)
		if err != nil {
			return err
		}
		found[filepath.ToSlash(rel)] = true
		return nil
	})
	return found, err
}

// relative is the link from main/<name> to <version>/<target>. It is relative,
// so it does not depend on the path the site is served under.
func relative(name, version, target string) string {
	up := strings.Repeat("../", strings.Count(name, "/")+1)
	dir, file := path.Split(target)
	if file == "index.html" {
		file = ""
	}
	segments := strings.Split(version+"/"+dir+file, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return up + strings.Join(segments, "/")
}

// stub is the redirect page. The script keeps the query and the #anchor; the
// refresh is for a reader without scripts.
func stub(to string) []byte {
	// json.Marshal of a string cannot fail, and it escapes <, > and &.
	js, _ := json.Marshal(to)
	h := html.EscapeString(to)
	return []byte(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Moved</title>
<meta name="robots" content="noindex">
<link rel="canonical" href="` + h + `">
<script>location.replace(` + string(js) + ` + location.search + location.hash)</script>
<noscript><meta http-equiv="refresh" content="0; url=` + h + `"></noscript>
</head>
<body><p>This page moved to <a href="` + h + `">` + h + `</a>.</p></body>
</html>
`)
}
