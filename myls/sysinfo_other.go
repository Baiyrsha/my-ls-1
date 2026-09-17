//go:build !(linux || darwin || freebsd || netbsd || openbsd)

package myls

import (
	"io/fs"
)

// linksFromStat возвращает количество жёстких ссылок.
// Для платформ без syscall.Stat_t возвращается разумное значение по умолчанию:
// 2 для директорий (ссылка на саму себя и от родителя), 1 для файлов.
func linksFromStat(info fs.FileInfo) int {
	if info.IsDir() {
		return 2
	}
	return 1
}

// ownerFromStat возвращает GID и UID владельца файла.
// Для платформ без syscall.Stat_t возвращается (-1, -1),
// означающее "неизвестно".
func ownerFromStat(info fs.FileInfo) (gid, uid int) {
	return -1, -1
}

// blocksFromStat возвращает количество блоков размером 1024 байта,
// занимаемых файлом. Для платформ без syscall.Stat_t
// оценивается по размеру файла (округление вверх до 1 КБ).
func blocksFromStat(info fs.FileInfo) int64 {
	size := info.Size()
	if size <= 0 {
		return 0
	}
	return (size + 1023) / 1024
}
