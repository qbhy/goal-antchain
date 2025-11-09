package antchain

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// parseAntchainSection 解析 env.toml 中最后一个 [antchain] 段，支持键：
// - rest_url 或 baas_rest（不区分大小写，baas_rest 会映射到 rest_url）
// - access_id
// - secret_path（可选）
func parseAntchainSection(t *testing.T, tomlPath string) Config {
	t.Helper()
	b, err := os.ReadFile(tomlPath)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", tomlPath, err)
	}
	text := string(b)
	// 找到最后一个 [antchain]
	last := strings.LastIndex(text, "[antchain]")
	if last < 0 {
		t.Fatalf("%s 未找到 [antchain] 段", tomlPath)
	}
	section := text[last:]
	// 截断到下一个段开头
	if next := strings.Index(section[1:], "["); next >= 0 {
		section = section[:next+1]
	}
	// kv 正则
	reKV := regexp.MustCompile(`(?m)^\s*([a-zA-Z0-9_\.]+)\s*=\s*(.+)$`)
	cfg := Config{}
	for _, m := range reKV.FindAllStringSubmatch(section, -1) {
		key := strings.ToLower(strings.TrimSpace(m[1]))
		val := strings.TrimSpace(m[2])
		if strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"") {
			val = strings.Trim(val, "\"")
		}
		switch key {
		case "rest_url":
			cfg.RestUrl = val
		case "baas_rest":
			// 兼容老配置键
			cfg.RestUrl = val
		case "access_id":
			cfg.AccessId = val
		case "secret_path":
			cfg.AccessSecretPath = val
		}
	}
	return cfg
}

// TestInitServiceWithRealConfig 使用真实配置初始化 SDK（不使用 mock）
func TestInitServiceWithRealConfig(t *testing.T) {
	// env.toml 位于项目根目录，当前测试在 antchain 子模块内
	tomlPath := filepath.Join("..", "env.toml")
	cfg := parseAntchainSection(t, tomlPath)

	// 如果未提供 secret_path，则默认使用 antchain/antchain-access.key（本目录）
	if cfg.AccessSecretPath == "" {
		cfg.AccessSecretPath = filepath.Join(".", "antchain-access.key")
	}

	// 基础校验
	if cfg.RestUrl == "" {
		t.Fatalf("[antchain] 未配置 rest_url 或 BaaS_Rest")
	}
	if cfg.AccessId == "" {
		t.Fatalf("[antchain] 未配置 access_id")
	}
	if _, err := os.Stat(cfg.AccessSecretPath); err != nil {
		t.Fatalf("密钥文件不存在: %s (%v)", cfg.AccessSecretPath, err)
	}

	// 初始化真实 SDK 客户端（内部会写入临时 json 配置并握手）
	svc, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("初始化 Service 失败: %v", err)
	}
	if svc == nil {
		t.Fatalf("Service 不应为 nil")
	}
}
