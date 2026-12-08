package pcsconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetSavePrefix(t *testing.T) {
	for _, prefix := range []string{"", "网盘 文件", "Archive.v1", ".hidden", "COM10", "{{.BDUSS}}"} {
		var cfg PCSConfig
		if err := cfg.SetSavePrefix(prefix); err != nil || cfg.SavePrefix != prefix {
			t.Errorf("SetSavePrefix(%q) = %v, stored %q", prefix, err, cfg.SavePrefix)
		}
	}
	for _, prefix := range []string{
		".", "..", "../outside", "a/b", `a\b`, "/root", `\root`, `D:\dir`, "C:name", `\\host\share`,
		"with<", "with>", `with"`, "with|", "with?", "with*", "trail.", "trail ", " leading", " ",
		"null\x00", "nl\n", "bad\xff", "NUL.txt", "CON", "con .log", "ConIN$", "PRN", "AUX",
		"lpt9", "LPT¹.txt", "COM³", "com0", "conout$.txt",
	} {
		cfg := PCSConfig{SavePrefix: "previous"}
		if err := cfg.SetSavePrefix(prefix); err == nil || cfg.SavePrefix != "previous" {
			t.Errorf("SetSavePrefix(%q) = %v, changed value to %q", prefix, err, cfg.SavePrefix)
		}
	}
}

func TestGetSavePathUsesLiteralPrefixOrAccountDirectory(t *testing.T) {
	cfg := PCSConfig{SaveDir: t.TempDir()}
	user := &Baidu{UID: 12, Name: "Alice", BDUSS: "never-render-this"}
	for _, tc := range []struct{ prefix, want string }{
		{"", "12_Alice"},
		{"archive", "archive"},
		{"{{.BDUSS}}", "{{.BDUSS}}"},
		{"../outside", "12_Alice"},
	} {
		cfg.SavePrefix = tc.prefix
		want := filepath.Join(cfg.SaveDir, tc.want, "dir", "file.txt")
		if got := user.getSavePath(&cfg, "/dir/file.txt"); got != want {
			t.Errorf("prefix %q: GetSavePath = %q, want %q", tc.prefix, got, want)
		}
	}
}

func TestSavePrefixConfigPersistenceAndFallback(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := NewConfig(configPath)
	t.Cleanup(func() { _ = cfg.Close() })
	if err := cfg.SetSavePrefix("archive"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	cfg.InitDefaultConfig()
	if cfg.SavePrefix != "" {
		t.Fatalf("default prefix = %q", cfg.SavePrefix)
	}
	if err := cfg.loadConfigFromFile(); err != nil || cfg.SavePrefix != "archive" {
		t.Fatalf("reloaded prefix = %q, err = %v", cfg.SavePrefix, err)
	}
	if err := cfg.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`{"save_prefix":"../outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cfg.loadConfigFromFile(); err != nil || cfg.SavePrefix != "" {
		t.Fatalf("invalid on-disk prefix = %q, err = %v", cfg.SavePrefix, err)
	}
}
