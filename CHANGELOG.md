## 版本变更记录

代码位置：client/option/name_option.go 

ClientVersion 每次sdk升级，需要更新版本号

v1.0.11 - 2026-12-24
--------------------
* 新增内部商户客户端（client.NewInternalMerchantClient / InternalMerchantClient），基于商户证书、私钥与平台证书初始化，支持本地 SM2 加签与平台证书验签，不托管证书下载
* 新增 CERT 表单加签能力（BuildCERTForm / BuildCERTFormFields / EncodeWithSigner / VerifyResponse），签名采用分离式 PKCS#7 SignedData（SM2/SM3）封装，请求 sign_type=CERT
* 新增资金交易联合标记支付接口（services.markpay.ApiMarkPayService.UnionMarkPay）与资金交易订单查询接口（services.markpay.ApiMarkPayService.QueryFundTradeOrder），路由至 ulpay 网关
* 新增 markpay 业务请求/响应模型，以及 UlpayServer、UnionMarkPayPath、QueryFundTradeOrderPath 常量
* 升级 SDK ClientVersion 至 GO-v1.0.11

v1.0.10 - 2026-12-09
--------------------
* 下单并签约接口新增周期扣款参数（period_rule_info），直连与服务商同步支持正价期、优惠期规则配置
* 升级 SDK ClientVersion 至 GO-v1.0.10

v1.0.9 - 2026-11-04
--------------------
* 新增唤起收银台信息查询接口（services.cashier.ApiCashierService.QueryInvokeInfo），支持根据 mchid、prepayid、ext_info 查询唤起抖音支付收银台链接
* 新增 QueryInvokeInfo 请求与响应模型，签名、验签逻辑复用通用 client.Client
* 升级 SDK ClientVersion 至 GO-v1.0.9

v1.0.8 - 2026-10-12
--------------------
* 新增间连商户相关接口能力（services/indirectmerchant）：入驻申请、查询/撤销申请单、查询商户、修改商户、绑定/查询应用 APPID、图片上传
* 新增间连商户申请状态通知解析（INDIRECT_MERCHANT_APPLYMENT_STATUS），复用通用回调验签与 AES-256-GCM 解密
* 新增敏感字段加解密能力（client.Client.EncryptSensitive/DecryptSensitive）：入驻申请对证件持有人姓名、证件号码使用平台证书公钥加密，查询商户对下行密文使用服务商私钥解密
* 新增图片上传 multipart 传输能力（client.Client.RequestMultipart），签名正文仅覆盖 meta
* 补充间连商户接口与字段注释说明

v1.0.7 - 2026-09-01
--------------------
* 新增直连商户与服务商分账相关接口能力
* 新增分账通知解析，并补充相关常量、模型注释与回调字段支持
* 补充平台证书、账单、先享后付等模块的接口与字段注释说明

v1.0.6 - 2026-08-17
--------------------
* 新增前置咨询接口（services.cashier.ApiCashierService.PrePayConsult），支持咨询抖音支付渠道、先享后付渠道的可用性与营销信息
* 补充前置咨询接口的字段注释和文档说明

v1.0.5 - 2026-08-04
--------------------
* 直连/服务商交易模型（Transaction）新增扣款失败通知字段：ContractId、ErrCode、ErrCodeDes
* 补充直连与服务商开放接口的字段注释和文档说明

v 1.0.4 - 2026-07-10
--------------------
* 新增H5支付中签约下单接口

v 1.0.0 - 2026-01-26
--------------------
* 新增平台证书下载api功能
* 新增平台证书自动更新和验签功能

v 0.0.5 - 2025-09-16
--------------------
* 直联商户部分:  
  * APP纯签约(services.contract.ApiContractService.PreEntrustWeb)
  * H5 预签约(services.contract.ApiContractService.H5EntrustWeb)
  * 查询代扣签约协议(services.contract.ApiContractService.QueryContract)
  * 解约代扣签约协议(services.contract.ApiContractService.DeleteContract)          
  * 申请扣款(services.deduct.ApiDeductService.PayApply)
  * 预约扣费(services.deduct.ApiDeductService.DeductNotify)
* 服务商部分:  
  * 支付中签约下单(services.partnerpay.contract.ApiPartnerContractService.PartnerContractOrder)
  * 查询签约关系(services.partnercontract.ApiPartnerContractOrderService.PartnerQueryContract)
  * 协议解约(services.partnercontract.ApiPartnerContractOrderService.PartnerTerminateContract)
  * 申请扣款(services.deduct.parnter.ApiDeductService.PartnerPayApply)
  * 预约扣费(services.deduct.partner.ApiDeductService.PartnerContractSchedule)
  * 预约扣费结果查询(services.partnerpay.contract.ApiPartnerContractService.PartnerContractScheduleQuery)


v 0.0.4 - 2025-07-04
--------------------
* 消息通知回调（service.callback.Handler.ParseCallback），中 ENCRYPT_TYPE_AES 枚举值由“AES”调整为"AEAD-AES-256-GCM"，匹配线上文档描述

v 0.0.3 - 2025-07-03
--------------------
* 商家账单商家平台新增分账账单下载接口
* 商家账单合作伙伴平台补齐交易账单、资金账单、分账账单下载接口

v 0.0.2 - 2025-05-28
--------------------
* 商户代扣接口（com.douyinpay.api.deduct.ApiDeductService.deduct），响应体增加预支付交易会话标识(prepayId)字段