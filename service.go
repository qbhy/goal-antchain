package antchain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/goal-web/filesystem/adapters"
	sdkclient "github.com/qbhy/goal-antchain/restclient-go-sdk/client"
	"github.com/qbhy/goal-antchain/restclient-go-sdk/model"
	sdkresp "github.com/qbhy/goal-antchain/restclient-go-sdk/response"
	"github.com/rs/xid"
	"github.com/springmove/sptty"
	"gopkg.in/resty.v1"
)

// Service 封装蚂蚁链 REST SDK
type Service struct {
	*sdkclient.RestClient
	Config Config
	oss    *adapters.Oss
	http   *resty.Client
	mutex  sync.Mutex
}

// New 创建 Service，并将配置写入 SDK 需要的 JSON 文件后初始化 RestClient
func New(cfg Config, oss *adapters.Oss) (*Service, error) {
	// 兜底默认值
	if cfg.MaxIdleConns == 0 {
		cfg.MaxIdleConns = 100
	}
	if cfg.IdleConnTimeout == 0 {
		cfg.IdleConnTimeout = 90
	}
	if cfg.RetryMaxAttempts == 0 {
		cfg.RetryMaxAttempts = 3
	}
	if cfg.BackOffPeriod == 0 {
		cfg.BackOffPeriod = 200
	}
	// 生成临时 JSON 配置文件，并传入 SDK（不需要外部传入路径）
	tempPath, err := writeSDKConfigTemp(cfg)
	if err != nil {
		return nil, err
	}

	cli, err := sdkclient.NewRestClient(tempPath)
	if err != nil {
		return nil, err
	}
	return &Service{
		RestClient: cli,
		Config:     cfg,
		oss:        oss,
		http:       sptty.CreateHttpClient(sptty.DefaultHttpClientConfig()),
	}, nil
}

// writeSDKConfigTemp 写入 SDK 需要的 JSON 配置到临时文件，并返回路径
func writeSDKConfigTemp(cfg Config) (string, error) {
	payload := map[string]any{
		"RestUrl":          cfg.RestUrl,
		"AccessId":         cfg.AccessId,
		"AccessSecret":     cfg.AccessSecretPath,
		"MaxIdleConns":     cfg.MaxIdleConns,
		"IdleConnTimeout":  cfg.IdleConnTimeout,
		"RetryMaxAttempts": cfg.RetryMaxAttempts,
		"BackOffPeriod":    cfg.BackOffPeriod,
		"Debug":            cfg.Debug, // 传递 Debug 配置给 SDK
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal rest-config.json failed: %w", err)
	}

	f, err := os.CreateTemp("", "antchain-rest-config-*.json")
	if err != nil {
		return "", fmt.Errorf("create temp config failed: %w", err)
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("write temp config failed: %w", err)
	}
	if err = f.Close(); err != nil {
		return "", fmt.Errorf("close temp config failed: %w", err)
	}
	return f.Name(), nil
}

// CreateAccount 本地生成账户（secp256k1），上传到 oss 和蚂蚁链，返回账户结构与地址
func (s *Service) CreateAccount(name string) (*Account, error) {
	acc, err := CreateLocalAccount(name)
	if s.oss != nil && acc != nil {
		if err = s.oss.Put(fmt.Sprintf("accounts/%s.json", acc.Address), acc.MarshalJSON()); err != nil {
			return nil, fmt.Errorf("创建账户失败[oss]: %v", err)
		}
	}

	if acc != nil {
		res, err := s.CreateAccountWithKmsId(s.Config.BizId, acc.Address, name, s.Config.TenantId, s.Config.KmsId)

		if err != nil {
			return nil, fmt.Errorf("创建账户失败[antchain]: %v", err)
		}

		if !res.Success {
			return nil, fmt.Errorf("创建账户失败[antchain]: %v", res.Data)
		}
	}

	return acc, err
}

// debugLog 打印调试日志
func (s *Service) debugLog(format string, args ...interface{}) {
	if s.Config.Debug {
		log.Printf("[AntChain Debug] "+format, args...)
	}
}

// CheckAndRefreshToken 检查并刷新 RestToken
// 如果 token 将在10分钟内过期，则刷新 token
func (s *Service) CheckAndRefreshToken() (bool, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	// 如果 token 为空，直接返回
	if s.RestToken == "" {
		s.debugLog("RestToken 为空，跳过刷新")
		return false, nil
	}

	// 解析 JWT token
	parts := strings.Split(s.RestToken, ".")
	if len(parts) != 3 {
		return false, fmt.Errorf("invalid JWT token format")
	}

	// 解码 payload (第二部分)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// 尝试标准 base64 解码
		payload, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return false, fmt.Errorf("failed to decode JWT payload: %w", err)
		}
	}

	// 解析 JSON
	var claims map[string]interface{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return false, fmt.Errorf("failed to parse JWT claims: %w", err)
	}

	// 获取过期时间 (exp 字段)
	exp, ok := claims["exp"]
	if !ok {
		s.debugLog("JWT token 中没有 exp 字段，跳过刷新")
		return false, nil
	}

	// 转换过期时间
	var expTime time.Time
	switch v := exp.(type) {
	case float64:
		expTime = time.Unix(int64(v), 0)
	case int64:
		expTime = time.Unix(v, 0)
	case int:
		expTime = time.Unix(int64(v), 0)
	default:
		return false, fmt.Errorf("unexpected exp type: %T", exp)
	}

	// 检查是否在10分钟内过期
	now := time.Now()
	timeUntilExpiry := expTime.Sub(now)

	s.debugLog("Token 过期时间: %s, 剩余时间: %v", expTime.Format(time.RFC3339), timeUntilExpiry)

	// 如果小于2分钟，则刷新
	if timeUntilExpiry < 2*time.Minute {
		s.debugLog("Token 将在2分钟内过期，开始刷新...")
		err = s.Shake()
		return err == nil, err
	}

	s.debugLog("Token 还有足够时间，无需刷新")
	return false, nil
}

// getRestToken 获取 REST 接口的 Token（并发安全）
func (s *Service) getRestToken() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.RestToken
}

// callContractWithDebug 包装 CallContract 方法，添加调试日志
func (s *Service) callContractWithDebug(bizId, orderId, account, tenantID, contractName, methodSignature, inputParamListStr, outTypes, kmsID string, isLocal bool, gas int64) (*sdkresp.BaseResp, error) {
	s.debugLog("CallContract Request - BizId: %s, OrderId: %s, Account: %s, TenantID: %s, ContractName: %s, MethodSignature: %s, InputParams: %s, OutTypes: %s, KmsID: %s, IsLocal: %v, Gas: %d",
		bizId, orderId, account, tenantID, contractName, methodSignature, inputParamListStr, outTypes, kmsID, isLocal, gas)

	// 使用并发安全的方法获取 token
	token := s.getRestToken()

	resp, err := s.CallContractViaHttp(&ReqAnsycCallContract{
		AccessId:          s.Config.AccessId,
		OrderId:           orderId,
		Bizid:             bizId,
		Account:           account,
		ContractName:      contractName,
		MethodSignature:   methodSignature,
		MykmsKeyId:        kmsID,
		Method:            "CALLCONTRACTBIZ",
		InputParamListStr: inputParamListStr,
		OutTypes:          outTypes,
		Tenantid:          tenantID,
		Token:             token,
	})

	if err != nil {
		s.debugLog("CallContract Error: %v", err)
	} else {
		s.debugLog("CallContract Response: %+v", resp)
	}

	return resp, err
}

// 以下方法重写 RestClient 的导出方法，添加 debug 日志输出

// CallContract 重写 RestClient.CallContract 方法，添加 debug 日志
func (s *Service) CallContract(bizid, orderId, account, tenantId, contractName, methodSignature, inputParamListStr, outTypes, kmsId string, isLocal bool, gas int64) (sdkresp.BaseResp, error) {
	resp, err := s.RestClient.CallContract(bizid, orderId, account, tenantId, contractName, methodSignature, inputParamListStr, outTypes, kmsId, isLocal, gas)
	return resp, err
}

type ReqQueryReceipt struct {
	Method   string `json:"method"`
	AccessId string `json:"accessId"`
	Bizid    string `json:"bizid"`
	Token    string `json:"token"`
	Hash     string `json:"hash"`
}

type ResultQueryResult struct {
	Output string `json:"output"`
}

func (s *ResultQueryResult) DecodeOutput() string {
	decodedBytes, err := base64.StdEncoding.DecodeString(s.Output)
	if err != nil {
		fmt.Println("decode base64 error:", err)
		return ""
	}

	return hex.EncodeToString(decodedBytes)
}

type ReqAnsycCallContract struct {
	AccessId          string `json:"accessId"`
	OrderId           string `json:"orderId"`
	Bizid             string `json:"bizid"`
	Account           string `json:"account"`
	ContractName      string `json:"contractName"`
	MethodSignature   string `json:"methodSignature"`
	MykmsKeyId        string `json:"mykmsKeyId"`
	Method            string `json:"method"`
	InputParamListStr string `json:"inputParamListStr"`
	OutTypes          string `json:"outTypes"`
	Tenantid          string `json:"tenantid"`
	Token             string `json:"token"`
	SecretKey         string `json:"secretKey"`
}

// CallContractViaHttp 重写 RestClient.CallContract 方法，添加 debug 日志
func (s *Service) CallContractViaHttp(req *ReqAnsycCallContract) (*sdkresp.BaseResp, error) {

	req.AccessId = s.Config.AccessId
	req.Method = "CALLCONTRACTBIZ"

	// 使用 NewRequest() 每次创建新的请求实例，确保并发安全
	r := resty.New().R().
		SetHeader("content-type", "application/json;charset=UTF-8").
		SetBody(req)
	url := fmt.Sprintf("%s/api/contract/chainCallForBiz", s.Config.RestUrl)
	resp, err := r.Post(url)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("%+v", string(resp.Body()))
	}

	respBody := sdkresp.BaseResp{}
	if err := json.Unmarshal(resp.Body(), &respBody); err != nil {
		return nil, err
	}

	if !respBody.Success {
		return nil, fmt.Errorf("%+v", respBody)
	}

	return &respBody, nil

}

// ChainCall 重写 RestClient.ChainCall 方法，添加 debug 日志
func (s *Service) ChainCall(hash, bizid, requestStr string, method model.Method) (sdkresp.BaseResp, error) {
	s.debugLog("ChainCall Request - Hash: %s, BizId: %s, RequestStr: %s, Method: %+v", hash, bizid, requestStr, method)

	resp, err := s.RestClient.ChainCall(hash, bizid, requestStr, method)

	if err != nil {
		s.debugLog("ChainCall Error: %v", err)
	} else {
		s.debugLog("ChainCall Response: %+v", resp)
	}

	return resp, err
}

// ChainCallForBiz 重写 RestClient.ChainCallForBiz 方法，添加 debug 日志
func (s *Service) ChainCallForBiz(param model.CallRestBizParam) (sdkresp.BaseResp, error) {
	s.debugLog("ChainCallForBiz Request - Param: %+v", param)

	resp, err := s.RestClient.ChainCallForBiz(param)

	if err != nil {
		s.debugLog("ChainCallForBiz Error: %v", err)
	} else {
		s.debugLog("ChainCallForBiz Response: %+v", resp)
	}

	return resp, err
}

// CreateAccountWithKmsId 重写 RestClient.CreateAccountWithKmsId 方法，添加 debug 日志
func (s *Service) CreateAccountWithKmsId(bizid, orderId, account, tenantId, kmsId string) (sdkresp.BaseResp, error) {
	s.debugLog("CreateAccountWithKmsId Request - BizId: %s, OrderId: %s, Account: %s, TenantId: %s, KmsId: %s", bizid, orderId, account, tenantId, kmsId)

	resp, err := s.RestClient.CreateAccountWithKmsId(bizid, orderId, account, tenantId, kmsId)

	if err != nil {
		s.debugLog("CreateAccountWithKmsId Error: %v", err)
	} else {
		s.debugLog("CreateAccountWithKmsId Response: %+v", resp)
	}

	return resp, err
}

// DeployContract 重写 RestClient.DeployContract 方法，添加 debug 日志
func (s *Service) DeployContract(bizid, orderId, account, tenantId, kmsId, contractName, contractCode string, gas int64) (sdkresp.BaseResp, error) {
	s.debugLog("DeployContract Request - BizId: %s, OrderId: %s, Account: %s, TenantId: %s, KmsId: %s, ContractName: %s, ContractCode: %s, Gas: %d",
		bizid, orderId, account, tenantId, kmsId, contractName, contractCode, gas)

	resp, err := s.RestClient.DeployContract(bizid, "mkld_"+orderId, account, tenantId, kmsId, contractName, contractCode, gas)

	if err != nil {
		s.debugLog("DeployContract Error: %v", err)
	} else {
		s.debugLog("DeployContract Response: %+v", resp)
	}

	return resp, err
}

// Deposit 重写 RestClient.Deposit 方法，添加 debug 日志
func (s *Service) Deposit(bizid, orderId, account, tenantId, content, mykmsKeyId string, gas int64) (sdkresp.BaseResp, error) {
	s.debugLog("Deposit Request - BizId: %s, OrderId: %s, Account: %s, TenantId: %s, Content: %s, KmsKeyId: %s, Gas: %d",
		bizid, orderId, account, tenantId, content, mykmsKeyId, gas)

	resp, err := s.RestClient.Deposit(bizid, orderId, account, tenantId, content, mykmsKeyId, gas)

	if err != nil {
		s.debugLog("Deposit Error: %v", err)
	} else {
		s.debugLog("Deposit Response: %+v", resp)
	}

	return resp, err
}

// DepositSyncWithTransaction 重写 RestClient.DepositSyncWithTransaction 方法，添加 debug 日志
func (s *Service) DepositSyncWithTransaction(bizid, orderId, account, tenantId, content, mykmsKeyId string, gas int64) (sdkresp.BaseResp, error) {
	s.debugLog("DepositSyncWithTransaction Request - BizId: %s, OrderId: %s, Account: %s, TenantId: %s, Content: %s, KmsKeyId: %s, Gas: %d",
		bizid, orderId, account, tenantId, content, mykmsKeyId, gas)

	resp, err := s.RestClient.DepositSyncWithTransaction(bizid, orderId, account, tenantId, content, mykmsKeyId, gas)

	if err != nil {
		s.debugLog("DepositSyncWithTransaction Error: %v", err)
	} else {
		s.debugLog("DepositSyncWithTransaction Response: %+v", resp)
	}

	return resp, err
}

// QueryAccount 重写 RestClient 的 QueryAccount 方法，添加 debug 日志
func (s *Service) QueryAccount(bizid, account string) (sdkresp.BaseResp, error) {
	s.debugLog("QueryAccount 请求参数 - BizId: %s, Account: %s", bizid, account)

	resp, err := s.RestClient.QueryAccount(bizid, account)

	if err != nil {
		s.debugLog("QueryAccount 错误: %v", err)
	} else {
		s.debugLog("QueryAccount 响应: %+v", resp)
	}

	return resp, err
}

// QueryReceipt 重写 RestClient.QueryReceipt 方法，添加 debug 日志
func (s *Service) QueryReceipt(bizid, hash string) (sdkresp.BaseResp, error) {
	s.debugLog("QueryReceipt Request - BizId: %s, Hash: %s", bizid, hash)

	resp, err := s.RestClient.QueryReceipt(bizid, hash)

	if err != nil {
		s.debugLog("QueryReceipt Error: %v", err)
	} else {
		s.debugLog("QueryReceipt Response: %+v", resp)
	}

	return resp, err
}

// QueryTransaction 重写 RestClient 的 QueryTransaction 方法，添加 debug 日志
func (s *Service) QueryTransaction(bizid, hash string) (sdkresp.BaseResp, error) {
	s.debugLog("QueryTransaction 请求参数 - BizId: %s, Hash: %s", bizid, hash)

	resp, err := s.RestClient.QueryTransaction(bizid, hash)

	if err != nil {
		s.debugLog("QueryTransaction 错误: %v", err)
	} else {
		s.debugLog("QueryTransaction 响应: %+v", resp)
	}

	return resp, err
}

// MultipleQueryReceipt 重写 RestClient.MultipleQueryReceipt 方法，添加 debug 日志
func (s *Service) MultipleQueryReceipt(bizid, hash string) (sdkresp.BaseResp, error) {
	s.debugLog("MultipleQueryReceipt Request - BizId: %s, Hash: %s", bizid, hash)

	resp, err := s.RestClient.MultipleQueryReceipt(bizid, hash)

	if err != nil {
		s.debugLog("MultipleQueryReceipt Error: %v", err)
	} else {
		s.debugLog("MultipleQueryReceipt Response: %+v", resp)
	}

	return resp, err
}

// MultipleQueryTransaction 重写 RestClient.MultipleQueryTransaction 方法，添加 debug 日志
func (s *Service) MultipleQueryTransaction(bizid, hash string) (sdkresp.BaseResp, error) {
	s.debugLog("MultipleQueryTransaction Request - BizId: %s, Hash: %s", bizid, hash)

	resp, err := s.RestClient.MultipleQueryTransaction(bizid, hash)

	if err != nil {
		s.debugLog("MultipleQueryTransaction Error: %v", err)
	} else {
		s.debugLog("MultipleQueryTransaction Response: %+v", resp)
	}

	return resp, err
}

// CreateQueryAccountParam 重写 RestClient.CreateQueryAccountParam 方法，添加 debug 日志
func (s *Service) CreateQueryAccountParam(queryAccount string) (model.ClientParam, error) {
	s.debugLog("CreateQueryAccountParam Request - QueryAccount: %s", queryAccount)

	param, err := s.RestClient.CreateQueryAccountParam(queryAccount)

	if err != nil {
		s.debugLog("CreateQueryAccountParam Error: %v", err)
	} else {
		s.debugLog("CreateQueryAccountParam Response: %+v", param)
	}

	return param, err
}

// 基础合约方法封装

// CallContractSimple 简化的合约调用方法，使用默认配置
func (s *Service) CallContractSimple(methodSignature, inputParamListStr, outTypes, account string) (*sdkresp.BaseResp, error) {
	if account == "" {
		account = s.Config.DefaultAccount // 默认账户
	}
	// 使用配置中的默认值
	bizId := s.Config.BizId
	orderId := fmt.Sprintf("order_%s_%s", methodSignature, xid.New().String()) // 生成唯一的订单ID
	tenantId := s.Config.TenantId
	contractName := s.Config.ContractName // 使用配置中的合约名称
	kmsId := s.Config.KmsId
	isLocal := true // 查询操作使用本地调用
	gas := int64(0) // 默认gas

	resp, err := s.callContractWithDebug(bizId, orderId, account, tenantId, contractName, methodSignature, inputParamListStr, outTypes, kmsId, isLocal, gas)
	return resp, err
}

// DeployDigitalArtifactContract 部署藏品合约
func (s *Service) DeployDigitalArtifactContract(contractName, contractCode string) (*sdkresp.BaseResp, error) {
	// 读取编译好的合约字节码

	bizId := s.Config.BizId
	orderId := fmt.Sprintf("deploy_digital_artifact_%s", xid.New().String())
	account := s.Config.DefaultAccount
	tenantId := s.Config.TenantId
	kmsId := s.Config.KmsId
	gas := int64(5000000) // 部署合约需要更多gas

	resp, err := s.DeployContract(bizId, orderId, account, tenantId, kmsId, contractName, contractCode, gas)
	return &resp, err
}

func getParams(args ...any) string {
	var params []interface{}
	for _, arg := range args {
		params = append(params, arg)
	}
	inputParamListBytes, err := json.Marshal(params)

	if err != nil {
		panic(fmt.Errorf("marshal params failed: %v", err))
	}

	return string(inputParamListBytes) // [1, {"hash": "xxx"}]
}

// 将账户地址转成 Identity 类型
func accountToIdentity(address string) any {
	hash := sha256.Sum256([]byte(address))
	accountBase64 := base64.StdEncoding.EncodeToString(hash[:])
	return map[string]any{"data": accountBase64, "empty": false, "value": accountBase64}
}
