package markpay

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestUnionMarkPayRequest_JSON(t *testing.T) {
	zero, no, bank := int64(0), false, "test-bank"
	req := UnionMarkPayRequest{
		MerchantId: "test-merchant", AppId: "test-app", Amount: 9007199254740993,
		PayerInfos: []*PayerInfo{{PayUidType: 1, PayUid: "test-payer", Amount: &zero}},
		PayeeInfo:  &PayeeInfo{CardInfo: &CardInfo{BankNo: &bank}}, CheckOriginOrder: &no,
		ExtInfo: map[string]string{WithdrawModeKey: WithdrawModeTwoStep, IsWithdrawConfirmKey: "false", "custom": `{"value":1}`},
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"amount":9007199254740993`, `"amount":0`, `"check_origin_order":false`, `"BankNo":"test-bank"`, `"WithdrawMode":"compliance_mode_1"`, `"IsWithdrawConfirm":"false"`, `"custom":"{\"value\":1}"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing contract member %s", want)
		}
	}
	for _, absent := range []string{`"origin_trade_order_no"`, `"pay_type"`, `"bank_no"`, `"ExecuteMode"`} {
		if strings.Contains(string(data), absent) {
			t.Fatalf("unexpected member %s", absent)
		}
	}
	var got UnionMarkPayRequest
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(req, got) {
		t.Fatal("round trip changed business fields")
	}
	data, err = json.Marshal(UnionMarkPayRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mchid":""`) || strings.Contains(string(data), `"check_origin_order"`) {
		t.Fatal("required and optional fields are not distinguished")
	}
}

func TestQueryOrderResponse_Compatibility(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		extended  bool
	}{
		{"legacy", `{"ret_code":"legacy-code","ret_msg":"unchanged","data":{"status":"PROCESSING","gm_modified":"123","amount_info":{"total":9007199254740993,"currency":"CNY"},"payer_info":{"asset_id":"opaque-asset","asset_info":"{\"source\":\"non-aggregate\"}"},"attach":"opaque-original","third_channel_order_no":"original-channel"}}`, false},
		{"extended", `{"ret_code":"legacy-code","ret_msg":"unchanged","ext_info":{"custom":"original"},"data":{"status":"PROCESSING","gm_modified":"123","biz_no":"test-biz","amount_info":{"total":9007199254740993,"currency":"CNY"},"payer_info":{"asset_id":"opaque-asset","asset_info":"{\"source\":\"non-aggregate\"}"},"attach":"opaque-original","third_channel_order_no":"original-channel"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got QueryOrderResponse
			if err := json.Unmarshal([]byte(tc.raw), &got); err != nil {
				t.Fatal(err)
			}
			if got.RetCode != "legacy-code" || got.RetMsg != "unchanged" || got.Data.Status != "PROCESSING" || got.Data.GmtModified != "123" || got.Data.AmountInfo.Total != 9007199254740993 || got.Data.PayerInfo.AssetId != "opaque-asset" || got.Data.PayerInfo.AssetInfo != `{"source":"non-aggregate"}` || got.Data.Attach != "opaque-original" || got.Data.ThirdChannelOrderNo != "original-channel" {
				t.Fatal("original response information changed")
			}
			if tc.extended != (got.ExtInfo != nil && got.Data.BizNo == "test-biz") {
				t.Fatal("optional query fields lost")
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), `"gmt_modified"`) || !strings.Contains(string(data), `"gm_modified":"123"`) {
				t.Fatal("modified time wire name changed")
			}
			var again QueryOrderResponse
			if err := json.Unmarshal(data, &again); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, again) {
				t.Fatal("query round trip changed response")
			}
		})
	}
	data, err := json.Marshal(QueryOrderRequest{MerchantId: "test-merchant", OutTradeNo: "test-original"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"mchid":"test-merchant","out_trade_no":"test-original","trade_no":""}` {
		t.Fatal("query request wire contract changed")
	}
}

func TestUnionMarkPayResponse_OptionalValues(t *testing.T) {
	var old UnionMarkPayResponse
	if err := json.Unmarshal([]byte(`{"ret_status":"FAIL","ret_code":"original-error","ret_msg":"unchanged"}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.TradeNo != nil || old.GmtTradeCreate != nil || old.RetCode != "original-error" {
		t.Fatal("absent values or response code changed")
	}
	zero, empty := int64(0), ""
	old.GmtTradeCreate, old.TradeNo = &zero, &empty
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"gmt_trade_create":0`) || !strings.Contains(string(data), `"trade_no":""`) || strings.Contains(string(data), `"trade_status"`) {
		t.Fatal("explicit zero and absent values merged")
	}
}
