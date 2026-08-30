# ufsr-utils

**Version:** 0.0.1

Эталонная реализация UFSR 0.0.1 — виртуальная файловая система в одном файле `.ufsr`. CLI (`ufsr`, `ufcat`, `ufls`) и Go-библиотека `ufsr`.

Изменения спецификации и поведения сначала вносятся здесь; затем мигрируют в другие реализации (PHP SDK и т.д.).

## Tools

| Command | Role |
|---------|------|
| `ufsr` | create (`-c`), extract (`-x`), list (`-t`), info (`-I`); optional `--compress`, `--encrypt`, `--encrypt-names` |
| `ufcat` | print file members to stdout |
| `ufls` | list archive contents (`-l` for long format) |

## Library

Package `github.com/raidkon-world/ufsr-utils/ufsr`:

- `Create(archive, paths...)` / `CreateWith(opts, archive, paths...)` — pack host files into `.ufsr`
- `Extract(archive, dest, members...)` / `ExtractWith(opts, archive, dest, members...)` — unpack
- `List`, `Walk`, `Cat`, `Info`, `OpenReader`

## Dependencies

**Сборка, тесты и runtime — полностью на Go.** Реализация UFSR 0.0.1 в `internal/ufsrfs/`, внешний SDK не нужен. Единственная runtime-зависимость — `github.com/zeebo/xxh3` (хеширование путей).

```bash
make build    # go build
make test     # testdata + go test
make cover    # 100% coverage gate
```

## Tests

```bash
make testdata   # fixture hello.ufsr (Go: cmd/mktestdata)
make test
make cover
```

Read/list/extract тесты используют `src/testdata/hello.ufsr`, который генерируется через `make testdata`.

## Examples

```bash
# pack directory
ufsr -c -f app.ufsr ./my-app

# pack directory (compressed + encrypted)
ufsr -c -f app.ufsr --compress=optimal --encrypt=mypass ./my-app

# extract encrypted archive
ufsr -x -f app.ufsr --encrypt=mypass -C ./out

# list
ufls -l app.ufsr

# extract one file to stdout
ufcat -f app.ufsr config/app.yaml

# extract all
ufsr -x -f app.ufsr -C ./out
```

## Layout

```text
ufsr-utils/
  VERSION
  Makefile
  src/
    go.mod
    ufsr/             # публичный API (pack/unpack/list)
    internal/
      ufsrfs/         # эталонная реализация UFSR 0.0.1 (образ .ufsr, UfsrFs)
      unifiedfs/      # минимальные интерфейсы ФС
    cmd/
      ufsr/
      ufcat/
      ufls/
      mktestdata/
```

## CI и релизы

GitHub Actions (`.github/workflows/ci.yml`):

- **PR / push** — тесты (100% coverage), сборка артефактов workflow
- **push в `master`/`main`** — после успешных тестов: если тега `v$(cat VERSION)` ещё нет, создаётся GitHub Release с бинарниками

Версия берётся из файла `VERSION` (сейчас `0.0.1` → тег `v0.0.1`). Чтобы выпустить новую версию: обновите `VERSION`, запушьте в `master` — релиз создастся автоматически, если тесты зелёные и тега ещё нет.

В релиз попадают архивы:

```text
ufsr-utils_<version>_<os>_<arch>.tar.gz   # ufsr, ufcat, ufls
SHA256SUMS
```

Сборка и релизы полностью автономны — только Go.
