package ufsr_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	ufsrlib "github.com/raidkon-world/ufsr-utils/ufsr"
)

// TestCreateManyChildrenInOneDir — регрессия на панику при переполнении страницы.
//
// Записи детей не помещаются в одну страницу каталога, и компоновщик добавлял
// continuation-страницы уже после того, как следующие каталоги получили
// смещения: новая страница ложилась поверх их данных. Чтение такого образа
// падало с "slice bounds out of range". Порог — около 148 детей при размере
// страницы 8 KiB, поэтому проверяем заметно больше.
func TestCreateManyChildrenInOneDir(t *testing.T) {
	for _, n := range []int{148, 160, 200, 400} {
		t.Run(fmt.Sprintf("children%d", n), func(t *testing.T) {
			src := t.TempDir()
			for i := 0; i < n; i++ {
				p := filepath.Join(src, fmt.Sprintf("d%d", i), "f.txt")
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			archive := filepath.Join(t.TempDir(), "a.ufsr")
			if err := ufsrlib.Create(archive, src); err != nil {
				t.Fatalf("Create: %v", err)
			}

			// Список должен читаться без паники и содержать все записи.
			entries, err := ufsrlib.List(archive)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			files := 0
			for _, e := range entries {
				if e.Type == ufsrlib.TypeFile {
					files++
				}
			}
			if files != n {
				t.Fatalf("файлов %d, ожидалось %d (всего записей %d)", files, n, len(entries))
			}
		})
	}
}

// TestExtractManyChildren — распаковка читает то же, что записано.
func TestExtractManyChildren(t *testing.T) {
	const n = 200
	src := t.TempDir()
	for i := 0; i < n; i++ {
		p := filepath.Join(src, fmt.Sprintf("d%d", i), "f.txt")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(fmt.Sprintf("payload-%d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	archive := filepath.Join(t.TempDir(), "a.ufsr")
	if err := ufsrlib.Create(archive, src); err != nil {
		t.Fatalf("Create: %v", err)
	}

	dest := t.TempDir()
	if err := ufsrlib.Extract(archive, dest); err != nil {
		t.Fatalf("Extract: %v", err)
	}

	for i := 0; i < n; i++ {
		rel := filepath.Join(fmt.Sprintf("d%d", i), "f.txt")
		got, err := os.ReadFile(filepath.Join(dest, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if want := fmt.Sprintf("payload-%d", i); string(got) != want {
			t.Fatalf("%s: %q, ожидалось %q", rel, got, want)
		}
	}
}
