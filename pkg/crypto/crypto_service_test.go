package crypto

import (
	"context"
	"crypto/aes"
	"crypto/ecdsa"
	"crypto/x509"
	"testing"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCBCIV() []byte {
	iv := make([]byte, aes.BlockSize)
	copy(iv, []byte("test-iv-16bytes!"))
	return iv
}

func TestNewCryptoService(t *testing.T) {
	service := NewCryptoService()
	require.NotNil(t, service)
}

func TestCryptoService_EncryptDecrypt_AES256GCM(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")
	require.Len(t, key, 32, "AES-256 key should be 32 bytes")

	data := []byte("Hello, World! This is a test message.")

	encrypted, customErr := service.Encrypt(ctx, data, AES256GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")
	require.NotEmpty(t, encrypted, "Encrypted data should not be empty")
	assert.NotEqual(t, data, encrypted, "Encrypted data should be different from original")

	decrypted, customErr := service.Decrypt(ctx, encrypted, AES256GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Decrypt should succeed")
	assert.Equal(t, data, decrypted, "Decrypted data should match original")
}

func TestCryptoService_EncryptDecrypt_AES128GCM(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 128)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")
	require.Len(t, key, 16, "AES-128 key should be 16 bytes")

	data := []byte("Test message for AES-128-GCM")

	encrypted, customErr := service.Encrypt(ctx, data, AES128GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")

	decrypted, customErr := service.Decrypt(ctx, encrypted, AES128GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Decrypt should succeed")
	assert.Equal(t, data, decrypted, "Decrypted data should match original")
}

func TestCryptoService_EncryptDecrypt_AES256CBC(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	data := []byte("Test message for AES-256-CBC encryption")

	encrypted, customErr := service.Encrypt(ctx, data, AES256CBC, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")

	decrypted, customErr := service.Decrypt(ctx, encrypted, AES256CBC, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Decrypt should succeed")
	assert.Equal(t, data, decrypted, "Decrypted data should match original")
}

func TestCryptoService_EncryptDecrypt_AES128CBC(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 128)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	data := []byte("Test message for AES-128-CBC")

	encrypted, customErr := service.Encrypt(ctx, data, AES128CBC, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")

	decrypted, customErr := service.Decrypt(ctx, encrypted, AES128CBC, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Decrypt should succeed")
	assert.Equal(t, data, decrypted, "Decrypted data should match original")
}

func TestCryptoService_EncryptCBC_DoesNotMutateInput(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	// Slice with spare capacity: append(data, pad...) would write into this backing array.
	backing := make([]byte, 32)
	data := backing[:13]
	copy(data, []byte("Hello, World!"))
	original := append([]byte(nil), data...)

	_, customErr = service.Encrypt(ctx, data, AES256CBC, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")
	assert.Equal(t, original, data, "Encrypt must not modify the caller's data slice")
}

func TestCryptoService_EncryptDecrypt_RejectsIVForGCM(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	data := []byte("test")
	iv := testCBCIV()

	_, customErr = service.Encrypt(ctx, data, AES256GCM, key, iv)
	assert.True(t, customErr.IsNotEmpty(), "Encrypt should reject iv for GCM")

	encrypted, customErr := service.Encrypt(ctx, data, AES256GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed without iv")

	_, customErr = service.Decrypt(ctx, encrypted, AES256GCM, key, iv)
	assert.True(t, customErr.IsNotEmpty(), "Decrypt should reject iv for GCM")
}

func TestCryptoService_EncryptDecrypt_RejectsIVForCBCWithEmbeddedIV(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	data := []byte("test")
	iv := testCBCIV()

	_, customErr = service.Encrypt(ctx, data, AES256CBC, key, iv)
	assert.True(t, customErr.IsNotEmpty(), "Encrypt should reject iv for CBC with embedded IV")
}

func TestCryptoService_EncryptDecrypt_WrongKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	wrongKey, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")

	data := []byte("Test message")

	encrypted, customErr := service.Encrypt(ctx, data, AES256GCM, key, nil)
	require.False(t, customErr.IsNotEmpty(), "Encrypt should succeed")

	_, customErr = service.Decrypt(ctx, encrypted, AES256GCM, wrongKey, nil)
	assert.True(t, customErr.IsNotEmpty(), "Decrypt should fail with wrong key")
}

func TestCryptoService_EncryptDecrypt_InvalidKeySize(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	invalidKey := []byte("too short")
	data := []byte("Test message")

	_, customErr := service.Encrypt(ctx, data, AES256GCM, invalidKey, nil)
	assert.True(t, customErr.IsNotEmpty(), "Encrypt should fail with invalid key size")
}

func TestCryptoService_EncryptWithRSA_DecryptWithRSA(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	data := []byte("Test message for RSA encryption")

	encrypted, customErr := service.EncryptWithRSA(ctx, data, publicKey)
	require.False(t, customErr.IsNotEmpty(), "EncryptWithRSA should succeed")
	require.NotEmpty(t, encrypted, "Encrypted data should not be empty")

	decrypted, customErr := service.DecryptWithRSA(ctx, encrypted, privateKey)
	require.False(t, customErr.IsNotEmpty(), "DecryptWithRSA should succeed")
	assert.Equal(t, data, decrypted, "Decrypted data should match original")
}

func TestCryptoService_EncryptWithRSA_DataTooLarge(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	// Create data that's too large for RSA-2048 (max ~190 bytes)
	largeData := make([]byte, 300)
	for i := range largeData {
		largeData[i] = byte(i % 256)
	}

	_, customErr = service.EncryptWithRSA(ctx, largeData, publicKey)
	assert.True(t, customErr.IsNotEmpty(), "EncryptWithRSA should fail for data too large")
}

func TestCryptoService_SignVerify_RSA_PSS256(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	data := []byte("Test message for RSA-PSS signing")

	signature, customErr := service.SignWithRSA(ctx, data, RSAPSS256, privateKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithRSA should succeed")
	require.NotEmpty(t, signature, "Signature should not be empty")

	valid, customErr := service.VerifyWithRSA(ctx, data, signature, RSAPSS256, publicKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithRSA should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_SignVerify_RSA_PKCS1SHA256(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	data := []byte("Test message for RSA-PKCS1 signing")

	signature, customErr := service.SignWithRSA(ctx, data, RSAPKCS1SHA256, privateKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithRSA should succeed")

	valid, customErr := service.VerifyWithRSA(ctx, data, signature, RSAPKCS1SHA256, publicKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithRSA should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_SignVerify_RSA_InvalidSignature(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	data := []byte("Test message")

	signature, customErr := service.SignWithRSA(ctx, data, RSAPSS256, privateKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithRSA should succeed")

	// Modify the signature
	signature[0] ^= 0xFF

	valid, customErr := service.VerifyWithRSA(ctx, data, signature, RSAPSS256, publicKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithRSA should succeed")
	assert.False(t, valid, "Signature should be invalid")
}

func TestCryptoService_SignVerify_HMAC_SHA256(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	secretKey := []byte("my-secret-key-12345")
	data := []byte("Test message for HMAC signing")

	signature, customErr := service.SignWithHMAC(ctx, data, HMACSHA256, secretKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithHMAC should succeed")
	require.NotEmpty(t, signature, "Signature should not be empty")

	valid, customErr := service.VerifyWithHMAC(ctx, data, signature, HMACSHA256, secretKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithHMAC should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_SignVerify_HMAC_SHA512(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	secretKey := []byte("my-secret-key-for-sha512")
	data := []byte("Test message for HMAC-SHA512")

	signature, customErr := service.SignWithHMAC(ctx, data, HMACSHA512, secretKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithHMAC should succeed")

	valid, customErr := service.VerifyWithHMAC(ctx, data, signature, HMACSHA512, secretKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithHMAC should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_SignVerify_HMAC_WrongKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	secretKey := []byte("my-secret-key")
	wrongKey := []byte("wrong-secret-key")
	data := []byte("Test message")

	signature, customErr := service.SignWithHMAC(ctx, data, HMACSHA256, secretKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithHMAC should succeed")

	valid, customErr := service.VerifyWithHMAC(ctx, data, signature, HMACSHA256, wrongKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithHMAC should succeed")
	assert.False(t, valid, "Signature should be invalid with wrong key")
}

func TestCryptoService_SignVerify_ECDSA_P256(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateECDSAKeyPair(ctx, "P256")
	require.False(t, customErr.IsNotEmpty(), "GenerateECDSAKeyPair should succeed")

	privateKeyDER := keyPair.PrivateKey
	publicKeyDER := keyPair.PublicKey

	// Parse keys
	privateKey, err := x509.ParseECPrivateKey(privateKeyDER)
	require.NoError(t, err, "ParseECPrivateKey should succeed")

	publicKeyInterface, err := x509.ParsePKIXPublicKey(publicKeyDER)
	require.NoError(t, err, "ParsePKIXPublicKey should succeed")
	publicKey, ok := publicKeyInterface.(*ecdsa.PublicKey)
	require.True(t, ok, "Public key should be ECDSA")

	data := []byte("Test message for ECDSA signing")

	signature, customErr := service.Sign(ctx, data, ECDSAP256, privateKey)
	require.False(t, customErr.IsNotEmpty(), "Sign should succeed")

	valid, customErr := service.Verify(ctx, data, signature, ECDSAP256, publicKey)
	require.False(t, customErr.IsNotEmpty(), "Verify should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_Hash_SHA256(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	data := []byte("Test message for hashing")
	hash1, customErr := service.Hash(ctx, data, SHA256)
	require.False(t, customErr.IsNotEmpty(), "Hash should succeed")
	require.Len(t, hash1, 32, "SHA-256 hash should be 32 bytes")

	// Same data should produce same hash
	hash2, customErr := service.Hash(ctx, data, SHA256)
	require.False(t, customErr.IsNotEmpty(), "Hash should succeed")
	assert.Equal(t, hash1, hash2, "Same data should produce same hash")

	// Different data should produce different hash
	hash3, customErr := service.Hash(ctx, []byte("Different message"), SHA256)
	require.False(t, customErr.IsNotEmpty(), "Hash should succeed")
	assert.NotEqual(t, hash1, hash3, "Different data should produce different hash")
}

func TestCryptoService_Hash_SHA512(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	data := []byte("Test message for SHA-512 hashing")
	hash, customErr := service.Hash(ctx, data, SHA512)
	require.False(t, customErr.IsNotEmpty(), "Hash should succeed")
	require.Len(t, hash, 64, "SHA-512 hash should be 64 bytes")
}

func TestCryptoService_GenerateAESKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	// Test 128-bit key
	key128, customErr := service.GenerateAESKey(ctx, 128)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")
	assert.Len(t, key128, 16, "128-bit key should be 16 bytes")

	// Test 256-bit key
	key256, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey should succeed")
	assert.Len(t, key256, 32, "256-bit key should be 32 bytes")

	// Test invalid key size
	_, customErr = service.GenerateAESKey(ctx, 512)
	assert.True(t, customErr.IsNotEmpty(), "GenerateAESKey should fail for invalid key size")
}

func TestCryptoService_GenerateRSAKeyPair(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	// Test 2048-bit key
	keyPair2048, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")
	require.NotNil(t, keyPair2048, "KeyPair should not be nil")
	require.NotEmpty(t, keyPair2048.PrivateKey, "Private key should not be empty")
	require.NotEmpty(t, keyPair2048.PublicKey, "Public key should not be empty")

	// Test 4096-bit key
	keyPair4096, customErr := service.GenerateRSAKeyPair(ctx, 4096)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")
	require.NotNil(t, keyPair4096, "KeyPair should not be nil")

	// Test invalid key size
	_, customErr = service.GenerateRSAKeyPair(ctx, 1024)
	assert.True(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should fail for invalid key size")
}

func TestCryptoService_GenerateECDSAKeyPair(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	// Test P256
	keyPairP256, customErr := service.GenerateECDSAKeyPair(ctx, "P256")
	require.False(t, customErr.IsNotEmpty(), "GenerateECDSAKeyPair should succeed")
	require.NotNil(t, keyPairP256, "KeyPair should not be nil")

	// Test P384
	keyPairP384, customErr := service.GenerateECDSAKeyPair(ctx, "P384")
	require.False(t, customErr.IsNotEmpty(), "GenerateECDSAKeyPair should succeed")
	require.NotNil(t, keyPairP384, "KeyPair should not be nil")

	// Test P521
	keyPairP521, customErr := service.GenerateECDSAKeyPair(ctx, "P521")
	require.False(t, customErr.IsNotEmpty(), "GenerateECDSAKeyPair should succeed")
	require.NotNil(t, keyPairP521, "KeyPair should not be nil")

	// Test invalid curve
	_, customErr = service.GenerateECDSAKeyPair(ctx, "P128")
	assert.True(t, customErr.IsNotEmpty(), "GenerateECDSAKeyPair should fail for invalid curve")
}

func TestCryptoService_ParseExport_RSAPrivateKey_PEM(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	// Export with nil key should fail
	_, customErr = service.ExportRSAPrivateKey(ctx, nil, "PEM")
	require.True(t, customErr.IsNotEmpty(), "ExportRSAPrivateKey should fail for nil key")

	// Parse from DER first
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	// Export to PEM
	var pemData []byte
	pemData, customErr = service.ExportRSAPrivateKey(ctx, privateKey, "PEM")
	require.False(t, customErr.IsNotEmpty(), "ExportRSAPrivateKey should succeed")
	require.NotEmpty(t, pemData, "PEM data should not be empty")

	// Parse from PEM
	parsedKey, customErr := service.ParseRSAPrivateKey(ctx, pemData, "PEM")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")
	require.NotNil(t, parsedKey, "Parsed key should not be nil")
	// Round-trip: re-export and compare PEM
	reExported, customErr := service.ExportRSAPrivateKey(ctx, parsedKey, "PEM")
	require.False(t, customErr.IsNotEmpty())
	assert.Equal(t, pemData, reExported, "Round-trip export should match")
}

func TestCryptoService_ParseExport_RSAPublicKey_PEM(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	// Parse from DER first
	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")

	// Export to PEM
	pemData, customErr := service.ExportRSAPublicKey(ctx, publicKey, "PEM")
	require.False(t, customErr.IsNotEmpty(), "ExportRSAPublicKey should succeed")
	require.NotEmpty(t, pemData, "PEM data should not be empty")

	// Parse from PEM
	parsedKey, customErr := service.ParseRSAPublicKey(ctx, pemData, "PEM")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should succeed")
	require.NotNil(t, parsedKey, "Parsed key should not be nil")
	// Round-trip: re-export and compare PEM
	reExported, customErr := service.ExportRSAPublicKey(ctx, parsedKey, "PEM")
	require.False(t, customErr.IsNotEmpty())
	assert.Equal(t, pemData, reExported, "Round-trip export should match")
}

func TestCryptoService_ParseRSAPrivateKey_InvalidFormat(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	invalidData := []byte("invalid key data")

	_, customErr := service.ParseRSAPrivateKey(ctx, invalidData, "PEM")
	assert.True(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should fail for invalid data")

	_, customErr = service.ParseRSAPrivateKey(ctx, invalidData, "INVALID")
	assert.True(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should fail for invalid format")
}

func TestCryptoService_Encrypt_UnsupportedAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key := []byte("test-key-16-bytes")
	data := []byte("test data")

	_, customErr := service.Encrypt(ctx, data, EncryptionAlgorithm("INVALID"), key, nil)
	assert.True(t, customErr.IsNotEmpty(), "Encrypt should fail for unsupported algorithm")
}

func TestCryptoService_Sign_UnsupportedAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair should succeed")

	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty(), "ParseRSAPrivateKey should succeed")

	data := []byte("test data")

	_, customErr = service.Sign(ctx, data, SigningAlgorithm("INVALID"), privateKey)
	assert.True(t, customErr.IsNotEmpty(), "Sign should fail for unsupported algorithm")
}

func TestCryptoService_Hash_UnsupportedAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	data := []byte("test data")

	_, customErr := service.Hash(ctx, data, HashAlgorithm("INVALID"))
	assert.True(t, customErr.IsNotEmpty(), "Hash should fail for unsupported algorithm")
}

func TestCryptoService_Hash_SHA384(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	data := []byte("Test message for SHA-384")
	hash, customErr := service.Hash(ctx, data, SHA384)
	require.False(t, customErr.IsNotEmpty(), "Hash should succeed")
	require.Len(t, hash, 48, "SHA-384 hash should be 48 bytes")
}

func TestCryptoService_EncryptWithRSA_NilPublicKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.EncryptWithRSA(ctx, []byte("data"), nil)
	require.True(t, customErr.IsNotEmpty(), "EncryptWithRSA should fail for nil public key")
}

func TestCryptoService_DecryptWithRSA_NilPrivateKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.DecryptWithRSA(ctx, []byte("encrypted"), nil)
	require.True(t, customErr.IsNotEmpty(), "DecryptWithRSA should fail for nil private key")
}

func TestCryptoService_SignWithRSA_NilPrivateKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.SignWithRSA(ctx, []byte("data"), RSAPSS256, nil)
	require.True(t, customErr.IsNotEmpty(), "SignWithRSA should fail for nil private key")
}

func TestCryptoService_VerifyWithRSA_NilPublicKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.VerifyWithRSA(ctx, []byte("data"), []byte("sig"), RSAPSS256, nil)
	require.True(t, customErr.IsNotEmpty(), "VerifyWithRSA should fail for nil public key")
}

func TestCryptoService_SignWithRSA_UnsupportedAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	_, customErr = service.SignWithRSA(ctx, []byte("data"), SigningAlgorithm("INVALID-RSA"), privateKey)
	require.True(t, customErr.IsNotEmpty(), "SignWithRSA should fail for unsupported algorithm")
}

func TestCryptoService_VerifyWithRSA_UnsupportedAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	_, customErr = service.VerifyWithRSA(ctx, []byte("data"), []byte("sig"), SigningAlgorithm("INVALID-RSA"), publicKey)
	require.True(t, customErr.IsNotEmpty(), "VerifyWithRSA should fail for unsupported algorithm")
}

func TestCryptoService_Sign_Verify_WithRSAKeys_Generic(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty())
	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	data := []byte("data for generic Sign/Verify")
	signature, customErr := service.Sign(ctx, data, RSAPSS256, privateKey)
	require.False(t, customErr.IsNotEmpty(), "Sign with *RSAPrivateKey should succeed")
	require.NotEmpty(t, signature)

	valid, customErr := service.Verify(ctx, data, signature, RSAPSS256, publicKey)
	require.False(t, customErr.IsNotEmpty(), "Verify with *RSAPublicKey should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_Sign_WrongKeyTypeForRSA(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	// Pass non-RSA key type to Sign for RSA algorithm
	_, customErr := service.Sign(ctx, []byte("data"), RSAPSS256, "not-a-key")
	require.True(t, customErr.IsNotEmpty(), "Sign should fail when wrong key type passed for RSA")
}

func TestCryptoService_Verify_WrongKeyTypeForRSA(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty())
	signature, customErr := service.SignWithRSA(ctx, []byte("data"), RSAPSS256, privateKey)
	require.False(t, customErr.IsNotEmpty())

	// Pass wrong type for Verify with RSA algorithm
	_, customErr = service.Verify(ctx, []byte("data"), signature, RSAPSS256, "not-a-public-key")
	require.True(t, customErr.IsNotEmpty(), "Verify should fail when wrong key type passed for RSA")
}

func TestCryptoService_GenerateAESKey_192(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key192, customErr := service.GenerateAESKey(ctx, 192)
	require.False(t, customErr.IsNotEmpty(), "GenerateAESKey 192 should succeed")
	require.Len(t, key192, 24, "192-bit key should be 24 bytes")
}

func TestCryptoService_GenerateRSAKeyPair_3072(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 3072)
	require.False(t, customErr.IsNotEmpty(), "GenerateRSAKeyPair 3072 should succeed")
	require.NotNil(t, keyPair)
	require.NotEmpty(t, keyPair.PrivateKey)
	require.NotEmpty(t, keyPair.PublicKey)
}

func TestCryptoService_ExportRSAPublicKey_NilKey(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.ExportRSAPublicKey(ctx, nil, "PEM")
	require.True(t, customErr.IsNotEmpty(), "ExportRSAPublicKey should fail for nil key")
}

func TestCryptoService_ExportRSAPrivateKey_InvalidFormat(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	_, customErr = service.ExportRSAPrivateKey(ctx, privateKey, "INVALID")
	require.True(t, customErr.IsNotEmpty(), "ExportRSAPrivateKey should fail for invalid format")
}

func TestCryptoService_ExportRSAPublicKey_InvalidFormat(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	_, customErr = service.ExportRSAPublicKey(ctx, publicKey, "INVALID")
	require.True(t, customErr.IsNotEmpty(), "ExportRSAPublicKey should fail for invalid format")
}

func TestCryptoService_ParseRSAPublicKey_InvalidFormat(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	invalidData := []byte("invalid key data")
	_, customErr := service.ParseRSAPublicKey(ctx, invalidData, "PEM")
	assert.True(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should fail for invalid data")

	_, customErr = service.ParseRSAPublicKey(ctx, invalidData, "INVALID")
	assert.True(t, customErr.IsNotEmpty(), "ParseRSAPublicKey should fail for invalid format")
}

func TestCryptoService_SignWithHMAC_EmptySecret(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	_, customErr := service.SignWithHMAC(ctx, []byte("data"), HMACSHA256, nil)
	require.True(t, customErr.IsNotEmpty(), "SignWithHMAC should fail for nil secret")

	_, customErr = service.SignWithHMAC(ctx, []byte("data"), HMACSHA256, []byte{})
	require.True(t, customErr.IsNotEmpty(), "SignWithHMAC should fail for empty secret")
}

func TestCryptoService_SignVerify_HMAC_SHA384(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	secretKey := []byte("secret-for-hmac-sha384")
	data := []byte("Test message for HMAC-SHA384")
	signature, customErr := service.SignWithHMAC(ctx, data, HMACSHA384, secretKey)
	require.False(t, customErr.IsNotEmpty(), "SignWithHMAC SHA384 should succeed")
	require.NotEmpty(t, signature)

	valid, customErr := service.VerifyWithHMAC(ctx, data, signature, HMACSHA384, secretKey)
	require.False(t, customErr.IsNotEmpty(), "VerifyWithHMAC should succeed")
	assert.True(t, valid, "Signature should be valid")
}

func TestCryptoService_ParseExport_RSA_DER_RoundTrip(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	keyPair, customErr := service.GenerateRSAKeyPair(ctx, 2048)
	require.False(t, customErr.IsNotEmpty())
	privateKey, customErr := service.ParseRSAPrivateKey(ctx, keyPair.PrivateKey, "DER")
	require.False(t, customErr.IsNotEmpty())
	publicKey, customErr := service.ParseRSAPublicKey(ctx, keyPair.PublicKey, "DER")
	require.False(t, customErr.IsNotEmpty())

	derPrivate, customErr := service.ExportRSAPrivateKey(ctx, privateKey, "DER")
	require.False(t, customErr.IsNotEmpty())
	require.NotEmpty(t, derPrivate)

	derPublic, customErr := service.ExportRSAPublicKey(ctx, publicKey, "DER")
	require.False(t, customErr.IsNotEmpty())
	require.NotEmpty(t, derPublic)

	parsedPrivate, customErr := service.ParseRSAPrivateKey(ctx, derPrivate, "DER")
	require.False(t, customErr.IsNotEmpty())
	require.NotNil(t, parsedPrivate)

	parsedPublic, customErr := service.ParseRSAPublicKey(ctx, derPublic, "DER")
	require.False(t, customErr.IsNotEmpty())
	require.NotNil(t, parsedPublic)

	// Use parsed keys for encrypt/decrypt round-trip
	data := []byte("round-trip test")
	encrypted, customErr := service.EncryptWithRSA(ctx, data, parsedPublic)
	require.False(t, customErr.IsNotEmpty())
	decrypted, customErr := service.DecryptWithRSA(ctx, encrypted, parsedPrivate)
	require.False(t, customErr.IsNotEmpty())
	assert.Equal(t, data, decrypted, "DER round-trip keys should work")
}

func TestCryptoService_Decrypt_WrongAlgorithm(t *testing.T) {
	service := NewCryptoService()
	ctx := lib.NewCustomContext(context.Background())

	key, customErr := service.GenerateAESKey(ctx, 256)
	require.False(t, customErr.IsNotEmpty())
	data := []byte("test data")

	encrypted, customErr := service.Encrypt(ctx, data, AES256GCM, key, nil)
	require.False(t, customErr.IsNotEmpty())

	// Decrypt with same key but wrong algorithm (CBC instead of GCM)
	_, customErr = service.Decrypt(ctx, encrypted, AES256CBC, key, nil)
	require.True(t, customErr.IsNotEmpty(), "Decrypt should fail when algorithm does not match")
}
