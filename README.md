# go-coff/docs

Versioned documentation for [go-coff](https://github.com/go-coff), built with
[Hugo](https://gohugo.io/) and this fleet's
[Hextra fork](https://github.com/tannevaled/hextra). Published to the
`gh-pages` branch and served at <https://go-coff.github.io/docs/>.

⛔ What this replaced was MkDocs Material plus mike, which needed a Python
toolchain, a `requirements.txt` and a `pip install` in CI to render a static
site for a pure-Go organisation.

## Local preview

```bash
git submodule update --init --recursive   # themes/hextra, pinned at a release tag
hugo server                               # http://localhost:1313
```

## Versions

Each documented version is its own build under `/docs/<version>/`, and
`/docs/latest/` follows the newest — which is what `mike` did before. The version
comes from `params.docs.version` in `hugo.yaml`: the
[pectl](https://github.com/go-coff/pectl) release the pages describe
(`v0.7.0` → `/docs/0.7/`). pectl is the top of the org and pins the peln and
efipack releases it is built on. The `docs` workflow reads the value, builds with
that `--baseURL`, and replaces that version's path, leaving the other releases
alone.

The pages were first published under `/docs/main/`. `tools/redirectmain` replaces
that path with redirects to the current version, so old links keep working, and
`main` is not listed in `versions.json`, so the version selector does not offer it.

## Page width

Pages use the full width of the window: `hugo.yaml` does not set
`params.page.width`, so the theme applies no limit.

⛔ The build runs with `--panicOnWarning`, so a link to a page that is not there
fails the lane instead of 404ing for a reader.
