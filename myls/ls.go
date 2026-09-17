package myls

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"
)

// Entry представляет собой один элемент директории с метаданными.
// Поля:
//   - Name: имя для отображения (для обычных файлов — имя файла),
//   - Path: полный путь к элементу (нужен для символических ссылок и рекурсии),
//   - Info: информация о файле (права, размер, время модификации и т.д.).
type Entry struct {
	Name string
	Path string
	Info fs.FileInfo
}

// Run — главная точка входа логики my-ls.
// Принимает аргументы командной строки (как os.Args[1:]),
// обрабатывает флаги и пути, выводит результат и возвращает код завершения.
//
// Код завершения:
//   - 0 — успех,
//   - 1 — произошла хотя бы одна ошибка (несуществующий путь и т.п.).
func Run(args []string) int {
	// Разбираем флаги командной строки
	opts := ParseFlags(args)

	// Собираем все пути (директории/файлы), указанные в аргументах
	paths := CollectPaths(args)

	// Если пути не указаны, используем текущую директорию
	if len(paths) == 0 {
		paths = []string{"."}
	}

	// Списки аргументов: файлы и директории.
	// Системный ls выводит сначала файлы, затем директории.
	var files []Entry
	var dirs []string
	exitCode := 0

	for _, p := range paths {
		// Получаем информацию о пути
		info, err := os.Lstat(p)
		if err != nil {
			// Выводим ошибку в stderr и помечаем неудачный запуск
			fmt.Fprintf(os.Stderr, "my-ls: %s: %v\n", p, err)
			exitCode = 1
			continue
		}

		if info.IsDir() {
			// Путь является директорией
			dirs = append(dirs, p)
		} else {
			// Путь является файлом (или символической ссылкой и т.п.)
			files = append(files, Entry{Name: p, Path: p, Info: info})
		}
	}

	// Выводим файлы (они печатаются с теми же правилами сортировки,
	// что и содержимое директории)
	sortEntries(files, opts)
	printFiles(files, opts)

	// Флаг, определяющий, нужно ли печатать заголовок директории:
	// заголовок выводится, если аргументов больше одного или задан флаг -R
	showHeader := len(paths) > 1 || opts.Recursive

	// Выводим директории
	for i, d := range dirs {
		if showHeader {
			// Отделяем предыдущий блок вывода пустой строкой
			if i > 0 || len(files) > 0 {
				fmt.Println()
			}
			fmt.Printf("%s:\n", d)
		}

		// Печатаем содержимое директории (с рекурсией, если задан -R)
		if err := ListDir(d, opts); err != nil {
			fmt.Fprintf(os.Stderr, "my-ls: %s: %v\n", d, err)
			exitCode = 1
		}
	}

	return exitCode
}

// printFiles выводит список файлов, переданных как прямые аргументы команды.
func printFiles(files []Entry, opts Options) {
	if len(files) == 0 {
		return
	}

	if opts.Long {
		// В длинном формате каждый файл выводится отдельной строкой.
		// Выравнивание выполняется по максимальной ширине столбцов
		// среди всех файлов (как делает системный ls).
		printLong(files)
		return
	}

	// В обычном формате имена печатаются одной строкой, разделённые
	// пробелами (как делал древний ls)
	for i, f := range files {
		if i > 0 {
			fmt.Print(" ")
		}
		fmt.Print(f.Name)
	}
	fmt.Println()
}

// ListDir печатает содержимое директории (и рекурсивно поддиректории,
// если задан флаг -R).
func ListDir(path string, opts Options) error {
	// Печатаем содержимое директории и получаем список элементов
	entries, err := printDir(path, opts)
	if err != nil {
		return err
	}

	// Рекурсивный обход поддиректорий
	if opts.Recursive {
		return listRecursive(path, entries, opts)
	}

	return nil
}

// printDir читает директорию, фильтрует скрытые файлы, сортирует и печатает.
// Возвращает отфильтрованный и отсортированный список элементов
// (для дальнейшей рекурсии).
func printDir(path string, opts Options) ([]Entry, error) {
	// Читаем ВСЕ элементы директории (включая скрытые) — они нужны
	// для подсчёта суммарного размера "total"
	raw, err := readDirRaw(path)
	if err != nil {
		return nil, err
	}

	// Фильтруем скрытые файлы и добавляем "." и ".." (если -a)
	entries := filterEntries(path, raw, opts)

	// Сортируем согласно флагам
	sortEntries(entries, opts)

	// В длинном формате сначала выводится суммарный размер занимаемых
	// блоков (total), как у системного ls -l
	if opts.Long {
		fmt.Printf("total %d\n", totalBlocks(raw))
		printLong(entries)
		return entries, nil
	}

	// Обычный формат: если отображать нечего, ничего не печатаем
	if len(entries) > 0 {
		printPlain(entries)
	}

	return entries, nil
}

// readDirRaw читает содержимое директории и возвращает все элементы
// (включая скрытые) с заполненными метаданными.
func readDirRaw(path string) ([]Entry, error) {
	// Читаем элементы директории
	dirEntries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	// Заполняем метаданные для каждого элемента
	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		full := joinPath(path, name)

		// Получаем подробную информацию (важно для символических ссылок — Lstat,
		// чтобы не переходить по ссылке)
		info, err := os.Lstat(full)
		if err != nil {
			info, err = de.Info()
			if err != nil {
				// Пропускаем элементы, информацию о которых получить нельзя
				continue
			}
		}

		entries = append(entries, Entry{Name: name, Path: full, Info: info})
	}

	return entries, nil
}

// filterEntries отфильтровывает скрытые файлы (если не задан -a)
// и добавляет псевдо-директории "." и ".." (если задан -a).
func filterEntries(path string, raw []Entry, opts Options) []Entry {
	// Итоговая ёмкость списка
	capacity := len(raw)
	if opts.All {
		capacity += 2 // место для "." и ".."
	}
	entries := make([]Entry, 0, capacity)

	if opts.All {
		// Добавляем псевдо-директории в начало списка
		dot := Entry{Name: ".", Path: path}
		if info, err := os.Lstat(path); err == nil {
			dot.Info = info
		}
		entries = append(entries, dot)

		dotDot := Entry{Name: "..", Path: joinPath(path, "..")}
		if info, err := os.Lstat(dotDot.Path); err == nil {
			dotDot.Info = info
		}
		entries = append(entries, dotDot)
	}

	for _, e := range raw {
		// Пропускаем скрытые файлы (имена, начинающиеся с '.'),
		// если не задан флаг -a
		if !opts.All && strings.HasPrefix(e.Name, ".") {
			continue
		}
		entries = append(entries, e)
	}

	return entries
}

// listRecursive рекурсивно обходит поддиректории (флаг -R).
// Для каждой поддиректории выводится заголовок с её именем
// и печатается её содержимое.
func listRecursive(parent string, entries []Entry, opts Options) error {
	for _, entry := range entries {
		// Обрабатываем только директории, пропуская "." и ".."
		if entry.Info == nil || !entry.Info.IsDir() {
			continue
		}
		if entry.Name == "." || entry.Name == ".." {
			continue
		}

		// Строим полный путь к поддиректории
		child := entry.Path

		// Выводим заголовок поддиректории (перед ним пустая строка)
		fmt.Printf("\n%s:\n", child)

		// Печатаем содержимое поддиректории
		subEntries, err := printDir(child, opts)
		if err != nil {
			// При ошибке чтения выводим сообщение и продолжаем обход
			fmt.Fprintf(os.Stderr, "my-ls: %s: %v\n", child, err)
			continue
		}

		// Рекурсивно обходим вложенные директории
		if err := listRecursive(child, subEntries, opts); err != nil {
			return err
		}
	}

	return nil
}

// totalBlocks вычисляет суммарное число дисковых блоков (по 1024 байта),
// занимаемых всеми файлами директории. Это значение ls -l выводит в строке
// "total". Подсчёт ведётся по всем файлам директории, включая скрытые,
// независимо от флага -a.
func totalBlocks(entries []Entry) int64 {
	var total int64
	for _, e := range entries {
		if e.Info == nil {
			continue
		}
		total += blocksFromStat(e.Info)
	}
	return total
}

// sortEntries сортирует элементы списка согласно опциям.
//
// Порядок сортировки (как у системного ls):
//   - по умолчанию — по имени (сравнение в C-локали, то есть по байтам);
//   - с флагом -t — по времени модификации (новые файлы раньше);
//     при равном времени — дополнительно по имени;
//   - с флагом -r — обратный порядок.
func sortEntries(entries []Entry, opts Options) {
	if opts.ByTime {
		// Сортировка по времени модификации (более новые — раньше);
		// при равном времени — по имени (как у ls)
		insertionSort(entries, func(a, b Entry) bool {
			at := entryModTime(a)
			bt := entryModTime(b)
			if at.Equal(bt) {
				return a.Name < b.Name
			}
			return at.After(bt)
		})
	} else {
		// Обычная сортировка по имени
		insertionSort(entries, func(a, b Entry) bool {
			return a.Name < b.Name
		})
	}

	// Обратный порядок
	if opts.Reverse {
		for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
			entries[i], entries[j] = entries[j], entries[i]
		}
	}
}

// entryModTime возвращает время модификации элемента.
// Если информация о файле отсутствует, возвращается нулевое время.
func entryModTime(e Entry) time.Time {
	if e.Info == nil {
		return time.Time{}
	}
	return e.Info.ModTime()
}

// insertionSort — стабильная сортировка вставками.
// Стабильность важна: одинаковые элементы сохраняют исходный порядок,
// что необходимо для корректной работы -t (равные времена сортируются по имени).
func insertionSort(entries []Entry, less func(a, b Entry) bool) {
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && less(entries[j], entries[j-1]); j-- {
			entries[j], entries[j-1] = entries[j-1], entries[j]
		}
	}
}

// joinPath объединяет родительский путь и имя элемента в полный путь.
// Работает как с прямыми, так и с обратными разделителями (Unix/Windows).
func joinPath(parent, name string) string {
	if parent == "" {
		return name
	}

	// Определяем разделитель, используемый в родительском пути
	sep := "/"
	if strings.Contains(parent, "\\") && !strings.Contains(parent, "/") {
		sep = "\\"
	}

	// Если путь уже оканчивается разделителем, дополнительный не нужен
	if strings.HasSuffix(parent, "/") || strings.HasSuffix(parent, "\\") {
		return parent + name
	}

	return parent + sep + name
}
