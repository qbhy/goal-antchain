package antchain

import (
	"encoding/hex"
	"encoding/json"
	"errors"

	gethcrypto "github.com/ethereum/go-ethereum/crypto"
)

// Account 描述一个蚂蚁链兼容的账户（三要素：私钥、公钥、地址）
type Account struct {
	PrivateKey string // hex（不带 0x）
	PublicKey  string // 非压缩公钥 hex（不带前缀 0x04）
	Address    string // 20 字节地址 hex（不带 0x），为 keccak-256(pubkey) 末 20 字节
	Name       string
}

// CreateLocalAccount 生成新的 secp256k1 密钥对，并计算账户地址。
// 步骤：
// 1) 生成 ECDSA secp256k1 私钥/公钥；
// 2) 公钥使用非压缩格式（去掉 0x04 前缀）；
// 3) 对 64 字节公钥做 keccak-256，取末 20 字节作为地址。
// 参考：蚂蚁链账户地址生成流程 [0]
func CreateLocalAccount(name string) (*Account, error) {
	// 生成 secp256k1 私钥
	key, err := gethcrypto.GenerateKey()
	if err != nil {
		return nil, err
	}

	// 私钥 hex（不带 0x）
	privBytes := gethcrypto.FromECDSA(key)
	privHex := hex.EncodeToString(privBytes)

	// 非压缩公钥（65 字节，首字节 0x04），去掉前缀
	pubBytesWithPrefix := gethcrypto.FromECDSAPub(&key.PublicKey)
	if len(pubBytesWithPrefix) != 65 || pubBytesWithPrefix[0] != 0x04 {
		return nil, errors.New("unexpected public key format")
	}
	pubBytes := pubBytesWithPrefix[1:] // 64 字节
	pubHex := hex.EncodeToString(pubBytes)

	// 计算地址：keccak-256(pubBytes) 的后 20 字节
	hash := gethcrypto.Keccak256(pubBytes)
	addr := hash[12:]
	addrHex := hex.EncodeToString(addr)

	return &Account{
		PrivateKey: privHex,
		PublicKey:  pubHex,
		Address:    addrHex,
		Name:       name,
	}, nil
}

// MarshalJSON 将Account序列化成 json 字符串
func (a *Account) MarshalJSON() string {
	r, _ := json.Marshal(a)
	return string(r)
}

// FromPrivateKey 通过私钥 hex（不带 0x）恢复账户，并计算对应地址。
func FromPrivateKey(privHex string) (*Account, error) {
	key, err := gethcrypto.HexToECDSA(privHex)
	if err != nil {
		return nil, err
	}
	privBytes := gethcrypto.FromECDSA(key)
	privHexOut := hex.EncodeToString(privBytes)

	pubBytesWithPrefix := gethcrypto.FromECDSAPub(&key.PublicKey)
	if len(pubBytesWithPrefix) != 65 || pubBytesWithPrefix[0] != 0x04 {
		return nil, errors.New("unexpected public key format")
	}
	pubBytes := pubBytesWithPrefix[1:]
	pubHex := hex.EncodeToString(pubBytes)

	hash := gethcrypto.Keccak256(pubBytes)
	addr := hash[12:]
	addrHex := hex.EncodeToString(addr)

	return &Account{
		PrivateKey: privHexOut,
		PublicKey:  pubHex,
		Address:    addrHex,
	}, nil
}
