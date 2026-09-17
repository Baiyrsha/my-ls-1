package myls

import (
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"
)

// printPlain выводит имена элементов в одну строку через пробел.
// (Обычный формат, когда не задан флаг -l.)
func printPlain(entries []Entry) {
	for i, e := range entries {
		if i > 0 {
			fmt.Print(" ")
		}
		fmt.Print(e.Name)
	}
	fmt.Println()
}

// printLong выводит элементы в длинном формате (-l).
// Столбцы выравниваются по максимальной ширине значения в каждой колонке,
// как это делает системная команда ls -l.
func printLong(entries []Entry) {
	// Первый проход: вычисляем максимальные ширины столбцов
	maxLinks, maxUser, maxGroup, maxSize := 0, 0, 0, 0
	for _, e := range entries {
		links := len(strconv.Itoa(linksFromStat(e.Info)))
		owner := len(lookupOwner(e.Info))
		group := len(lookupGroup(e.Info))
		size := len(strconv.FormatInt(e.Info.Size(), 10))

		if links > maxLinks {
			maxLinks = links
		}
		if owner > maxUser {
			maxUser = owner
		}
		if group > maxGroup {
			maxGroup = group
		}
		if size > maxSize {
			maxSize = size
		}
	}

	// Второй проход: выводим отформатированные строки
	for _, e := range entries {
		fmt.Print(formatEntryAligned(e, maxLinks, maxUser, maxGroup, maxSize))
	}
}

// formatEntryAligned выводит одну строку длинного формата.
// Числовые поля и поля владельца/группы выравниваются по правому краю.
func formatEntryAligned(entry Entry, maxLinks, maxUser, maxGroup, maxSize int) string {
	info := entry.Info

	// Права доступа и тип файла (например "-rw-r--r--" или "drwxr-xr-x")
	perms := formatPermissions(info)

	// Количество жёстких ссылок
	links := padLeft(strconv.Itoa(linksFromStat(info)), maxLinks)
	// Имя владельца
	owner := padLeft(lookupOwner(info), maxUser)
	// Имя группы
	group := padLeft(lookupGroup(info), maxGroup)
	// Размер в байтах
	size := padLeft(strconv.FormatInt(info.Size(), 10), maxSize)
	// Время последней модификации
	modTime := formatTime(info.ModTime())
	// Имя элемента
	name := entry.Name

	// Если это символическая ссылка — добавляем стрелку на цель
	target := ""
	if info.Mode()&os.ModeSymlink != 0 {
		if link, err := os.Readlink(entry.Path); err == nil {
			target = " -> " + link
		}
	}

	// Собираем строку в формате ls -l
	return fmt.Sprintf("%s %s %s %s %s %s %s%s\n",
		perms, links, owner, group, size, modTime, name, target)
}

// padLeft дополняет строку пробелами слева до указанной ширины
// (выравнивание по правому краю).
func padLeft(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat(" ", width-len(s)) + s
}

// formatPermissions формирует строку "тип файла + права доступа"
// в стиле ls -l. Примеры:
//
//	-rw-r--r--  обычный файл
//	drwxr-xr-x  директория
//	lrwxrwxrwx  символическая ссылка
func formatPermissions(info fs.FileInfo) string {
	mode := info.Mode()
	perm := mode.Perm()

	// Первый символ — тип файла
	var prefix byte
	switch {
	case mode&os.ModeDir != 0:
		prefix = 'd'
	case mode&os.ModeSymlink != 0:
		prefix = 'l'
	case mode&os.ModeDevice != 0 && mode&os.ModeCharDevice != 0:
		prefix = 'c' // символьное устройство
	case mode&os.ModeDevice != 0:
		prefix = 'b' // блочное устройство
	case mode&os.ModeNamedPipe != 0:
		prefix = 'p' // именованный канал (FIFO)
	case mode&os.ModeSocket != 0:
		prefix = 's' // сокет
	default:
		prefix = '-' // обычный файл
	}

	// Есть ли специальные биты прав
	setuid := mode&fs.ModeSetuid != 0
	setgid := mode&fs.ModeSetgid != 0
	sticky := mode&fs.ModeSticky != 0

	// Тройка прав для одного класса пользователей (r, w, x).
	// shift — сдвиг разрядов: 6 — владелец, 3 — группа, 0 — остальные.
	// special — установлен ли специальный бит (setuid/setgid/sticky).
	rwx := func(shift uint, special bool) [3]byte {
		var b [3]byte

		// Бит чтения (r): разряд 0x4, сдвинутый на позицию класса
		if perm&(fs.FileMode(0x4)<<shift) != 0 {
			b[0] = 'r'
		} else {
			b[0] = '-'
		}

		// Бит записи (w): разряд 0x2, сдвинутый на позицию класса
		if perm&(fs.FileMode(0x2)<<shift) != 0 {
			b[1] = 'w'
		} else {
			b[1] = '-'
		}

		// Бит выполнения (x): разряд 0x1, сдвинутый на позицию класса
		if perm&(fs.FileMode(0x1)<<shift) != 0 {
			b[2] = 'x'
		} else {
			b[2] = '-'
		}

		// Если установлен специальный бит (setuid/setgid/sticky),
		// заменяем символ выполнения ('x' или '-') на s или S
		if special {
			if b[2] == 'x' {
				b[2] = 's' // бит установлен вместе с x
			} else {
				b[2] = 'S' // бит установлен без x
			}
		}

		return b
	}

	// Собираем полную строку прав
	result := string(prefix)

	// Права владельца (user)
	u := rwx(6, setuid)
	// Права группы (group)
	g := rwx(3, setgid)
	// Права остальных (other). Для sticky-бита используется символ 't'/'T'
	o := rwx(0, sticky)
	if sticky {
		if o[2] == 's' {
			o[2] = 't'
		} else if o[2] == 'S' {
			o[2] = 'T'
		}
	}

	result += string(u[:]) + string(g[:]) + string(o[:])
	return result
}

// formatTime форматирует время модификации в формате системного ls.
//
// Для недавних файлов (не старше 6 месяцев и не более чем на час в будущее):
//
//	"Mar 27 10:00"
//
// Для более старых файлов вместо времени выводится год:
//
//	"Mar 27  2024"
func formatTime(t time.Time) string {
	now := time.Now()

	// Файл "свежий", если его время не старше 6 месяцев назад
	// и не более чем на 1 час в будущее
	if t.After(now.Add(-6*30*24*time.Hour)) &&
		t.Before(now.Add(time.Hour)) {
		// "Jan  2 15:04" — день с выравниванием пробелом (как у ls)
		return t.Format("Jan _2 15:04")
	}

	// Иначе выводим год (двойной пробел — как у ls)
	return t.Format("Jan _2  2006")
}

// lookupOwner возвращает имя владельца файла по UID.
// Если определить имя не удалось — возвращается числовой UID.
func lookupOwner(info fs.FileInfo) string {
	_, uid := ownerFromStat(info)
	if uid < 0 {
		return "?"
	}

	// Пытаемся найти пользователя по числовому UID
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return strconv.Itoa(uid)
	}
	return u.Username
}

// lookupGroup возвращает имя группы файла по GID.
func lookupGroup(info fs.FileInfo) string {
	gid, _ := ownerFromStat(info)
	if gid < 0 {
		return "?"
	}

	// Пытаемся найти группу по числовому GID
	g, err := user.LookupGroupId(strconv.Itoa(gid))
	if err != nil {
		return strconv.Itoa(gid)
	}
	return g.Name
}
