package pcsconfig

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SetSavePrefix sets a single literal download subdirectory, or restores the
// default account directory when prefix is empty.
func (c *PCSConfig) SetSavePrefix(prefix string) error {
	if !validSavePrefix(prefix) {
		return errors.New("save_prefix 必须为跨平台有效的单个目录名")
	}
	c.SavePrefix = prefix
	return nil
}

func validSavePrefix(prefix string) bool {
	if prefix == "" {
		return true
	}
	// Apply Windows restrictions on all platforms so the config is portable.
	if !utf8.ValidString(prefix) || strings.TrimSpace(prefix) != prefix || strings.HasSuffix(prefix, ".") || strings.ContainsAny(prefix, `/\<>:"|?*`) || strings.ContainsFunc(prefix, unicode.IsControl) {
		return false
	}
	base, _, _ := strings.Cut(prefix, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		switch base[3:] {
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
			return false
		}
	}
	return true
}
