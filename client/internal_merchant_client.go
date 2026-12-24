package client

import (
	"bytes"
	"context"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/douyinpay/douyinpay-go/tools/auth"
	"github.com/douyinpay/douyinpay-go/tools/auth/signers"
	"github.com/douyinpay/douyinpay-go/utils"
	"github.com/tjfoc/gmsm/sm2"
	"github.com/tjfoc/gmsm/x509"
)

var (
	// GM/T 0003 国密标准里 SM2 的默认用户 ID，公开且固定，非密钥
	internalMerchantSigningUID     = []byte("1234567812345678")
	merchantGatewayTimeZone        = time.FixedZone("UTC+8", 8*60*60)
	merchantPKCS7DataOID           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	merchantPKCS7SignedDataOID     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	merchantSMPKCS7SignedDataOID   = asn1.ObjectIdentifier{1, 2, 156, 10197, 6, 1, 4, 2, 2}
	merchantSM3OID                 = asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 401}
	merchantSM2OID                 = asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 301, 1}
	internalMerchantSkipVerifyType = "SKIP"
)

// MerchantCredentials 仅用于初始化；证书及私钥不进入逐笔业务请求。
type MerchantCredentials struct {
	MerchantID          string
	AppID               string
	MerchantCertificate []byte
	MerchantPrivateKey  []byte
	PlatformCertificate []byte
}

// String 避免格式化初始化配置时暴露签名材料。
func (MerchantCredentials) String() string   { return "MerchantCredentials{<REDACTED>}" }
func (MerchantCredentials) GoString() string { return "MerchantCredentials{<REDACTED>}" }

// InternalMerchantClient 保存本地签名和独立的平台验签能力。
// 网关业务方法、路由和响应封装由 services 层的业务适配器提供。
type InternalMerchantClient struct {
	merchantID string
	appID      string
	signer     auth.Signer
	verifier   *internalMerchantVerifier
}

// String 避免格式化初始化配置时暴露签名材料。
func (*InternalMerchantClient) String() string   { return "InternalMerchantClient{<REDACTED>}" }
func (*InternalMerchantClient) GoString() string { return "InternalMerchantClient{<REDACTED>}" }

// NewInternalMerchantClient 从调用方自维材料初始化，不下载或托管证书。
// 本地仅校验证书用途、有效期、SM2类型及私钥匹配；商户/app绑定由网关核验。
func NewInternalMerchantClient(credentials MerchantCredentials) (*InternalMerchantClient, error) {
	if strings.TrimSpace(credentials.MerchantID) == "" || strings.TrimSpace(credentials.AppID) == "" {
		return nil, errors.New("merchant ID and app ID are required")
	}
	merchantCert, err := loadInternalCertificate(credentials.MerchantCertificate)
	if err != nil {
		return nil, errors.New("invalid merchant certificate")
	}
	keyDER, err := decodeInternalPEM(credentials.MerchantPrivateKey, "PRIVATE KEY")
	if err != nil {
		return nil, errors.New("invalid merchant private key")
	}
	privateKey, err := x509.ParsePKCS8PrivateKey(keyDER, nil)
	if err != nil || privateKey == nil {
		return nil, errors.New("invalid merchant SM2 private key")
	}
	pub := utils.CovertToSm2PublicKey(merchantCert)
	if pub == nil || privateKey.X.Cmp(pub.X) != 0 || privateKey.Y.Cmp(pub.Y) != 0 {
		return nil, errors.New("merchant certificate and private key do not match")
	}
	platformCert, err := loadInternalCertificate(credentials.PlatformCertificate)
	if err != nil {
		return nil, errors.New("invalid platform certificate")
	}
	signer := &internalMerchantCERTSigner{
		baseSigner: &signers.Sm2Signer{
			MchID:               credentials.MerchantID,
			CertificateSerialNo: utils.ConvertSerailNo(merchantCert.SerialNumber),
			PrivateKey:          privateKey,
		},
		merchantCertificate: merchantCert,
	}
	return &InternalMerchantClient{
		merchantID: credentials.MerchantID,
		appID:      credentials.AppID,
		signer:     signer,
		verifier: &internalMerchantVerifier{
			publicKey: utils.CovertToSm2PublicKey(platformCert), certificate: platformCert,
			serialNumber: utils.ConvertSerailNo(platformCert.SerialNumber),
		},
	}, nil
}

func decodeInternalPEM(data []byte, kind string) ([]byte, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != kind || len(block.Headers) != 0 || strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("invalid PEM material")
	}
	return block.Bytes, nil
}

func loadInternalCertificate(data []byte) (*x509.Certificate, error) {
	der, err := decodeInternalPEM(data, "CERTIFICATE")
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, errors.New("invalid certificate encoding")
	}
	now := time.Now()
	if utils.CovertToSm2PublicKey(cert) == nil || cert.SerialNumber == nil || cert.SerialNumber.Sign() <= 0 ||
		now.Before(cert.NotBefore) || now.After(cert.NotAfter) ||
		(cert.KeyUsage != 0 && cert.KeyUsage&x509.KeyUsageDigitalSignature == 0) {
		return nil, errors.New("certificate is not valid for SM2 signatures")
	}
	return cert, nil
}

func (c *InternalMerchantClient) MerchantID() string { return c.merchantID }
func (c *InternalMerchantClient) AppID() string      { return c.appID }

// Algorithm returns the signature algorithm used by the default CERT signer.
func (c *InternalMerchantClient) Algorithm() string {
	if c == nil || c.signer == nil {
		return "SM2"
	}
	return c.signer.Algorithm()
}

// Sign 使用默认 CERT 签名器签署原文。
func (c *InternalMerchantClient) Sign(ctx context.Context, message string) (*auth.SignatureResult, error) {
	if c == nil || c.signer == nil {
		return nil, errors.New("internal merchant client is not initialized")
	}
	return c.signer.Sign(ctx, message)
}

// internalMerchantCERTSigner 将现有 auth.Signer 接口适配为 CERT 所需的
// 分离式 PKCS#7 SM2 签名，不改变共享的裸 SM2 签名器行为。
type internalMerchantCERTSigner struct {
	baseSigner          *signers.Sm2Signer
	merchantCertificate *x509.Certificate
}

func (*internalMerchantCERTSigner) Algorithm() string { return "SM2" }

func (s *internalMerchantCERTSigner) Sign(ctx context.Context, message string) (*auth.SignatureResult, error) {
	if s == nil || s.baseSigner == nil || s.merchantCertificate == nil {
		return nil, errors.New("internal merchant CERT signer is not initialized")
	}
	if ctx == nil {
		return nil, errors.New("context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if message == "" {
		return nil, errors.New("signing message is required")
	}
	result, err := s.baseSigner.Sign(ctx, message)
	if err != nil {
		return nil, err
	}
	if result == nil || strings.TrimSpace(result.Signature) == "" {
		return nil, errors.New("signature is required")
	}
	signature, err := base64.StdEncoding.DecodeString(result.Signature)
	if err != nil {
		return nil, err
	}
	envelope, err := marshalMerchantCERTSignature(s.merchantCertificate, signature)
	if err != nil {
		return nil, err
	}
	return &auth.SignatureResult{
		MchID:               result.MchID,
		CertificateSerialNo: result.CertificateSerialNo,
		Signature:           envelope,
	}, nil
}

// Verify 使用初始化时配置的平台证书，验证完整原文的 SM2 签名。
// signature 是 Base64 编码的 DER PKCS#7 SignedData，须包含该平台证书；
// 支持单签名者直接签原文的格式，不支持带签名属性的 CMS 签名。
func (c *InternalMerchantClient) Verify(ctx context.Context, serialNumber, message, signature string) error {
	if c == nil || c.verifier == nil {
		return errors.New("internal merchant client is not initialized")
	}
	if ctx == nil {
		return errors.New("context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.verifier.verify(serialNumber, message, signature) {
		return errors.New("platform signature verification failed")
	}
	return nil
}

// CERTFormRequest describes the public gateway parameters for one CERT request.
type CERTFormRequest struct {
	Path       string
	Method     string
	BizContent json.RawMessage
	Timestamp  time.Time
}

// CERTFormFields holds the algorithm-independent gateway form fields.
// SigningText returns the canonical text to sign and EncodeWithSignature
// returns the final application/x-www-form-urlencoded request body.
type CERTFormFields struct {
	values map[string]string
}

// BuildCERTFormFields builds the common CERT form fields for callers that use
// their own signer or do not use the built-in SM2 client.
func BuildCERTFormFields(request CERTFormRequest, merchantID, appID string) (CERTFormFields, error) {
	if strings.TrimSpace(merchantID) == "" || strings.TrimSpace(appID) == "" {
		return CERTFormFields{}, errors.New("merchant ID and app ID are required")
	}
	if strings.TrimSpace(request.Path) == "" || strings.TrimSpace(request.Method) == "" || request.Timestamp.IsZero() {
		return CERTFormFields{}, errors.New("path, method and timestamp are required")
	}
	trimmed := bytes.TrimSpace(request.BizContent)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(request.BizContent) {
		return CERTFormFields{}, errors.New("biz_content must be a valid JSON object")
	}
	return CERTFormFields{values: map[string]string{
		"path":        request.Path,
		"method":      request.Method,
		"merchant_id": merchantID,
		"app_id":      appID,
		"biz_content": string(request.BizContent),
		"charset":     "utf-8",
		"format":      "JSON",
		"timestamp":   request.Timestamp.In(merchantGatewayTimeZone).Format("2006-01-02 15:04:05"),
		"sign_type":   "CERT",
	}}, nil
}

// BuildCERTFormFields builds the common CERT form fields using the client's
// initialized merchant identity.
func (c *InternalMerchantClient) BuildCERTFormFields(request CERTFormRequest) (CERTFormFields, error) {
	if c == nil {
		return CERTFormFields{}, errors.New("internal merchant client is not initialized")
	}
	return BuildCERTFormFields(request, c.merchantID, c.appID)
}

// SigningText returns the canonical text covered by the request signature.
// Empty values and the sign field itself are excluded, and keys are sorted.
func (f CERTFormFields) SigningText() string {
	if len(f.values) == 0 {
		return ""
	}
	return merchantFormSigningText(f.values)
}

// EncodeWithSignature appends the signature and returns the URL-encoded form.
// The signature is calculated over SigningText, before URL encoding.
func (f CERTFormFields) EncodeWithSignature(signature string) (string, error) {
	if len(f.values) == 0 {
		return "", errors.New("CERT form fields are not initialized")
	}
	if strings.TrimSpace(signature) == "" {
		return "", errors.New("signature is required")
	}
	form := make(url.Values, len(f.values)+1)
	for key, value := range f.values {
		form.Set(key, value)
	}
	form.Set("sign", signature)
	return form.Encode(), nil
}

// EncodeWithSigner signs SigningText with any auth.Signer and encodes the form.
func (f CERTFormFields) EncodeWithSigner(ctx context.Context, signer auth.Signer) (string, error) {
	if len(f.values) == 0 {
		return "", errors.New("CERT form fields are not initialized")
	}
	if signer == nil {
		return "", errors.New("signer is required")
	}
	if ctx == nil {
		return "", errors.New("context is required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	signature, err := signer.Sign(ctx, f.SigningText())
	if err != nil {
		return "", err
	}
	if signature == nil || strings.TrimSpace(signature.Signature) == "" {
		return "", errors.New("signature is required")
	}
	return f.EncodeWithSignature(signature.Signature)
}

// BuildCERTForm 为抖音支付网关生成 application/x-www-form-urlencoded 请求体。
// bizContent 必须是调用方按接口契约完成字段转换和必要加密后的 JSON 对象；
// 本方法保留 JSON 原文，不负责业务字段映射、加密、路由或发起请求。
func (c *InternalMerchantClient) BuildCERTForm(ctx context.Context, request CERTFormRequest) (string, error) {
	return c.BuildCERTFormWithSigner(ctx, c, request)
}

// BuildCERTFormWithSigner builds a CERT form and signs it with the injected
// signer. The client supplies the initialized merchant identity.
func (c *InternalMerchantClient) BuildCERTFormWithSigner(ctx context.Context, signer auth.Signer, request CERTFormRequest) (string, error) {
	if c == nil {
		return "", errors.New("internal merchant client is not initialized")
	}
	fields, err := c.BuildCERTFormFields(request)
	if err != nil {
		return "", err
	}
	return fields.EncodeWithSigner(ctx, signer)
}

// VerifyResponse verifies a CERT response and returns its business response bytes.
// The response field is verified exactly as received because re-encoding JSON can
// change object order, whitespace and number representation. A sign_type of SKIP
// follows the gateway protocol and bypasses signature verification.
func (c *InternalMerchantClient) VerifyResponse(ctx context.Context, body []byte) (json.RawMessage, error) {
	if c == nil || c.verifier == nil {
		return nil, errors.New("internal merchant client is not initialized")
	}
	if ctx == nil {
		return nil, errors.New("context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("response body is required")
	}

	var envelope internalMerchantResponseEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || len(envelope.Response) == 0 || !isInternalMerchantJSONObject(envelope.Response) {
		return nil, errors.New("invalid response envelope")
	}
	response := append(json.RawMessage(nil), envelope.Response...)
	if envelope.SignType == internalMerchantSkipVerifyType {
		return response, nil
	}
	if envelope.Sign == "" || !c.verifier.verify(c.verifier.serialNumber, string(envelope.Response), envelope.Sign) {
		return nil, errors.New("platform signature verification failed")
	}
	return response, nil
}

// Sign the decoded form values, omitting only empty values and ordering by key.
func merchantFormSigningText(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key, value := range fields {
		if value != "" && key != "sign" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+fields[key])
	}
	return strings.Join(parts, "&")
}

type internalMerchantResponseEnvelope struct {
	Response json.RawMessage `json:"response"`
	Sign     string          `json:"sign"`
	SignType string          `json:"sign_type"`
}

func isInternalMerchantJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}

type internalMerchantVerifier struct {
	publicKey    *sm2.PublicKey
	certificate  *x509.Certificate
	serialNumber string
}

type merchantContentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"optional,explicit,tag:0"`
}

type merchantSignedData struct {
	Version      int
	Digests      []pkix.AlgorithmIdentifier `asn1:"set"`
	Content      merchantContentInfo
	Certificates asn1.RawValue        `asn1:"optional,tag:0"`
	CRLs         asn1.RawValue        `asn1:"optional,tag:1"`
	Signers      []merchantSignerInfo `asn1:"set"`
}

type merchantSignerInfo struct {
	Version         int
	IssuerAndSerial struct {
		Issuer asn1.RawValue
		Serial *big.Int
	}
	Digest             pkix.AlgorithmIdentifier
	SignedAttributes   asn1.RawValue `asn1:"optional,tag:0"`
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

// marshalMerchantCERTSignature uses the detached SignedData profile for CERT.
// The certificate issuer must use its original DER, without re-encoding the DN.
func marshalMerchantCERTSignature(cert *x509.Certificate, signature []byte) (string, error) {
	digest := pkix.AlgorithmIdentifier{Algorithm: merchantSM3OID}
	signer := merchantSignerInfo{
		Version:            1,
		Digest:             digest,
		SignatureAlgorithm: pkix.AlgorithmIdentifier{Algorithm: merchantSM2OID},
		Signature:          signature,
	}
	signer.IssuerAndSerial.Issuer = asn1.RawValue{FullBytes: cert.RawIssuer}
	signer.IssuerAndSerial.Serial = cert.SerialNumber
	inner, err := asn1.Marshal(merchantSignedData{
		Version:      1,
		Digests:      []pkix.AlgorithmIdentifier{digest},
		Content:      merchantContentInfo{Type: merchantPKCS7DataOID},
		Certificates: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: cert.Raw},
		Signers:      []merchantSignerInfo{signer},
	})
	if err != nil {
		return "", err
	}
	outer, err := asn1.Marshal(merchantContentInfo{
		Type:    merchantPKCS7SignedDataOID,
		Content: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: inner},
	})
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(outer), nil
}

func (v *internalMerchantVerifier) verify(serialNumber, message, signature string) bool {
	if v == nil || v.publicKey == nil || v.certificate == nil || serialNumber != v.serialNumber || strings.TrimSpace(message) == "" {
		return false
	}
	encoded, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	// Decode this client's DER envelope without the shared BER parser state in gmsm v1.4.1.
	var envelope merchantContentInfo
	rest, err := asn1.Unmarshal(encoded, &envelope)
	if err != nil || len(rest) != 0 ||
		(!envelope.Type.Equal(merchantPKCS7SignedDataOID) && !envelope.Type.Equal(merchantSMPKCS7SignedDataOID)) {
		return false
	}
	var signed merchantSignedData
	rest, err = asn1.Unmarshal(envelope.Content.Bytes, &signed)
	if err != nil || len(rest) != 0 || len(signed.Signers) != 1 {
		return false
	}
	signer := signed.Signers[0]
	if len(signer.SignedAttributes.FullBytes) != 0 || signer.IssuerAndSerial.Serial == nil ||
		signer.IssuerAndSerial.Serial.Cmp(v.certificate.SerialNumber) != 0 ||
		!bytes.Equal(signer.IssuerAndSerial.Issuer.FullBytes, v.certificate.RawIssuer) ||
		!containsMerchantCertificate(signed.Certificates.Bytes, v.certificate.Raw) {
		return false
	}
	var raw struct{ R, S *big.Int }
	rest, err = asn1.Unmarshal(signer.Signature, &raw)
	if err != nil || len(rest) != 0 || raw.R == nil || raw.S == nil {
		return false
	}
	return sm2.Sm2Verify(v.publicKey, []byte(message), internalMerchantSigningUID, raw.R, raw.S)
}

func containsMerchantCertificate(encoded, certificate []byte) bool {
	found := false
	for len(encoded) != 0 {
		var candidate asn1.RawValue
		rest, err := asn1.Unmarshal(encoded, &candidate)
		if err != nil {
			return false
		}
		found = found || bytes.Equal(candidate.FullBytes, certificate)
		encoded = rest
	}
	return found
}
