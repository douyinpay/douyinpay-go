// Package markpay 定义接口业务 DTO 与请求适配。
package markpay

const (
	WithdrawModeKey      = "WithdrawMode"
	IsWithdrawConfirmKey = "IsWithdrawConfirm"
	WithdrawModeOneStep  = "compliance_mode_0"
	WithdrawModeTwoStep  = "compliance_mode_1"
)

// UnionMarkPayRequest 对应bizfund.UnionMarkPayReq的业务字段。
// ExtInfo中的复杂值保持JSON字符串；不将证书材料或公共签名参数混入业务DTO。
type UnionMarkPayRequest struct {
	SmchId             string            `json:"smch_id"`
	MerchantId         string            `json:"mchid"`
	MerchantName       string            `json:"merchant_name"`
	AppId              string            `json:"appid"`
	BizScene           string            `json:"biz_scene"`
	Amount             int64             `json:"amount"`
	Currency           string            `json:"currency"`
	TradeTitle         string            `json:"trade_title"`
	TradeDesc          string            `json:"trade_desc"`
	OutTradeNo         string            `json:"out_trade_no"`
	BizNo              string            `json:"biz_no"`
	GmtOutTrade        int64             `json:"gmt_out_trade"`
	MarkType           string            `json:"mark_type"`
	PayerInfos         []*PayerInfo      `json:"payer_infos"`
	PayeeInfo          *PayeeInfo        `json:"payee_info"`
	NotifyUrl          string            `json:"notify_url"`
	ReexNotifyUrl      string            `json:"reex_notify_url"`
	RiskInfo           string            `json:"risk_info"`
	ExtInfo            map[string]string `json:"ext_info"`
	Remark             string            `json:"remark"`
	OriginTradeOrderNo *string           `json:"origin_trade_order_no,omitempty"`
	CheckOriginOrder   *bool             `json:"check_origin_order,omitempty"`
	SysSource          string            `json:"sys_source"`
}

type PayerInfo struct {
	PayUidType int16             `json:"pay_uid_type"`
	PayUid     string            `json:"pay_uid"`
	PayAppId   string            `json:"pay_app_id"`
	PayType    *int16            `json:"pay_type,omitempty"`
	Amount     *int64            `json:"amount,omitempty"`
	SignNo     *string           `json:"sign_no,omitempty"`
	Extension  map[string]string `json:"extension"`
}

type PayeeInfo struct {
	JrUid         *string           `json:"jr_uid,omitempty"`
	PayUidType    *int16            `json:"pay_uid_type,omitempty"`
	PayUid        *string           `json:"pay_uid,omitempty"`
	PayAppId      *string           `json:"pay_app_id,omitempty"`
	BankCardId    *string           `json:"bank_card_id,omitempty"`
	AccountType   *string           `json:"account_type,omitempty"`
	CardType      *string           `json:"card_type,omitempty"`
	AccountNo     *string           `json:"account_no,omitempty"`
	AccountName   *string           `json:"account_name,omitempty"`
	CnapsCode     *string           `json:"cnaps_code,omitempty"`
	BankName      *string           `json:"bank_name,omitempty"`
	FundDetailExt map[string]string `json:"fund_detail_ext,omitempty"`
	SignNo        *string           `json:"sign_no,omitempty"`
	CardInfo      *CardInfo         `json:"card_info,omitempty"`
}

// CardInfo 保留既有IDL JSON成员的大小写。
type CardInfo struct {
	BankNo        *string `json:"BankNo,omitempty"`
	BankName      *string `json:"BankName,omitempty"`
	BankShortName *string `json:"BankShortName,omitempty"`
	BankProvince  *string `json:"BankProvince,omitempty"`
	BankCity      *string `json:"BankCity,omitempty"`
	CnapsCode     *string `json:"CnapsCode,omitempty"`
	IdentityType  *string `json:"IdentityType,omitempty"`
	IdentityNo    *string `json:"IdentityNo,omitempty"`
}

// UnionMarkPayResponse 区分请求处理结果和原交易状态。
type UnionMarkPayResponse struct {
	RetStatus      string            `json:"ret_status"`
	RetCode        string            `json:"ret_code"`
	RetMsg         string            `json:"ret_msg"`
	TradeNo        *string           `json:"trade_no,omitempty"`
	AccountDate    *string           `json:"account_date,omitempty"`
	OutTradeNo     *string           `json:"out_trade_no,omitempty"`
	GmtTradeCreate *int64            `json:"gmt_trade_create,omitempty"`
	GmtTradeFinish *int64            `json:"gmt_trade_finish,omitempty"`
	TradeStatus    *string           `json:"trade_status,omitempty"`
	ExtInfo        map[string]string `json:"ext_info,omitempty"`
}

// QueryOrderRequest 两个订单号至少填写一个；同传时服务端需核验关联。
type QueryOrderRequest struct {
	MerchantId string `json:"mchid"`
	OutTradeNo string `json:"out_trade_no"`
	TradeNo    string `json:"trade_no"`
}

// QueryOrderResponse ExtInfo为目标optional兼容字段，不代表服务端已返回。
type QueryOrderResponse struct {
	RetCode string            `json:"ret_code"`
	RetMsg  string            `json:"ret_msg"`
	Data    *OrderInfo        `json:"data,omitempty"`
	ExtInfo map[string]string `json:"ext_info,omitempty"`
}

type OrderInfo struct {
	Status              string       `json:"status,omitempty"`
	TradeNo             string       `json:"trade_no,omitempty"`
	OutTradeNo          string       `json:"out_trade_no,omitempty"`
	PaymentOrderNo      string       `json:"payment_order_no,omitempty"`
	ChannelOrderNo      string       `json:"channel_order_no,omitempty"`
	ThirdChannelOrderNo string       `json:"third_channel_order_no,omitempty"`
	AmountInfo          *AmountInfo  `json:"amount_info,omitempty"`
	GmtCreated          string       `json:"gmt_created,omitempty"`
	GmtAccount          string       `json:"gmt_account,omitempty"`
	GmtPayFinished      string       `json:"gmt_pay_finished,omitempty"`
	GmtReexchange       string       `json:"gmt_re_exchange,omitempty"`
	GmtModified         string       `json:"gm_modified,omitempty"`
	FailReason          string       `json:"fail_reason,omitempty"`
	PayerInfo           *Participant `json:"payer_info,omitempty"`
	PayeeInfo           *Participant `json:"payee_info,omitempty"`
	Attach              string       `json:"attach,omitempty"`
	TradeType           string       `json:"trade_type,omitempty"`
	WithdrawMode        string       `json:"withdraw_mode,omitempty"`
	BizScene            string       `json:"biz_scene,omitempty"`
	BizNo               string       `json:"biz_no,omitempty"` // 目标字段；按资方/app隔离的服务端实现仍待冻结。
}

type AmountInfo struct {
	Total    int64  `json:"total"`
	Currency string `json:"currency"`
}

// Participant AssetId保留资产标识含义，不改称银行卡明文号。
type Participant struct {
	AssetType       string `json:"asset_type,omitempty"`
	AssetTypeCode   string `json:"asset_type_code,omitempty"`
	AssetUserId     string `json:"asset_user_id,omitempty"`
	AssetUserIdType int16  `json:"asset_user_id_type,omitempty"`
	AssetId         string `json:"asset_id,omitempty"`
	AssetInfo       string `json:"asset_info,omitempty"`
	AppId           string `json:"appid,omitempty"`
	DouyinUid       string `json:"douyin_uid,omitempty"`
	JrUid           string `json:"jr_uid,omitempty"`
	Cid             string `json:"cid,omitempty"`
	HostUid         string `json:"host_uid,omitempty"`
	HostAid         string `json:"host_aid,omitempty"`
	HostDid         string `json:"host_did,omitempty"`
}
