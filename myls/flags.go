package myls

// Options содержит все флаги (опции), которые могут быть переданы my-ls.
// Каждый флаг соответствует определённому поведению команды ls:
//   - Long:     вывод в длинном формате (-l)
//   - Recursive: рекурсивный обход поддиректорий (-R)
//   - All:      показывать скрытые файлы (начинаются с точки) (-a)
//   - Reverse:  обратный порядок сортировки (-r)
//   - ByTime:   сортировка по времени модификации (-t)
type Options struct {
	Long      bool
	Recursive bool
	All       bool
	Reverse   bool
	ByTime    bool
}

// ParseFlags анализирует аргументы командной строки и возвращает Options.
// Поддерживает как объединённые флаги (-la, -Rat), так и раздельные (-l -a -R).
// Также поддерживает флаги с префиксом '--' (--all, --reverse).
func ParseFlags(args []string) Options {
	opts := Options{}

	for _, arg := range args {
		// Проверяем, является ли аргумент флагом (начинается с '-')
		if len(arg) == 0 || arg[0] != '-' {
			continue
		}

		// Обработка флагов формата --flag
		if len(arg) > 2 && arg[1] == '-' {
			switch arg {
			case "--all":
				opts.All = true
			case "--recursive":
				opts.Recursive = true
			case "--reverse":
				opts.Reverse = true
			case "--time":
				opts.ByTime = true
			case "--long":
				opts.Long = true
			}
			continue
		}

		// Обработка коротких флагов: -a, -l, -R, -r, -t и их комбинаций
		for i := 1; i < len(arg); i++ {
			switch arg[i] {
			case 'a':
				opts.All = true
			case 'l':
				opts.Long = true
			case 'R':
				opts.Recursive = true
			case 'r':
				opts.Reverse = true
			case 't':
				opts.ByTime = true
			}
		}
	}

	return opts
}

// CollectPaths собирает все не-флаговые аргументы (пути к директориям/файлам)
// из аргументов командной строки.
func CollectPaths(args []string) []string {
	var paths []string

	for _, arg := range args {
		// Если аргумент не является флагом, это путь
		if len(arg) == 0 || arg[0] != '-' {
			paths = append(paths, arg)
			continue
		}
		// Пропускаем флаги (включая --flag)
	}

	return paths
}
