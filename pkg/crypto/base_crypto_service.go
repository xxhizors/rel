package crypto

import (
	"github.com/xxhizors/rel/pkg/lib"
)

type EncryptionAlgorithm string

const (
	// AES256GCM uses AES-256 in GCM mode
	AES256GCM   EncryptionAlgorithm = "AES-256-GCM"
	AES128GCM   EncryptionAlgorithm = "AES-128-GCM"
	AES256CBC   EncryptionAlgorithm = "AES-256-CBC"
	AES128CBC   EncryptionAlgorithm = "AES-128-CBC"
	AES256CBCIV EncryptionAlgorithm = "AES-256-CBC-IV"
	RSAOAEP     EncryptionAlgorithm = "RSA-OAEP"
)

type SigningAlgorithm string

const (
	// RSAPSS256 uses RSA-PSS with SHA-256
	RSAPSS256      SigningAlgorithm = "RSA-PSS-256"
	RSAPSS384      SigningAlgorithm = "RSA-PSS-384"
	RSAPSS512      SigningAlgorithm = "RSA-PSS-512"
	RSAPKCS1SHA256 SigningAlgorithm = "RSA-PKCS1-SHA256"
	RSAPKCS1SHA384 SigningAlgorithm = "RSA-PKCS1-SHA384"
	RSAPKCS1SHA512 SigningAlgorithm = "RSA-PKCS1-SHA512"
	ECDSAP256      SigningAlgorithm = "ECDSA-P256"
	ECDSAP384      SigningAlgorithm = "ECDSA-P384"
	ECDSAP521      SigningAlgorithm = "ECDSA-P521"

	// HMACSHA256 uses HMAC with SHA-256
	HMACSHA256 SigningAlgorithm = "HMAC-SHA256"
	HMACSHA384 SigningAlgorithm = "HMAC-SHA384"
	HMACSHA512 SigningAlgorithm = "HMAC-SHA512"
)

type HashAlgorithm string

const (
	// SHA256 uses SHA-256
	SHA256 HashAlgorithm = "SHA256"
	SHA384 HashAlgorithm = "SHA384"
	SHA512 HashAlgorithm = "SHA512"
)

type KeyPair struct {
	PrivateKey []byte
	PublicKey  []byte
}

type RSAPrivateKey struct {
	key any
}
type RSAPublicKey struct {
	key any
}
type BaseCryptoService interface {
	Encrypt(ctx lib.CustomContext, data []byte, algorithm EncryptionAlgorithm, key []byte, iv []byte) ([]byte, lib.CustomError)

	Decrypt(ctx lib.CustomContext, encryptedData []byte, algorithm EncryptionAlgorithm, key []byte, iv []byte) ([]byte, lib.CustomError)

	EncryptWithRSA(ctx lib.CustomContext, data []byte, publicKey *RSAPublicKey) ([]byte, lib.CustomError)

	DecryptWithRSA(ctx lib.CustomContext, encryptedData []byte, privateKey *RSAPrivateKey) ([]byte, lib.CustomError)

	Sign(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, privateKey interface{}) ([]byte, lib.CustomError)

	Verify(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, publicKey interface{}) (bool, lib.CustomError)

	SignWithRSA(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, privateKey *RSAPrivateKey) ([]byte, lib.CustomError)

	VerifyWithRSA(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, publicKey *RSAPublicKey) (bool, lib.CustomError)

	SignWithHMAC(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, secretKey []byte) ([]byte, lib.CustomError)

	VerifyWithHMAC(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, secretKey []byte) (bool, lib.CustomError)

	Hash(ctx lib.CustomContext, data []byte, algorithm HashAlgorithm) ([]byte, lib.CustomError)

	GenerateAESKey(ctx lib.CustomContext, keySize int) ([]byte, lib.CustomError)

	GenerateRSAKeyPair(ctx lib.CustomContext, keySize int) (*KeyPair, lib.CustomError)

	GenerateECDSAKeyPair(ctx lib.CustomContext, curve string) (*KeyPair, lib.CustomError)

	ParseRSAPrivateKey(ctx lib.CustomContext, keyData []byte, format string) (*RSAPrivateKey, lib.CustomError)

	ParseRSAPublicKey(ctx lib.CustomContext, keyData []byte, format string) (*RSAPublicKey, lib.CustomError)

	ExportRSAPrivateKey(ctx lib.CustomContext, privateKey *RSAPrivateKey, format string) ([]byte, lib.CustomError)

	ExportRSAPublicKey(ctx lib.CustomContext, publicKey *RSAPublicKey, format string) ([]byte, lib.CustomError)
}
