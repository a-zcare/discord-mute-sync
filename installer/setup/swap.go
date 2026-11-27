package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func swap(active, replacement, backup string) error {
	if _, err := os.Lstat(backup); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("backup path already exists or is inaccessible: %s", backup)
	}
	if err := os.Rename(active, backup); err != nil {
		return err
	}
	if err := os.Rename(replacement, active); err != nil {
		if restore := os.Rename(backup, active); restore != nil {
			return errors.Join(err, fmt.Errorf("restore the preserved build at %s: %w", backup, restore))
		}
		return err
	}
	return nil
}

func newerVersion(left, right string) bool {
	a, b := strings.Split(left, "."), strings.Split(right, ".")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
