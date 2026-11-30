package crypto

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"hash"
	"math/big"

	"github.com/xxhizors/rel/pkg/lib"
)

type CryptoService struct{}

func NewCryptoService() *CryptoService {
	return &CryptoService{}
}

func (c *CryptoService) Encrypt(ctx lib.CustomContext, data []byte, algorithm EncryptionAlgorithm, key []byte, iv []byte) ([]byte, lib.CustomError) {
	switch algorithm {
	case AES256GCM, AES128GCM:
		if customErr := rejectIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.encryptAESGCM(ctx, data, key, algorithm == AES256GCM)
	case AES256CBC, AES128CBC:
		if customErr := rejectIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.encryptAESCBC(ctx, data, key, algorithm == AES256CBC)
	case AES256CBCIV:
		if customErr := requireIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.encryptAESCBCIV(ctx, data, key, algorithm == AES256CBCIV, iv)
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported encryption algorithm: %s", algorithm))
	}
}

func (c *CryptoService) Decrypt(ctx lib.CustomContext, encryptedData []byte, algorithm EncryptionAlgorithm, key []byte, iv []byte) ([]byte, lib.CustomError) {
	switch algorithm {
	case AES256GCM, AES128GCM:
		if customErr := rejectIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.decryptAESGCM(ctx, encryptedData, key, algorithm == AES256GCM)
	case AES256CBC, AES128CBC:
		if customErr := rejectIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.decryptAESCBC(ctx, encryptedData, key, algorithm == AES256CBC)
	case AES256CBCIV:
		if customErr := requireIVForAlgorithm(ctx, algorithm, iv); customErr.IsNotEmpty() {
			return nil, customErr
		}
		return c.decryptAESCBCIV(ctx, encryptedData, key, algorithm == AES256CBCIV, iv)
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported decryption algorithm: %s", algorithm))
	}
}

// rejectIVForAlgorithm returns an error when iv is set for algorithms that embed nonce/IV in ciphertext.
func rejectIVForAlgorithm(ctx lib.CustomContext, algorithm EncryptionAlgorithm, iv []byte) lib.CustomError {
	if len(iv) == 0 {
		return lib.EmptyCustomError()
	}
	return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest,
		fmt.Sprintf("iv must be nil for %s: nonce/IV is generated and prepended to ciphertext", algorithm))
}

// requireIVForAlgorithm returns an error when iv is missing or wrong-sized for caller-supplied IV modes.
func requireIVForAlgorithm(ctx lib.CustomContext, algorithm EncryptionAlgorithm, iv []byte) lib.CustomError {
	if len(iv) != aes.BlockSize {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest,
			fmt.Sprintf("iv must be exactly %d bytes for %s", aes.BlockSize, algorithm))
	}
	return lib.EmptyCustomError()
}

func (c *CryptoService) EncryptWithRSA(ctx lib.CustomContext, data []byte, publicKey *RSAPublicKey) ([]byte, lib.CustomError) {
	pk, err := unwrapRSAPublicKey(publicKey)
	if err != nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, err.Error())
	}

	maxSize := (pk.N.BitLen() / 8) - 66
	if len(data) > maxSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("data too large for RSA key size: max %d bytes", maxSize))
	}

	encrypted, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pk, data, nil)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("RSA encryption failed: %w", err))
	}

	return encrypted, lib.EmptyCustomError()
}

// DecryptWithRSA decrypts data using RSA-OAEP with the private key
func (c *CryptoService) DecryptWithRSA(ctx lib.CustomContext, encryptedData []byte, privateKey *RSAPrivateKey) ([]byte, lib.CustomError) {
	pk, err := unwrapRSAPrivateKey(privateKey)
	if err != nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, err.Error())
	}

	decrypted, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, pk, encryptedData, nil)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("RSA decryption failed: %w", err))
	}

	return decrypted, lib.EmptyCustomError()
}

// Sign signs data using the specified algorithm and private key
func (c *CryptoService) Sign(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, privateKey interface{}) ([]byte, lib.CustomError) {
	switch algorithm {
	case RSAPSS256, RSAPSS384, RSAPSS512, RSAPKCS1SHA256, RSAPKCS1SHA384, RSAPKCS1SHA512:
		var rsaKey *RSAPrivateKey
		switch k := privateKey.(type) {
		case *RSAPrivateKey:
			rsaKey = k
		default:
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "private key must be *crypto.RSAPrivateKey for RSA algorithms")
		}
		return c.SignWithRSA(ctx, data, algorithm, rsaKey)
	case ECDSAP256, ECDSAP384, ECDSAP521:
		ecdsaKey, ok := privateKey.(*ecdsa.PrivateKey)
		if !ok {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "private key must be *ecdsa.PrivateKey for ECDSA algorithms")
		}
		return c.signECDSA(ctx, data, algorithm, ecdsaKey)
	case HMACSHA256, HMACSHA384, HMACSHA512:
		secretKey, ok := privateKey.([]byte)
		if !ok {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "private key must be []byte for HMAC algorithms")
		}
		return c.SignWithHMAC(ctx, data, algorithm, secretKey)
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported signing algorithm: %s", algorithm))
	}
}

// Verify verifies a signature using the specified algorithm and public key
func (c *CryptoService) Verify(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, publicKey interface{}) (bool, lib.CustomError) {
	switch algorithm {
	case RSAPSS256, RSAPSS384, RSAPSS512, RSAPKCS1SHA256, RSAPKCS1SHA384, RSAPKCS1SHA512:
		var rsaKey *RSAPublicKey
		switch k := publicKey.(type) {
		case *RSAPublicKey:
			rsaKey = k
		default:
			return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "public key must be *crypto.RSAPublicKey for RSA algorithms")
		}
		return c.VerifyWithRSA(ctx, data, signature, algorithm, rsaKey)
	case ECDSAP256, ECDSAP384, ECDSAP521:
		ecdsaKey, ok := publicKey.(*ecdsa.PublicKey)
		if !ok {
			return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "public key must be *ecdsa.PublicKey for ECDSA algorithms")
		}
		return c.verifyECDSA(ctx, data, signature, algorithm, ecdsaKey)
	case HMACSHA256, HMACSHA384, HMACSHA512:
		secretKey, ok := publicKey.([]byte)
		if !ok {
			return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "public key must be []byte for HMAC algorithms")
		}
		return c.VerifyWithHMAC(ctx, data, signature, algorithm, secretKey)
	default:
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported verification algorithm: %s", algorithm))
	}
}

// SignWithRSA signs data using RSA with the private key
func (c *CryptoService) SignWithRSA(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, privateKey *RSAPrivateKey) ([]byte, lib.CustomError) {
	pk, unwrapErr := unwrapRSAPrivateKey(privateKey)
	if unwrapErr != nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, unwrapErr.Error())
	}

	var hashFunc crypto.Hash
	var opts crypto.SignerOpts

	switch algorithm {
	case RSAPSS256:
		hashFunc = crypto.SHA256
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	case RSAPSS384:
		hashFunc = crypto.SHA384
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA384}
	case RSAPSS512:
		hashFunc = crypto.SHA512
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA512}
	case RSAPKCS1SHA256:
		hashFunc = crypto.SHA256
		opts = crypto.SHA256
	case RSAPKCS1SHA384:
		hashFunc = crypto.SHA384
		opts = crypto.SHA384
	case RSAPKCS1SHA512:
		hashFunc = crypto.SHA512
		opts = crypto.SHA512
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported RSA signing algorithm: %s", algorithm))
	}

	hasher := hashFunc.New()
	hasher.Write(data)
	hashed := hasher.Sum(nil)

	var signature []byte
	var err error

	switch algorithm {
	case RSAPSS256, RSAPSS384, RSAPSS512:
		signature, err = rsa.SignPSS(rand.Reader, pk, hashFunc, hashed, opts.(*rsa.PSSOptions))
		if err != nil {
			return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("RSA PSS signing failed: %w", err))
		}
	case RSAPKCS1SHA256, RSAPKCS1SHA384, RSAPKCS1SHA512:
		signature, err = rsa.SignPKCS1v15(rand.Reader, pk, hashFunc, hashed)
		if err != nil {
			return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("RSA PKCS1 signing failed: %w", err))
		}
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported RSA signing algorithm: %s", algorithm))
	}

	return signature, lib.EmptyCustomError()
}

// VerifyWithRSA verifies a signature using RSA with the public key
func (c *CryptoService) VerifyWithRSA(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, publicKey *RSAPublicKey) (bool, lib.CustomError) {
	pk, unwrapErr := unwrapRSAPublicKey(publicKey)
	if unwrapErr != nil {
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, unwrapErr.Error())
	}

	var hashFunc crypto.Hash
	var opts crypto.SignerOpts

	switch algorithm {
	case RSAPSS256:
		hashFunc = crypto.SHA256
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	case RSAPSS384:
		hashFunc = crypto.SHA384
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA384}
	case RSAPSS512:
		hashFunc = crypto.SHA512
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA512}
	case RSAPKCS1SHA256:
		hashFunc = crypto.SHA256
		opts = crypto.SHA256
	case RSAPKCS1SHA384:
		hashFunc = crypto.SHA384
		opts = crypto.SHA384
	case RSAPKCS1SHA512:
		hashFunc = crypto.SHA512
		opts = crypto.SHA512
	default:
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported RSA verification algorithm: %s", algorithm))
	}

	hasher := hashFunc.New()
	hasher.Write(data)
	hashed := hasher.Sum(nil)

	var err error

	switch algorithm {
	case RSAPSS256, RSAPSS384, RSAPSS512:
		err = rsa.VerifyPSS(pk, hashFunc, hashed, signature, opts.(*rsa.PSSOptions))
		if err != nil {
			return false, lib.EmptyCustomError()
		}
	case RSAPKCS1SHA256, RSAPKCS1SHA384, RSAPKCS1SHA512:
		err = rsa.VerifyPKCS1v15(pk, hashFunc, hashed, signature)
		if err != nil {
			return false, lib.EmptyCustomError()
		}
	default:
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported RSA verification algorithm: %s", algorithm))
	}

	return true, lib.EmptyCustomError()
}

// SignWithHMAC signs data using HMAC with the secret key
func (c *CryptoService) SignWithHMAC(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, secretKey []byte) ([]byte, lib.CustomError) {
	if len(secretKey) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "secret key cannot be empty")
	}

	var hashFunc func() hash.Hash
	switch algorithm {
	case HMACSHA256:
		hashFunc = sha256.New
	case HMACSHA384:
		hashFunc = sha512.New384
	case HMACSHA512:
		hashFunc = sha512.New
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported HMAC algorithm: %s", algorithm))
	}

	mac := hmac.New(hashFunc, secretKey)
	mac.Write(data)
	return mac.Sum(nil), lib.EmptyCustomError()
}

// VerifyWithHMAC verifies an HMAC signature
func (c *CryptoService) VerifyWithHMAC(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, secretKey []byte) (bool, lib.CustomError) {
	expectedSignature, customErr := c.SignWithHMAC(ctx, data, algorithm, secretKey)
	if customErr.IsNotEmpty() {
		return false, customErr
	}

	return hmac.Equal(expectedSignature, signature), lib.EmptyCustomError()
}

// Hash computes a hash of the data using the specified algorithm
func (c *CryptoService) Hash(ctx lib.CustomContext, data []byte, algorithm HashAlgorithm) ([]byte, lib.CustomError) {
	var hasher hash.Hash
	switch algorithm {
	case SHA256:
		hasher = sha256.New()
	case SHA384:
		hasher = sha512.New384()
	case SHA512:
		hasher = sha512.New()
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported hash algorithm: %s", algorithm))
	}

	hasher.Write(data)
	return hasher.Sum(nil), lib.EmptyCustomError()
}

// GenerateAESKey generates a random AES key of the specified size (128, 192, or 256 bits)
func (c *CryptoService) GenerateAESKey(ctx lib.CustomContext, keySize int) ([]byte, lib.CustomError) {
	if keySize != 128 && keySize != 192 && keySize != 256 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "key size must be 128, 192, or 256 bits")
	}

	key := make([]byte, keySize/8)
	_, err := rand.Read(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to generate AES key: %w", err))
	}

	return key, lib.EmptyCustomError()
}

// GenerateRSAKeyPair generates an RSA key pair of the specified size (2048, 3072, or 4096 bits)
func (c *CryptoService) GenerateRSAKeyPair(ctx lib.CustomContext, keySize int) (*KeyPair, lib.CustomError) {
	if keySize != 2048 && keySize != 3072 && keySize != 4096 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "key size must be 2048, 3072, or 4096 bits")
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, keySize)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to generate RSA key pair: %w", err))
	}

	privateKeyDER := x509.MarshalPKCS1PrivateKey(privateKey)
	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to marshal public key: %w", err))
	}

	return &KeyPair{
		PrivateKey: privateKeyDER,
		PublicKey:  publicKeyDER,
	}, lib.EmptyCustomError()
}

// GenerateECDSAKeyPair generates an ECDSA key pair for the specified curve (P256, P384, or P521)
func (c *CryptoService) GenerateECDSAKeyPair(ctx lib.CustomContext, curve string) (*KeyPair, lib.CustomError) {
	var curveFunc elliptic.Curve
	switch curve {
	case "P256":
		curveFunc = elliptic.P256()
	case "P384":
		curveFunc = elliptic.P384()
	case "P521":
		curveFunc = elliptic.P521()
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "curve must be P256, P384, or P521")
	}

	privateKey, err := ecdsa.GenerateKey(curveFunc, rand.Reader)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to generate ECDSA key pair: %w", err))
	}

	privateKeyDER, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to marshal private key: %w", err))
	}

	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to marshal public key: %w", err))
	}

	return &KeyPair{
		PrivateKey: privateKeyDER,
		PublicKey:  publicKeyDER,
	}, lib.EmptyCustomError()
}

// ParseRSAPrivateKey parses an RSA private key from PEM or DER format
func (c *CryptoService) ParseRSAPrivateKey(ctx lib.CustomContext, keyData []byte, format string) (*RSAPrivateKey, lib.CustomError) {
	var key *rsa.PrivateKey
	var err error

	switch format {
	case "PEM":
		block, _ := pem.Decode(keyData)
		if block == nil {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "failed to decode PEM block")
		}

		// Try PKCS1 first
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			// Try PKCS8
			parsedKey, parseErr := x509.ParsePKCS8PrivateKey(block.Bytes)
			if parseErr != nil {
				return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to parse private key: %w", err))
			}
			var ok bool
			key, ok = parsedKey.(*rsa.PrivateKey)
			if !ok {
				return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "private key is not an RSA key")
			}
		}
	case "DER":
		// Try PKCS1 first
		key, err = x509.ParsePKCS1PrivateKey(keyData)
		if err != nil {
			// Try PKCS8
			parsedKey, parseErr := x509.ParsePKCS8PrivateKey(keyData)
			if parseErr != nil {
				return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to parse private key: %w", err))
			}
			var ok bool
			key, ok = parsedKey.(*rsa.PrivateKey)
			if !ok {
				return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "private key is not an RSA key")
			}
		}
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "format must be PEM or DER")
	}

	return &RSAPrivateKey{key: key}, lib.EmptyCustomError()
}

// ParseRSAPublicKey parses an RSA public key from PEM or DER format
func (c *CryptoService) ParseRSAPublicKey(ctx lib.CustomContext, keyData []byte, format string) (*RSAPublicKey, lib.CustomError) {
	var key *rsa.PublicKey

	switch format {
	case "PEM":
		block, _ := pem.Decode(keyData)
		if block == nil {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "failed to decode PEM block")
		}

		pub, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to parse public key: %w", err))
		}

		var ok bool
		key, ok = pub.(*rsa.PublicKey)
		if !ok {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "public key is not an RSA key")
		}
	case "DER":
		pub, err := x509.ParsePKIXPublicKey(keyData)
		if err != nil {
			return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to parse public key: %w", err))
		}

		var ok bool
		key, ok = pub.(*rsa.PublicKey)
		if !ok {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "public key is not an RSA key")
		}
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "format must be PEM or DER")
	}

	return &RSAPublicKey{key: key}, lib.EmptyCustomError()
}

// ExportRSAPrivateKey exports an RSA private key to PEM or DER format
func (c *CryptoService) ExportRSAPrivateKey(ctx lib.CustomContext, privateKey *RSAPrivateKey, format string) ([]byte, lib.CustomError) {
	pk, err := unwrapRSAPrivateKey(privateKey)
	if err != nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, err.Error())
	}

	switch format {
	case "PEM":
		privateKeyDER := x509.MarshalPKCS1PrivateKey(pk)
		block := &pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: privateKeyDER,
		}
		return pem.EncodeToMemory(block), lib.EmptyCustomError()
	case "DER":
		return x509.MarshalPKCS1PrivateKey(pk), lib.EmptyCustomError()
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "format must be PEM or DER")
	}
}

// ExportRSAPublicKey exports an RSA public key to PEM or DER format
func (c *CryptoService) ExportRSAPublicKey(ctx lib.CustomContext, publicKey *RSAPublicKey, format string) ([]byte, lib.CustomError) {
	pk, err := unwrapRSAPublicKey(publicKey)
	if err != nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, err.Error())
	}

	publicKeyDER, err := x509.MarshalPKIXPublicKey(pk)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to marshal public key: %w", err))
	}

	switch format {
	case "PEM":
		block := &pem.Block{
			Type:  "PUBLIC KEY",
			Bytes: publicKeyDER,
		}
		return pem.EncodeToMemory(block), lib.EmptyCustomError()
	case "DER":
		return publicKeyDER, lib.EmptyCustomError()
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "format must be PEM or DER")
	}
}

// encryptAESGCM encrypts data using AES-GCM
func (c *CryptoService) encryptAESGCM(ctx lib.CustomContext, data []byte, key []byte, is256 bool) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-GCM", expectedKeySize, expectedKeySize*8))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create GCM: %w", err))
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to generate nonce: %w", err))
	}

	ciphertext := gcm.Seal(nonce, nonce, data, nil)
	return ciphertext, lib.EmptyCustomError()
}

// decryptAESGCM decrypts data using AES-GCM
func (c *CryptoService) decryptAESGCM(ctx lib.CustomContext, encryptedData []byte, key []byte, is256 bool) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-GCM", expectedKeySize, expectedKeySize*8))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create GCM: %w", err))
	}

	nonceSize := gcm.NonceSize()
	if len(encryptedData) < nonceSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "encrypted data too short")
	}

	nonce, ciphertext := encryptedData[:nonceSize], encryptedData[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("decryption failed: %w", err))
	}

	return plaintext, lib.EmptyCustomError()
}

// encryptAESCBC encrypts data using AES-CBC
func (c *CryptoService) encryptAESCBC(ctx lib.CustomContext, data []byte, key []byte, is256 bool) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-CBC", expectedKeySize, expectedKeySize*8))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}

	// PKCS7 padding
	padding := aes.BlockSize - len(data)%aes.BlockSize
	paddedData := make([]byte, len(data)+padding)
	copy(paddedData, data)
	for i := len(data); i < len(paddedData); i++ {
		paddedData[i] = byte(padding)
	}

	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to generate IV: %w", err))
	}

	mode := cipher.NewCBCEncrypter(block, iv)
	ciphertext := make([]byte, len(paddedData))
	mode.CryptBlocks(ciphertext, paddedData)

	// Prepend IV to ciphertext
	result := append(iv, ciphertext...)
	return result, lib.EmptyCustomError()
}

// decryptAESCBC decrypts data using AES-CBC
func (c *CryptoService) decryptAESCBC(ctx lib.CustomContext, encryptedData []byte, key []byte, is256 bool) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-CBC", expectedKeySize, expectedKeySize*8))
	}

	if len(encryptedData) < aes.BlockSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "encrypted data too short")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}

	iv := encryptedData[:aes.BlockSize]
	ciphertext := encryptedData[aes.BlockSize:]

	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "ciphertext is not a multiple of block size")
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plaintext := make([]byte, len(ciphertext))
	mode.CryptBlocks(plaintext, ciphertext)

	// Remove PKCS7 padding
	padding := int(plaintext[len(plaintext)-1])
	if padding > aes.BlockSize || padding == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "invalid padding")
	}

	return plaintext[:len(plaintext)-padding], lib.EmptyCustomError()
}

// encryptAESCBC encrypts data using AES-CBC
func (c *CryptoService) encryptAESCBCIV(ctx lib.CustomContext, data []byte, key []byte, is256 bool, iv []byte) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-CBC", expectedKeySize, expectedKeySize*8))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}
	padding := aes.BlockSize - len(data)%aes.BlockSize
	paddedData := make([]byte, len(data)+padding)
	copy(paddedData, data)
	for i := len(data); i < len(paddedData); i++ {
		paddedData[i] = byte(padding)
	}

	mode := cipher.NewCBCEncrypter(block, iv)
	ciphertext := make([]byte, len(paddedData))
	mode.CryptBlocks(ciphertext, paddedData)

	return ciphertext, lib.EmptyCustomError()
}

func (c *CryptoService) decryptAESCBCIV(ctx lib.CustomContext, encryptedData []byte, key []byte, is256 bool, iv []byte) ([]byte, lib.CustomError) {
	expectedKeySize := 32 // 256 bits
	if !is256 {
		expectedKeySize = 16 // 128 bits
	}

	if len(key) != expectedKeySize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("key size must be %d bytes for AES-%d-CBC", expectedKeySize, expectedKeySize*8))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create cipher: %w", err))
	}

	if len(iv) != aes.BlockSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("IV must be exactly %d bytes", aes.BlockSize))
	}

	if len(encryptedData) < aes.BlockSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "encrypted data too short")
	}

	if len(encryptedData)%aes.BlockSize != 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "ciphertext is not a multiple of block size")
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plaintext := make([]byte, len(encryptedData))

	mode.CryptBlocks(plaintext, encryptedData)

	length := len(plaintext)
	if length == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInternalServerError, "decrypted data is empty")
	}

	paddingLen := int(plaintext[length-1])

	if paddingLen == 0 || paddingLen > aes.BlockSize {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "invalid padding")
	}

	for i := 0; i < paddingLen; i++ {
		if plaintext[length-1-i] != byte(paddingLen) {
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "invalid padding")
		}
	}

	return plaintext[:length-paddingLen], lib.EmptyCustomError()
}

// signECDSA signs data using ECDSA
func (c *CryptoService) signECDSA(ctx lib.CustomContext, data []byte, algorithm SigningAlgorithm, privateKey *ecdsa.PrivateKey) ([]byte, lib.CustomError) {
	var hashFunc crypto.Hash
	switch algorithm {
	case ECDSAP256:
		hashFunc = crypto.SHA256
	case ECDSAP384:
		hashFunc = crypto.SHA384
	case ECDSAP521:
		hashFunc = crypto.SHA512
	default:
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported ECDSA algorithm: %s", algorithm))
	}

	hasher := hashFunc.New()
	hasher.Write(data)
	hashed := hasher.Sum(nil)

	r, s, err := ecdsa.Sign(rand.Reader, privateKey, hashed)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("ECDSA signing failed: %w", err))
	}

	// Encode r and s as ASN.1 DER
	signature := append(r.Bytes(), s.Bytes()...)
	return signature, lib.EmptyCustomError()
}

// verifyECDSA verifies an ECDSA signature
func (c *CryptoService) verifyECDSA(ctx lib.CustomContext, data []byte, signature []byte, algorithm SigningAlgorithm, publicKey *ecdsa.PublicKey) (bool, lib.CustomError) {
	var hashFunc crypto.Hash
	switch algorithm {
	case ECDSAP256:
		hashFunc = crypto.SHA256
	case ECDSAP384:
		hashFunc = crypto.SHA384
	case ECDSAP521:
		hashFunc = crypto.SHA512
	default:
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("unsupported ECDSA algorithm: %s", algorithm))
	}

	hasher := hashFunc.New()
	hasher.Write(data)
	hashed := hasher.Sum(nil)

	// Decode r and s from signature
	sigLen := len(signature)
	if sigLen%2 != 0 {
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "invalid signature length")
	}

	halfLen := sigLen / 2
	r := new(big.Int).SetBytes(signature[:halfLen])
	s := new(big.Int).SetBytes(signature[halfLen:])

	valid := ecdsa.Verify(publicKey, hashed, r, s)
	return valid, lib.EmptyCustomError()
}

func unwrapRSAPrivateKey(k *RSAPrivateKey) (*rsa.PrivateKey, error) {
	if k == nil || k.key == nil {
		return nil, fmt.Errorf("RSA private key cannot be nil")
	}
	pk, ok := k.key.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("invalid RSA private key type")
	}
	return pk, nil
}

// unwrapRSAPublicKey returns the standard library *rsa.PublicKey from the opaque type.
func unwrapRSAPublicKey(k *RSAPublicKey) (*rsa.PublicKey, error) {
	if k == nil || k.key == nil {
		return nil, fmt.Errorf("RSA public key cannot be nil")
	}
	pk, ok := k.key.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("invalid RSA public key type")
	}
	return pk, nil
}
