package markpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"strings"
	"time"

	"github.com/douyinpay/douyinpay-go/client"
	"github.com/douyinpay/douyinpay-go/tools/auth"
	"github.com/douyinpay/douyinpay-go/tools/consts"
)

// ApiMarkPayService 提供接口适配。
// 业务 DTO 到网关字段的转换由调用方完成，Client 负责按 CERT 协议组装并加签请求。
type ApiMarkPayService struct {
	Client     *client.InternalMerchantClient
	Signer     auth.Signer
	HTTPClient *http.Client
	BaseURL    string
}

// UnionMarkPayPath 是联合标记支付接口路径。
const UnionMarkPayPath = consts.UnionMarkPayPath

// QueryFundTradeOrderPath 是资金交易订单查询接口路径。
const QueryFundTradeOrderPath = consts.QueryFundTradeOrderPath

// UnionMarkPay 联合标记支付。
// 请求路径：POST /api-gateway-bytepay/bytepay/bizfund/union_mark_pay
func (a *ApiMarkPayService) UnionMarkPay(ctx context.Context, req UnionMarkPayRequest) (resp *UnionMarkPayResponse, result *client.APIResult, err error) {
	resp = new(UnionMarkPayResponse)
	result, err = a.request(ctx, UnionMarkPayPath, req, resp)
	if err != nil {
		return nil, result, err
	}
	return resp, result, nil
}

// QueryFundTradeOrder 查询资金交易订单。
// 请求路径：POST /api-gateway-bytepay/bytepay/bizfund/query_fund_trade_order
func (a *ApiMarkPayService) QueryFundTradeOrder(ctx context.Context, req QueryOrderRequest) (resp *QueryOrderResponse, result *client.APIResult, err error) {
	resp = new(QueryOrderResponse)
	result, err = a.request(ctx, QueryFundTradeOrderPath, req, resp)
	if err != nil {
		return nil, result, err
	}
	return resp, result, nil
}

func (a *ApiMarkPayService) request(ctx context.Context, path string, req interface{}, resp interface{}) (*client.APIResult, error) {
	if a == nil || a.Client == nil {
		return nil, fmt.Errorf("markpay service client is not initialized")
	}
	if ctx == nil {
		return nil, fmt.Errorf("context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	bizContent, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal markpay request: %w", err)
	}
	request := client.CERTFormRequest{
		Path:       path,
		Method:     http.MethodPost,
		BizContent: bizContent,
		Timestamp:  time.Now(),
	}
	var form string
	if a.Signer != nil {
		form, err = a.Client.BuildCERTFormWithSigner(ctx, a.Signer, request)
	} else {
		form, err = a.Client.BuildCERTForm(ctx, request)
	}
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(a.BaseURL, "/")
	if baseURL == "" {
		baseURL = consts.UlpayServer
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set(consts.ContentType, consts.ApplicationFormURLEncoded)

	result := &client.APIResult{Request: httpRequest}
	httpClient := a.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: consts.DefaultTimeout}
	}
	result.Response, err = httpClient.Do(httpRequest)
	if err != nil {
		return result, err
	}
	if err = client.CheckResponse(result.Response); err != nil {
		return result, err
	}

	body, err := ioutil.ReadAll(result.Response.Body)
	_ = result.Response.Body.Close()
	if err != nil {
		return result, err
	}
	result.Response.Body = ioutil.NopCloser(bytes.NewReader(body))

	response, err := a.Client.VerifyResponse(ctx, body)
	if err != nil {
		return result, err
	}
	if err = json.Unmarshal(response, resp); err != nil {
		return result, err
	}
	return result, nil
}
