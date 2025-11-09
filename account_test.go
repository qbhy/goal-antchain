package antchain

import (
	"encoding/hex"
	"testing"

	gethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/goal-web/supports/utils"
)

// 校验 hex 字符串长度是否符合预期
func assertHexLen(t *testing.T, name, s string, want int) {
	t.Helper()
	if len(s) != want {
		t.Fatalf("%s length = %d, want %d", name, len(s), want)
	}
	if _, err := hex.DecodeString(s); err != nil {
		t.Fatalf("%s is not valid hex: %v", name, err)
	}
}

func TestCreateAccountGeneratesValidKeys(t *testing.T) {
	acc, err := CreateLocalAccount(utils.RandStr(4))
	if err != nil {
		t.Fatalf("CreateAccount error: %v", err)
	}

	// 私钥 32 字节 => 64 hex
	assertHexLen(t, "PrivateKey", acc.PrivateKey, 64)
	// 公钥 64 字节（非压缩去掉前缀）=> 128 hex
	assertHexLen(t, "PublicKey", acc.PublicKey, 128)
	// 地址 20 字节 => 40 hex
	assertHexLen(t, "Address", acc.Address, 40)

	// 私钥可被正确解析为 ECDSA
	if _, err := gethcrypto.HexToECDSA(acc.PrivateKey); err != nil {
		t.Fatalf("private key parse failed: %v", err)
	}

	t.Logf("Generated Address: %s", acc.Address)
}

func TestFromPrivateKeyConsistency(t *testing.T) {
	acc, err := CreateLocalAccount(utils.RandStr(4))
	if err != nil {
		t.Fatalf("CreateAccount error: %v", err)
	}

	restored, err := FromPrivateKey(acc.PrivateKey)
	if err != nil {
		t.Fatalf("FromPrivateKey error: %v", err)
	}

	if acc.Address != restored.Address {
		t.Fatalf("address mismatch: generated %s restored %s", acc.Address, restored.Address)
	}

	if acc.PublicKey != restored.PublicKey {
		t.Fatalf("public key mismatch")
	}
}
