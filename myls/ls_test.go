package myls

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeInfo — фиктивная реализация fs.FileInfo для юнит-тестов.
// Позволяет не обращаться к реальной файловой системе.
type fakeInfo struct {
	name string
	size int64
	mode fs.FileMode
	mod  time.Time
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return f.mod }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return nil }

// makeFile создаёт информацию об обычном файле с заданными правами.
func makeFile(name string, mod time.Time, size int64) Entry {
	return Entry{Name: name, Path: name, Info: fakeInfo{name: name, size: size, mode: 0644, mod: mod}}
}

// TestParseFlags проверяет разбор флагов: объединённых, отдельных и длинных.
func TestParseFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want Options
	}{
		{
			name: "без флагов",
			args: []string{"dir"},
			want: Options{},
		},
		{
			name: "одиночный флаг",
			args: []string{"-l"},
			want: Options{Long: true},
		},
		{
			name: "объединённые флаги",
			args: []string{"-la"},
			want: Options{Long: true, All: true},
		},
		{
			name: "все флаги вместе",
			args: []string{"-lRart"},
			want: Options{Long: true, Recursive: true, All: true, Reverse: true, ByTime: true},
		},
		{
			name: "флаги с регистром",
			args: []string{"-R"},
			want: Options{Recursive: true},
		},
		{
			name: "раздельные флаги между путями",
			args: []string{"-l", "dir", "-a"},
			want: Options{Long: true, All: true},
		},
		{
			name: "длинные флаги с префиксом --",
			args: []string{"--all", "--reverse"},
			want: Options{All: true, Reverse: true},
		},
		{
			name: "пустые аргументы игнорируются",
			args: []string{"-t", "-r"},
			want: Options{ByTime: true, Reverse: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseFlags(tt.args)
			if got != tt.want {
				t.Errorf("ParseFlags(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

// TestCollectPaths проверяет отбор не-флаговых аргументов (путей).
func TestCollectPaths(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"пусто", nil, nil},
		{"только пути", []string{"a", "b"}, []string{"a", "b"}},
		{"пути и флаги", []string{"-la", "dir", "-R"}, []string{"dir"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CollectPaths(tt.args)
			if len(got) != len(tt.want) {
				t.Fatalf("CollectPaths(%v) = %v, want %v", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("CollectPaths(%v) = %v, want %v", tt.args, got, tt.want)
				}
			}
		})
	}
}

// TestJoinPath проверяет объединение путей.
func TestJoinPath(t *testing.T) {
	tests := []struct {
		parent, name, want string
	}{
		{"", "file", "file"},
		{".", "file", "./file"},
		{"dir", "file", "dir/file"},
		{"dir/", "file", "dir/file"},
		{"/", "file", "/file"},
		{"a\\b", "file", "a\\b\\file"},
	}

	for _, tt := range tests {
		got := joinPath(tt.parent, tt.name)
		if got != tt.want {
			t.Errorf("joinPath(%q, %q) = %q, want %q", tt.parent, tt.name, got, tt.want)
		}
	}
}

// TestFormatPermissions проверяет строку прав доступа в стиле ls -l.
func TestFormatPermissions(t *testing.T) {
	tests := []struct {
		name string
		mode fs.FileMode
		want string
	}{
		{"обычный файл 0644", 0644, "-rw-r--r--"},
		{"исполняемый файл", 0755, "-rwxr-xr-x"},
		{"директория", 0755 | fs.ModeDir, "drwxr-xr-x"},
		{"директория 0700", 0700 | fs.ModeDir, "drwx------"},
		{"файл без прав", 0000, "----------"},
		{"символьная ссылка", 0777 | fs.ModeSymlink, "lrwxrwxrwx"},
		{"права 0600", 0600, "-rw-------"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := fakeInfo{mode: tt.mode}
			got := formatPermissions(info)
			if got != tt.want {
				t.Errorf("formatPermissions(%o) = %q, want %q", tt.mode, got, tt.want)
			}
		})
	}
}

// TestFormatTime проверяет форматирование времени модификации.
func TestFormatTime(t *testing.T) {
	now := time.Now()

	// Свежий файл (изменён час назад) — выводится время mmm dd hh:mm
	recent := now.Add(-time.Hour)
	got := formatTime(recent)
	want := recent.Format("Jan _2 15:04")
	if got != want {
		t.Errorf("formatTime(recent) = %q, want %q", got, want)
	}

	// Файл старше 6 месяцев — выводится год mmm dd  yyyy
	old := now.AddDate(0, -7, 0)
	got = formatTime(old)
	want = old.Format("Jan _2  2006")
	if got != want {
		t.Errorf("formatTime(old) = %q, want %q", got, want)
	}
}

// TestSortEntries проверяет сортировку по имени и по времени.
func TestSortEntries(t *testing.T) {
	base := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	// Создаём элементы:
	// a — базовое время, b и d — на час новее (одинаковые), c — на 2 часа старше
	a := makeFile("a.txt", base, 0)
	b := makeFile("b.txt", base.Add(time.Hour), 0)
	c := makeFile("c.txt", base.Add(-2*time.Hour), 0)
	d := makeFile("d.txt", base.Add(time.Hour), 0)

	// Тест 1: сортировка по имени (по умолчанию)
	entries := []Entry{c, a, b}
	sortEntries(entries, Options{})
	gotNames := names(entries)
	if !equalSlice(gotNames, []string{"a.txt", "b.txt", "c.txt"}) {
		t.Errorf("по имени: got %v, want %v", gotNames, []string{"a.txt", "b.txt", "c.txt"})
	}

	// Тест 2: сортировка по времени (новые раньше); при равном времени — по имени
	entries = []Entry{a, c, b, d}
	sortEntries(entries, Options{ByTime: true})
	gotNames = names(entries)
	if !equalSlice(gotNames, []string{"b.txt", "d.txt", "a.txt", "c.txt"}) {
		t.Errorf("по времени: got %v, want %v", gotNames, []string{"b.txt", "d.txt", "a.txt", "c.txt"})
	}

	// Тест 3: обратный порядок
	entries = []Entry{a, b}
	sortEntries(entries, Options{Reverse: true})
	gotNames = names(entries)
	if !equalSlice(gotNames, []string{"b.txt", "a.txt"}) {
		t.Errorf("обратный: got %v, want %v", gotNames, []string{"b.txt", "a.txt"})
	}

	// Тест 4: время + обратный порядок
	entries = []Entry{a, c, b}
	sortEntries(entries, Options{ByTime: true, Reverse: true})
	gotNames = names(entries)
	if !equalSlice(gotNames, []string{"c.txt", "a.txt", "b.txt"}) {
		t.Errorf("время+обратный: got %v, want %v", gotNames, []string{"c.txt", "a.txt", "b.txt"})
	}
}

// names возвращает список имён элементов.
func names(entries []Entry) []string {
	result := make([]string, len(entries))
	for i, e := range entries {
		result[i] = e.Name
	}
	return result
}

// equalSlice сравнивает два среза строк.
func equalSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTotalBlocks проверяет подсчёт дисковых блоков (для строки "total").
func TestTotalBlocks(t *testing.T) {
	now := time.Now()

	// Файл размером 4000 байт: 4000 байт → (4000+1023)/1024 = 4 блока по 1024
	big := makeFile("big", now, 4000)
	// Файл нулевого размера: 0 блоков
	empty := makeFile("empty", now, 0)
	// Файл размером ровно 1024: 1 блок
	exact := makeFile("exact", now, 1024)

	total := totalBlocks([]Entry{big, empty, exact})
	if total != 5 {
		t.Errorf("totalBlocks = %d, want 5", total)
	}
}

// TestFilterEntries проверяет фильтрацию скрытых файлов и добавление "." и "..".
func TestFilterEntries(t *testing.T) {
	dir := t.TempDir()

	// Создаём файлы, в том числе скрытый
	os.WriteFile(filepath.Join(dir, "visible.txt"), []byte("x"), 0644)
	os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0644)

	raw, err := readDirRaw(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Без -a: скрытые файлы должны быть отфильтрованы
	filtered := filterEntries(dir, raw, Options{})
	got := names(filtered)
	if !equalSlice(got, []string{"visible.txt"}) {
		t.Errorf("filterEntries(-a off) = %v, want [visible.txt]", got)
	}

	// С -a: появляются "." и ".." и скрытый файл
	filtered = filterEntries(dir, raw, Options{All: true})
	got = names(filtered)
	if got[0] != "." || got[1] != ".." {
		t.Errorf("filterEntries(-a on): первые элементы = %v", got)
	}
	if !contains(got, ".hidden") {
		t.Errorf("filterEntries(-a on) должен содержать .hidden, got %v", got)
	}
}

// contains проверяет наличие строки в срезе.
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// setupTree создаёт временное дерево директорий для тестов и возвращает его корень.
func setupTree(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "file1.txt"), []byte("one"), 0644)
	os.WriteFile(filepath.Join(dir, "file2.txt"), []byte("two"), 0644)

	sub := filepath.Join(dir, "subdir")
	os.Mkdir(sub, 0755)
	deeper := filepath.Join(sub, "deeper")
	os.Mkdir(deeper, 0755)
	os.WriteFile(filepath.Join(sub, "inside.txt"), []byte("inner"), 0644)
	os.WriteFile(filepath.Join(deeper, "deep.txt"), []byte("deep"), 0644)

	return dir
}

// captureStdout временно перехватывает стандартный вывод.
// Возвращает функцию, которая останавливает перехват и возвращает
// всё выведенное за время перехвата.
func captureStdout() func() string {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}
	os.Stdout = w

	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, r)
		done <- buf.String()
	}()

	return func() string {
		w.Close()
		os.Stdout = old
		return <-done
	}
}

// TestRunBasic проверяет базовый вывод содержимого директории.
func TestRunBasic(t *testing.T) {
	dir := setupTree(t)

	finish := captureStdout()
	code := Run([]string{dir})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	// Ожидаемая строка: два файла и одна директория, отсортированные по имени
	want := "file1.txt file2.txt subdir\n"
	if out != want {
		t.Errorf("вывод:\n%q\nwant:\n%q", out, want)
	}
}

// TestRunAll проверяет вывод с флагом -a (скрытые файлы + "." и "..").
func TestRunAll(t *testing.T) {
	dir := setupTree(t)
	os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0644)

	finish := captureStdout()
	code := Run([]string{"-a", dir})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	want := ". .. .hidden file1.txt file2.txt subdir\n"
	if out != want {
		t.Errorf("вывод:\n%q\nwant:\n%q", out, want)
	}
}

// TestRunReverse проверяет обратный порядок вывода (флаг -r).
func TestRunReverse(t *testing.T) {
	dir := setupTree(t)

	finish := captureStdout()
	code := Run([]string{"-r", dir})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	want := "subdir file2.txt file1.txt\n"
	if out != want {
		t.Errorf("вывод:\n%q\nwant:\n%q", out, want)
	}
}

// TestRunRecursive проверяет рекурсивный обход (флаг -R).
func TestRunRecursive(t *testing.T) {
	dir := setupTree(t)

	finish := captureStdout()
	code := Run([]string{"-R", dir})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	want := dir + ":\n" +
		"file1.txt file2.txt subdir\n\n" +
		filepath.Join(dir, "subdir") + ":\n" +
		"deeper inside.txt\n\n" +
		filepath.Join(dir, "subdir", "deeper") + ":\n" +
		"deep.txt\n"

	if out != want {
		t.Errorf("вывод:\n%q\nwant:\n%q", out, want)
	}
}

// TestRunMultipleDirs проверяет вывод заголовков для нескольких директорий.
func TestRunMultipleDirs(t *testing.T) {
	dir := setupTree(t)
	sub := filepath.Join(dir, "subdir")

	finish := captureStdout()
	code := Run([]string{dir, sub})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	want := dir + ":\n" +
		"file1.txt file2.txt subdir\n\n" +
		sub + ":\n" +
		"deeper inside.txt\n"

	if out != want {
		t.Errorf("вывод:\n%q\nwant:\n%q", out, want)
	}
}

// TestRunNonexistent проверяет обработку несуществующего пути.
func TestRunNonexistent(t *testing.T) {
	finishOut := captureStdout()
	code := Run([]string{"/no/such/path"})
	finishOut()

	if code != 1 {
		t.Errorf("код возврата = %d, want 1", code)
	}
}

// TestListDirLong проверяет длинный формат (флаг -l).
func TestListDirLong(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0644)

	finish := captureStdout()
	code := Run([]string{"-l", dir})
	out := finish()

	if code != 0 {
		t.Errorf("код возврата = %d, want 0", code)
	}

	// Строка long-формата должна содержать ключевые поля
	checks := []string{
		"total ",
		"-rw",   // права файла (на Linux: -rw-r--r--)
		"a.txt", // имя файла
	}
	for _, c := range checks {
		if !strings.Contains(out, c) {
			t.Errorf("вывод %q не содержит %q", out, c)
		}
	}
}

// TestFormatEntryAligned проверяет выравнивание столбцов длинного формата.
func TestFormatEntryAligned(t *testing.T) {
	now := time.Now()

	// Файл побольше вызывает более широкий столбец размера
	small := Entry{
		Name: "s",
		Path: "s",
		Info: fakeInfo{name: "s", size: 5, mode: 0644, mod: now},
	}
	large := Entry{
		Name: "l",
		Path: "l",
		Info: fakeInfo{name: "l", size: 123456, mode: 0644, mod: now},
	}

	line1 := formatEntryAligned(small, 1, 1, 1, 6)
	line2 := formatEntryAligned(large, 1, 1, 1, 6)

	// Оба "столбца" размеров должны занимать одинаковую ширину — 6 символов.
	// Проверяем, что строка маленького файла содержит пробелы перед числом
	if !strings.Contains(line1, "     5") {
		t.Errorf("число 5 не выровнено по правому краю: %q", line1)
	}

	e1 := strings.Fields(line1)
	e2 := strings.Fields(line2)
	// Индекс 4 — размер файла
	if e1[4] == e2[4] {
		t.Errorf("размеры должны отличаться: %q vs %q", e1[4], e2[4])
	}
	if len(e1) != len(e2) {
		t.Errorf("структура строк отличается: %q vs %q", line1, line2)
	}
}

// TestFormatPermissionsSetuid проверяет специальные биты прав.
func TestFormatPermissionsSetuid(t *testing.T) {
	// Файл с setuid: режим 4755
	mode := fs.FileMode(0755) | fs.ModeSetuid
	info := fakeInfo{mode: mode}
	got := formatPermissions(info)
	want := "-rwsr-xr-x"
	if got != want {
		t.Errorf("formatPermissions(setuid) = %q, want %q", got, want)
	}
}

// TestFormatPermissionsSticky проверяет sticky-бит.
func TestFormatPermissionsSticky(t *testing.T) {
	// Директория с sticky-битом: режим 1777
	mode := fs.FileMode(0777) | fs.ModeDir | fs.ModeSticky
	info := fakeInfo{mode: mode}
	got := formatPermissions(info)
	want := "drwxrwxrwt"
	if got != want {
		t.Errorf("formatPermissions(sticky) = %q, want %q", got, want)
	}
}
