package markpay

import (
	"context"
	"crypto/rand"
	"crypto/x509/pkix"
	"fmt"
	"io/ioutil"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/douyinpay/douyinpay-go/client"
	"github.com/douyinpay/douyinpay-go/tools/auth"
	"github.com/douyinpay/douyinpay-go/tools/consts"
	"github.com/tjfoc/gmsm/sm2"
	"github.com/tjfoc/gmsm/x509"
)

func loanTestMaterials(t *testing.T, serial int64) ([]byte, []byte, *sm2.PrivateKey) {
	t.Helper()
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "test-only"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, SignatureAlgorithm: x509.SM2WithSM3,
	}
	cert, err := x509.CreateCertificateToPem(template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM, err := x509.WritePrivateKeyToPem(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cert, privatePEM, key
}

func loanTestClient(t *testing.T, cert, key, platform []byte) *client.InternalMerchantClient {
	t.Helper()
	c, err := client.NewInternalMerchantClient(client.MerchantCredentials{
		MerchantID: "test-merchant", AppID: "test-app", MerchantCertificate: cert,
		MerchantPrivateKey: key, PlatformCertificate: platform,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func loanSignedResponse(t *testing.T, platformCert, platformKey []byte, response string) string {
	t.Helper()
	platformClient := loanTestClientWithKey(t, platformCert, platformKey)
	signature, err := platformClient.Sign(context.Background(), response)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"response":%s,"sign":%q,"sign_type":"CERT","version":"v2.0"}`, response, signature.Signature)
}

func loanTestClientWithKey(t *testing.T, cert, key []byte) *client.InternalMerchantClient {
	t.Helper()
	// The client constructor requires a platform certificate; use the same
	// generated certificate only for local response signing.
	c, err := client.NewInternalMerchantClient(client.MerchantCredentials{
		MerchantID: "platform", AppID: "platform", MerchantCertificate: cert,
		MerchantPrivateKey: key, PlatformCertificate: cert,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestApiMarkPayService_RoutesAndSigning(t *testing.T) {
	merchantCert, merchantKey, _ := loanTestMaterials(t, 1)
	platformCert, platformKey, _ := loanTestMaterials(t, 2)
	svcClient := loanTestClient(t, merchantCert, merchantKey, platformCert)
	platformClient := loanTestClientWithKey(t, platformCert, platformKey)

	for _, tc := range []struct {
		name     string
		path     string
		call     func(context.Context, *ApiMarkPayService) (interface{}, *client.APIResult, error)
		response string
	}{
		{
			name: "union_mark_pay",
			path: consts.UnionMarkPayPath,
			call: func(ctx context.Context, svc *ApiMarkPayService) (interface{}, *client.APIResult, error) {
				return svc.UnionMarkPay(ctx, UnionMarkPayRequest{
					MerchantId: "test-merchant", AppId: "test-app", OutTradeNo: "order-1",
					ExtInfo: map[string]string{WithdrawModeKey: WithdrawModeTwoStep},
				})
			},
			response: `{"ret_status":"SUCCESS","ret_code":"0000","ret_msg":"ok","trade_no":"trade-1"}`,
		},
		{
			name: "query_fund_trade_order",
			path: consts.QueryFundTradeOrderPath,
			call: func(ctx context.Context, svc *ApiMarkPayService) (interface{}, *client.APIResult, error) {
				return svc.QueryFundTradeOrder(ctx, QueryOrderRequest{MerchantId: "test-merchant", OutTradeNo: "order-1"})
			},
			response: `{"ret_code":"0000","ret_msg":"ok","data":{"status":"SUCCESS","trade_no":"trade-1"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			platformSignature, err := platformClient.Sign(context.Background(), tc.response)
			if err != nil {
				t.Fatal(err)
			}
			responseBody := fmt.Sprintf(`{"response":%s,"sign":%q,"sign_type":"CERT"}`, tc.response, platformSignature.Signature)
			var gotRequest *http.Request
			var gotBody string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotRequest = r
				body, _ := ioutil.ReadAll(r.Body)
				gotBody = string(body)
				_, _ = w.Write([]byte(responseBody))
			}))
			defer server.Close()

			svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
			_, result, err := tc.call(context.Background(), svc)
			if err != nil {
				t.Fatal(err)
			}
			if result == nil || result.Request == nil || result.Response == nil {
				t.Fatal("missing API result")
			}
			if gotRequest.Method != http.MethodPost || gotRequest.URL.Path != tc.path {
				t.Fatalf("unexpected route: %s %s", gotRequest.Method, gotRequest.URL.Path)
			}
			if gotRequest.Header.Get(consts.ContentType) != consts.ApplicationFormURLEncoded {
				t.Fatal("unexpected content type")
			}
			form, err := url.ParseQuery(gotBody)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"path", "method", "merchant_id", "app_id", "biz_content", "charset", "format", "timestamp", "sign_type", "sign"} {
				if form.Get(key) == "" {
					t.Fatalf("missing form field %s", key)
				}
			}
			if form.Get("path") != tc.path || form.Get("method") != http.MethodPost ||
				form.Get("merchant_id") != "test-merchant" || form.Get("app_id") != "test-app" ||
				form.Get("sign_type") != "CERT" {
				t.Fatal("unexpected form metadata")
			}
			if strings.Contains(form.Get("biz_content"), `"mchid":"test-merchant"`) == false {
				t.Fatal("business DTO was not serialized into biz_content")
			}
			if form.Get("sign") == "" {
				t.Fatal("missing request signature")
			}
		})
	}
}

func TestApiMarkPayService_SkipVerifyAndErrors(t *testing.T) {
	merchantCert, merchantKey, _ := loanTestMaterials(t, 1)
	platformCert, _, _ := loanTestMaterials(t, 2)
	svcClient := loanTestClient(t, merchantCert, merchantKey, platformCert)

	t.Run("skip_response_verification", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"response":{"ret_code":"0000","ret_msg":"ok"},"sign":"","sign_type":"SKIP"}`))
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
		resp, _, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"})
		if err != nil || resp.RetCode != "0000" {
			t.Fatalf("skip response failed: %v", err)
		}
	})

	t.Run("non_2xx_response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "gateway unavailable", http.StatusBadGateway)
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
		if _, result, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"}); err == nil || result == nil {
			t.Fatal("non-2xx response accepted")
		}
	})

	t.Run("invalid_signature", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"response":{"ret_code":"0000"},"sign":"invalid","sign_type":"CERT"}`))
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
		if _, _, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"}); err == nil {
			t.Fatal("invalid signature accepted")
		}
	})

	t.Run("invalid_response_json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"response":`))
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
		if _, _, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"}); err == nil {
			t.Fatal("invalid response JSON accepted")
		}
	})

	t.Run("missing_client", func(t *testing.T) {
		svc := &ApiMarkPayService{}
		if _, _, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{}); err == nil {
			t.Fatal("missing client accepted")
		}
	})
}

type loanStubSigner struct {
	ctx       context.Context
	message   string
	calls     int
	result    *auth.SignatureResult
	err       error
	algorithm string
}

func (s *loanStubSigner) Sign(ctx context.Context, message string) (*auth.SignatureResult, error) {
	s.calls++
	s.ctx = ctx
	s.message = message
	return s.result, s.err
}

func (s *loanStubSigner) Algorithm() string { return s.algorithm }

func TestApiMarkPayService_DefaultRouteAndCustomSigner(t *testing.T) {
	merchantCert, merchantKey, _ := loanTestMaterials(t, 1)
	platformCert, _, _ := loanTestMaterials(t, 2)
	svcClient := loanTestClient(t, merchantCert, merchantKey, platformCert)

	t.Run("default_sm2_path", func(t *testing.T) {
		var gotBody string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := ioutil.ReadAll(r.Body)
			gotBody = string(body)
			_, _ = w.Write([]byte(`{"response":{"ret_code":"0000","ret_msg":"ok"},"sign":"","sign_type":"SKIP"}`))
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, BaseURL: server.URL}
		_, result, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"})
		if err != nil || result == nil || result.Request == nil {
			t.Fatalf("default SM2 request failed: %v", err)
		}
		form, err := url.ParseQuery(gotBody)
		if err != nil {
			t.Fatal(err)
		}
		if form.Get("path") != consts.QueryFundTradeOrderPath || form.Get("method") != http.MethodPost ||
			form.Get("sign") == "" || form.Get("sign_type") != "CERT" {
			t.Fatal("default SM2 request did not use CERT form")
		}
	})

	t.Run("custom_signer_path", func(t *testing.T) {
		signer := &loanStubSigner{result: &auth.SignatureResult{Signature: "custom-signature+/="}, algorithm: "CUSTOM"}
		var gotBody string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := ioutil.ReadAll(r.Body)
			gotBody = string(body)
			_, _ = w.Write([]byte(`{"response":{"ret_code":"0000","ret_msg":"ok"},"sign":"","sign_type":"SKIP"}`))
		}))
		defer server.Close()
		svc := &ApiMarkPayService{Client: svcClient, Signer: signer, BaseURL: server.URL}
		_, _, err := svc.UnionMarkPay(context.Background(), UnionMarkPayRequest{MerchantId: "test-merchant"})
		if err != nil {
			t.Fatal(err)
		}
		form, err := url.ParseQuery(gotBody)
		if err != nil {
			t.Fatal(err)
		}
		if signer.calls != 1 || signer.message == "" || signer.ctx == nil || form.Get("sign") != "custom-signature+/=" {
			t.Fatal("custom signer was not used for the request")
		}
	})
}

func TestApiMarkPayService_DefaultBaseURL(t *testing.T) {
	if consts.UlpayServer != "https://api.ulpay.com" ||
		consts.UnionMarkPayPath != "/api-gateway-bytepay/bytepay/bizfund/union_mark_pay" ||
		consts.QueryFundTradeOrderPath != "/api-gateway-bytepay/bytepay/bizfund/query_fund_trade_order" {
		t.Fatal("unexpected ulpay route constants")
	}
	if consts.ApplicationFormURLEncoded != "application/x-www-form-urlencoded" {
		t.Fatal("unexpected form content type")
	}

	merchantCert, merchantKey, _ := loanTestMaterials(t, 1)
	platformCert, _, _ := loanTestMaterials(t, 2)
	svcClient := loanTestClient(t, merchantCert, merchantKey, platformCert)
	httpClient := &http.Client{Transport: loanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "api.ulpay.com" ||
			req.Method != http.MethodPost || req.Header.Get(consts.ContentType) != consts.ApplicationFormURLEncoded {
			t.Fatalf("unexpected default route request: %s %s", req.Method, req.URL.String())
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       ioutil.NopCloser(strings.NewReader(`{"response":{"ret_code":"0000","ret_msg":"ok"},"sign":"","sign_type":"SKIP"}`)),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}
	svc := &ApiMarkPayService{Client: svcClient, HTTPClient: httpClient}
	resp, _, err := svc.QueryFundTradeOrder(context.Background(), QueryOrderRequest{MerchantId: "test-merchant"})
	if err != nil || resp.RetCode != "0000" {
		t.Fatalf("default base URL request failed: %v", err)
	}
}

type loanRoundTripFunc func(*http.Request) (*http.Response, error)

func (f loanRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
