package utils

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"
	"webapp/config"

	"github.com/tjfoc/gmsm/sm2"
	"github.com/tjfoc/gmsm/sm4"
)

// SM2解密私钥 (hex格式，与前端公钥配对)
var sm2PrivateKeyHex = "d15a7e6a2b17c10ee7e1efc1a3f88929d50bae61ea846544b9fc9ccb953ec8da"

// SM2加密公钥 (hex格式，与前端私钥配对)
var sm2PublicKeyHex = "04ee2a796b5ae5a18d09bca2c93e882ff81e22fff7952a04caf85bd5f54cd345f08666ad7bf07cc5c3e201cd2ee1d705cc13744e06b63784e607ef66affb37e3b1"

// 缓存SM2密钥对，避免每次请求重复解析hex+大整数运算
var (
	cachedPrivKey *sm2.PrivateKey
	cachedPubKey  *sm2.PublicKey
	sm2Once       sync.Once
	sm2InitErr    error
)

func initSM2Keys() {
	sm2Once.Do(func() {
		privKeyBytes, err := hex.DecodeString(sm2PrivateKeyHex)
		if err != nil {
			sm2InitErr = errors.New("invalid SM2 private key hex: " + err.Error())
			return
		}
		cachedPrivKey = new(sm2.PrivateKey)
		cachedPrivKey.Curve = sm2.P256Sm2()
		cachedPrivKey.D = new(big.Int).SetBytes(privKeyBytes)
		cachedPrivKey.X, cachedPrivKey.Y = cachedPrivKey.Curve.ScalarBaseMult(privKeyBytes)

		pubBytes, err := hex.DecodeString(sm2PublicKeyHex)
		if err != nil {
			sm2InitErr = errors.New("invalid SM2 public key hex: " + err.Error())
			return
		}
		if len(pubBytes) != 65 || pubBytes[0] != 0x04 {
			sm2InitErr = errors.New("invalid SM2 public key format")
			return
		}
		cachedPubKey = new(sm2.PublicKey)
		cachedPubKey.Curve = sm2.P256Sm2()
		cachedPubKey.X = new(big.Int).SetBytes(pubBytes[1:33])
		cachedPubKey.Y = new(big.Int).SetBytes(pubBytes[33:65])
	})
}

// 响应体结构体，包含code、msg、data字段
type ResponseDatas struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// 简单加密函数
func Encrypt(data string) string {
	// 1. URI 组件编码
	encoded := url.QueryEscape(data)
	// 2. Base64 编码
	return base64.StdEncoding.EncodeToString([]byte(encoded))
}

// 简单解密函数
func Decrypt(data string) (string, error) {
	// 1. Base64 解码
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", fmt.Errorf("base64解码失败: %w", err)
	}
	// 2. URI 组件解码
	original, err := url.QueryUnescape(string(decoded))
	if err != nil {
		return "", fmt.Errorf("URI解码失败: %w", err)
	}
	return original, nil
}

// 加密函数SM2+SM4
// 1. ResponseDatas 是响应体结构体，包含code、msg、data字段; secret_key 是SM2解密后的SM4密钥，用于SM4加密
// 2. 根据SM4密钥加密响应体
// 3. 根据SM2公钥sm2PublicKeyHex加密SM4密钥
// 4. 返回 new_secret_key新的加密后的SM4密钥， ResponseDatas加密后的响应体
func EncryptData(resp *ResponseDatas, secret_key string) (encryptedResp string, new_secret_key string, err error) {
	// 1. 序列化响应体为JSON
	jsonData, err := config.JSON.Marshal(resp)
	if err != nil {
		return "", "", fmt.Errorf("json marshal failed: %v", err)
	}

	// 2. 解析SM4密钥 (secret_key是hex字符串，来自DecryptData的返回)
	sm4Key, err := hex.DecodeString(secret_key)
	if err != nil {
		return "", "", fmt.Errorf("invalid sm4 key hex: %v", err)
	}
	if len(sm4Key) != 16 {
		return "", "", fmt.Errorf("invalid sm4 key length: %d, expected 16", len(sm4Key))
	}

	// 3. 组合时间戳+JSON (格式: timestamp|jsonData)，PKCS7填充
	plaintext := fmt.Sprintf("%d|%s", time.Now().UnixMilli(), jsonData)
	padded := pkcs7Pads([]byte(plaintext), sm4.BlockSize)

	// 4. 生成随机IV
	iv := make([]byte, sm4.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", "", fmt.Errorf("iv generation failed: %v", err)
	}

	// 5. SM4-CBC加密 (原地)
	block, err := sm4.NewCipher(sm4Key)
	if err != nil {
		return "", "", fmt.Errorf("sm4 cipher creation failed: %v", err)
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(padded, padded)

	// 6. SM2公钥加密SM4密钥 → new_secret_key (使用响应方向的SM2公钥，与前端SM2私钥配对)
	pubKey, err := sm2PublicKey()
	if err != nil {
		return "", "", err
	}
	encKey, err := sm2.Encrypt(pubKey, sm4Key, rand.Reader, sm2.C1C3C2)
	if err != nil {
		return "", "", fmt.Errorf("sm2 encrypt sm4 key failed: %v", err)
	}
	// tjfoc输出带04前缀，去掉与前端约定一致
	if len(encKey) > 0 && encKey[0] == 0x04 {
		encKey = encKey[1:]
	}
	new_secret_key = hex.EncodeToString(encKey)

	// 7. 组合输出: ivHex:ciphertextHex (前端sm-crypto用hex解码)
	encryptedResp = hex.EncodeToString(iv) + ":" + hex.EncodeToString(padded)
	return encryptedResp, new_secret_key, nil
}

// 解密函数SM2 + SM4 混合解密
// 1. SM2私钥解密secret → 得到SM4密钥(16字节)
// 2. SM4-CBC解密data → 得到 timestamp|jsonData (data为空时跳过，支持GET请求)
// 3. encryption 是一个map[string]string，包含secret和data字段
// 4. 返回 secret_key是SM2解密后的SM4密钥，parmas是SM4解密后的JSON数据
func DecryptData(encryption map[string]string) (parmas map[string]any, secret_key string, err error) {
	secret := encryption["secret"]
	dataStr := encryption["data"]
	if secret == "" {
		return parmas, "", errors.New("missing secret field")
	}

	// 1. SM2解密secret，得到SM4密钥
	encKey, err := hex.DecodeString(secret)
	if err != nil {
		return parmas, "", errors.New("invalid secret hex: " + err.Error())
	}
	privKey, err := sm2PrivateKey()
	if err != nil {
		return parmas, "", err
	}
	// tjfoc Decrypt要求04前缀，前端输出不带04，需要补上
	dataWithPrefix := make([]byte, len(encKey)+1)
	dataWithPrefix[0] = 0x04
	copy(dataWithPrefix[1:], encKey)
	sm4Key, err := sm2.Decrypt(privKey, dataWithPrefix, sm2.C1C3C2)
	if err != nil {
		return parmas, "", errors.New("sm2 decrypt secret failed: " + err.Error())
	}
	if len(sm4Key) != 16 {
		return parmas, "", fmt.Errorf("invalid sm4 key length: %d, expected 16", len(sm4Key))
	}
	// SM4密钥转hex字符串，供整个请求链路复用 (响应加密时使用同一个密钥)
	secret_key = hex.EncodeToString(sm4Key)

	// 2. data为空时直接返回(GET请求body为空)，只返回SM4密钥供响应加密使用
	if dataStr == "" {
		return parmas, secret_key, nil
	}

	// 3. 解析data: ivHex:ciphertextHex
	idx := strings.IndexByte(dataStr, ':')
	if idx < 0 {
		return parmas, "", errors.New("invalid data format, expected ivHex:ciphertextHex")
	}
	iv, err := hex.DecodeString(dataStr[:idx])
	if err != nil {
		return parmas, "", errors.New("invalid iv hex: " + err.Error())
	}
	encrypted, err := hex.DecodeString(dataStr[idx+1:])
	if err != nil {
		return parmas, "", errors.New("invalid ciphertext hex: " + err.Error())
	}
	if len(encrypted) < 16 || len(encrypted)%16 != 0 {
		return parmas, "", errors.New("ciphertext length invalid")
	}

	// 4. SM4-CBC解密
	block, err := sm4.NewCipher(sm4Key)
	if err != nil {
		return parmas, "", errors.New("sm4 new cipher failed: " + err.Error())
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(encrypted, encrypted)

	// 5. PKCS7去填充
	unpadded, err := pkcs7Unpad(encrypted)
	if err != nil {
		return parmas, "", errors.New("pkcs7 unpad failed: " + err.Error())
	}

	// 6. 分离时间戳和JSON数据 (格式: timestamp|jsonData)
	sep := strings.IndexByte(string(unpadded), '|')
	if sep < 0 {
		return parmas, "", errors.New("invalid decrypted format, got: " + string(unpadded[:min(50, len(unpadded))]))
	}
	jsonData := string(unpadded[sep+1:])

	if err := config.JSON.Unmarshal([]byte(jsonData), &parmas); err != nil {
		return parmas, "", errors.New("json unmarshal failed: " + err.Error() + ", raw: " + jsonData[:min(100, len(jsonData))])
	}

	return parmas, secret_key, nil
}

// sm2PrivateKey 获取缓存的SM2私钥
func sm2PrivateKey() (*sm2.PrivateKey, error) {
	initSM2Keys()
	return cachedPrivKey, sm2InitErr
}

// sm2PublicKey 获取缓存的SM2公钥
func sm2PublicKey() (*sm2.PublicKey, error) {
	initSM2Keys()
	return cachedPubKey, sm2InitErr
}

// 加密函数AES
func EncryptDataAES(data string) string {
	plain := fmt.Sprintf("%d|%s", time.Now().UnixMilli(), data)
	padded := pkcs7Pad([]byte(plain))
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return ""
	}
	mode := cipher.NewCBCEncrypter(config.Block, iv)
	mode.CryptBlocks(padded, padded)
	return hex.EncodeToString(iv) + ":" + base64.StdEncoding.EncodeToString(padded)
}

// 解密函数AES
func DecryptDataAES(data string) (parmas map[string]any, err error) {
	// 分离IV和密文 (格式: iv:ciphertext)
	parts := strings.Split(data, ":")
	if len(parts) != 2 {
		return parmas, errors.New("invalid encrypted data format")
	}
	ivHex, ciphertext := parts[0], parts[1]
	// 解码IV (前端使用的是iv.toString()即Hex编码)
	iv, err := hex.DecodeString(ivHex)
	if err != nil {
		return parmas, errors.New("invalid IV format")
	}
	// 解码Base64密文
	encrypted, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return parmas, errors.New("invalid base64 ciphertext")
	}
	// 检查数据长度
	if len(encrypted) < aes.BlockSize || len(encrypted)%aes.BlockSize != 0 {
		return parmas, errors.New("ciphertext too short or not aligned to block size")
	}
	// CBC解密
	mode := cipher.NewCBCDecrypter(config.Block, iv)
	mode.CryptBlocks(encrypted, encrypted)
	// PKCS7去除填充
	unpadded, err := pkcs7Unpad(encrypted)
	if err != nil {
		return parmas, err
	}
	// 分离时间戳和实际数据（格式：timestamp|jsonData）
	decryptedParts := strings.SplitN(string(unpadded), "|", 2)
	if len(decryptedParts) != 2 {
		return parmas, errors.New("invalid decrypted data format")
	}
	// 分离原始数据
	_, jsonData := decryptedParts[0], decryptedParts[1]
	// timestampStr, jsonData := decryptedParts[0], decryptedParts[1]
	// 验证时间戳（300秒内有效）
	// if ts, err := strconv.ParseInt(timestampStr, 10, 64); err != nil || time.Since(time.UnixMilli(ts)).Abs() > 300*time.Second {
	// 	return nil, errors.New("invalid or expired timestamp")
	// }
	// 字节转json
	if err := config.JSON.Unmarshal([]byte(jsonData), &parmas); err != nil {
		return parmas, err
	}
	return parmas, nil
}

// 生成SM2 公钥与私钥对
func GetSecretKeyPair() (pubKeyHex, privKeyHex string) {
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return "", ""
	}
	// Private key hex (32 bytes = 64 hex chars)
	privHex := hex.EncodeToString(priv.D.Bytes())
	// Public key hex (04 + x + y = 65 bytes = 130 hex chars)
	// pubHex := "04" + hex.EncodeToString(priv.X.Bytes()) + hex.EncodeToString(priv.Y.Bytes())
	// Public key without 04 prefix (128 hex chars, for sm-crypto)
	pubHexNoPrefix := hex.EncodeToString(priv.X.Bytes()) + hex.EncodeToString(priv.Y.Bytes())
	return pubHexNoPrefix, privHex
}

// 加密函数SM2
func EncryptData2(data string) string {
	return ""
}

// 解密函数SM2
func DecryptData2(data string) (parmas map[string]any, err error) {
	// 解码Hex密文 (sm-crypto sm2.doEncrypt输出hex字符串，不带04前缀)
	encrypted, err := hex.DecodeString(data)
	if err != nil {
		return parmas, errors.New("invalid hex ciphertext: " + err.Error())
	}
	privKey, err := sm2PrivateKey()
	if err != nil {
		return parmas, err
	}
	// tjfoc Decrypt要求04前缀，sm-crypto输出不带04，需要补上
	dataWithPrefix := make([]byte, len(encrypted)+1)
	dataWithPrefix[0] = 0x04
	copy(dataWithPrefix[1:], encrypted)
	// SM2解密 (C1C3C2模式，对应前端sm-crypto cipherMode=1)
	decrypted, err := sm2.Decrypt(privKey, dataWithPrefix, sm2.C1C3C2)
	if err != nil {
		return parmas, errors.New("sm2 decrypt failed: " + err.Error())
	}
	// 分离时间戳和实际数据（格式：timestamp|jsonData）
	decryptedParts := strings.SplitN(string(decrypted), "|", 2)
	if len(decryptedParts) != 2 {
		return parmas, errors.New("invalid decrypted data format, got: " + string(decrypted[:min(50, len(decrypted))]))
	}
	_, jsonData := decryptedParts[0], decryptedParts[1]
	// 字节转json
	if err := config.JSON.Unmarshal([]byte(jsonData), &parmas); err != nil {
		return parmas, errors.New("json unmarshal failed: " + err.Error() + ", raw: " + jsonData[:min(100, len(jsonData))])
	}
	// fmt.Printf("SM2解密: %v\n", parmas)
	return parmas, nil
}

// 加密函数SM4
func EncryptData4(data string) string {
	plain := fmt.Sprintf("%d|%s", time.Now().UnixMilli(), data)
	padded := pkcs7Pad([]byte(plain))
	iv := make([]byte, sm4.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return ""
	}
	// SM4密钥：SECRET_KEY前16字节 (与前端 getKeyWasm().substring(0,16) 一致)
	sm4Key := []byte(config.SECRET_KEY)
	if len(sm4Key) < 16 {
		return ""
	}
	sm4Key = sm4Key[:16]
	block, err := sm4.NewCipher(sm4Key)
	if err != nil {
		return ""
	}
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(padded, padded)
	// 前端sm-crypto用hex解码，所以密文用hex编码（不是base64）
	return hex.EncodeToString(iv) + ":" + hex.EncodeToString(padded)
}

// 解密函数SM4
func DecryptData4(data string) (parmas map[string]any, err error) {
	// 分离IV和密文 (格式: ivHex:ciphertextHex)
	parts := strings.Split(data, ":")
	if len(parts) != 2 {
		return parmas, errors.New("invalid encrypted data format")
	}
	ivHex, ciphertextHex := parts[0], parts[1]
	// 解码IV (前端使用Hex编码)
	iv, err := hex.DecodeString(ivHex)
	if err != nil {
		return parmas, errors.New("invalid IV format: " + err.Error())
	}
	// 解码Hex密文 (sm-crypto默认输出Hex字符串)
	encrypted, err := hex.DecodeString(ciphertextHex)
	if err != nil {
		return parmas, errors.New("invalid hex ciphertext: " + err.Error())
	}
	// SM4密钥：SECRET_KEY前16字节 (与前端 getKeyWasm().substring(0,16) 一致)
	sm4Key := []byte(config.SECRET_KEY)
	if len(sm4Key) < 16 {
		return parmas, errors.New("secret key too short for SM4")
	}
	sm4Key = sm4Key[:16]
	// 创建SM4 cipher
	block, err := sm4.NewCipher(sm4Key)
	if err != nil {
		return parmas, errors.New("sm4 new cipher failed: " + err.Error())
	}
	// 检查数据长度 (SM4块大小为16)
	if len(encrypted) < 16 || len(encrypted)%16 != 0 {
		return parmas, errors.New("ciphertext too short or not aligned to block size")
	}
	// CBC解密
	mode := cipher.NewCBCDecrypter(block, iv)
	mode.CryptBlocks(encrypted, encrypted)
	// PKCS7去除填充 (前端必须传 padding: 'pkcs#7' 才会填充)
	unpadded, err := pkcs7Unpad(encrypted)
	if err != nil {
		return parmas, errors.New("pkcs7 unpad failed (check frontend padding: 'pkcs#7'): " + err.Error())
	}
	// 分离时间戳和实际数据（格式：timestamp|jsonData）
	decryptedParts := strings.SplitN(string(unpadded), "|", 2)
	if len(decryptedParts) != 2 {
		return parmas, errors.New("invalid decrypted data format, got: " + string(unpadded[:min(50, len(unpadded))]))
	}
	// 分离原始数据
	_, jsonData := decryptedParts[0], decryptedParts[1]
	// 字节转json
	if err := config.JSON.Unmarshal([]byte(jsonData), &parmas); err != nil {
		return parmas, errors.New("json unmarshal failed: " + err.Error() + ", raw: " + jsonData[:min(100, len(jsonData))])
	}
	// fmt.Printf("SM4解密: %v\n", parmas)
	return parmas, nil
}

// PKCS7去除填充
func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty data")
	}

	padding := int(data[len(data)-1])
	if padding < 1 || padding > aes.BlockSize {
		return nil, errors.New("invalid padding")
	}

	for i := len(data) - padding; i < len(data); i++ {
		if int(data[i]) != padding {
			return nil, errors.New("invalid padding")
		}
	}

	return data[:len(data)-padding], nil
}

// PKCS7填充
func pkcs7Pad(data []byte) []byte {
	padding := aes.BlockSize - len(data)%aes.BlockSize
	padText := make([]byte, padding)
	for i := range padText {
		padText[i] = byte(padding)
	}
	return append(data, padText...)
}

// PKCS7填充
func pkcs7Pads(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	padText := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(data, padText...)
}
