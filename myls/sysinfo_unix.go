//go:build linux || darwin || freebsd || netbsd || openbsd

// Package myls — собственная реализация команды ls.
package myls

// Этот файл извлекает метаданные (количество жёстких ссылок, UID/GID,
// дисковые блоки) из структуры syscall.Stat_t. Он компилируется на
// Linux, macOS (darwin), FreeBSD, NetBSD и OpenBSD — на этих платформах
// имена полей Stat_t совпадают.

import (
	"io/fs"
	"syscall"
)

// linksFromStat возвращает количество жёстких ссылок на файл.
// Взято из структуры syscall.Stat_t (поле Nlink).
func linksFromStat(info fs.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Nlink)
	}
	return 1
}

// ownerFromStat возвращает GID и UID владельца файла.
// Значения извлекаются из структуры syscall.Stat_t.
// Если метаданные недоступны — возвращается (-1, -1).
func ownerFromStat(info fs.FileInfo) (gid, uid int) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Gid), int(st.Uid)
	}
	return -1, -1
}

// blocksFromStat возвращает количество блоков размером 1024 байта,
// занимаемых файлом на диске. Поле Blocks в Stat_t измеряется
// в 512-байтовых единицах, поэтому результат делится на 2.
// Это значение ls использует для вывода суммы в строке "total".
func blocksFromStat(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Blocks / 2
	}
	// Запасной вариант: считаем по размеру файла
	return (info.Size() + 1023) / 1024
}
