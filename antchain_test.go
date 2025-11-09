package antchain

// 安装依赖:
// go get -v github.com/springmove/sptty@v0.1.14

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/qbhy/goal-antchain/restclient-go-sdk/response"
	"github.com/springmove/sptty"
	"gopkg.in/resty.v1"
)

func Sign(plain, priKey string) (string, error) {
	h := sha256.New()
	h.Write([]byte(plain))
	d := h.Sum(nil)

	privateKey, err := getPrivateKey(priKey)
	if err != nil {
		return "", err
	}
	sig, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, d)
	if err != nil {
		return "", fmt.Errorf("fail to SignPKCS1v15 plain:%+v priKey:%+v err:%+v", plain, priKey, err)
	}

	return fmt.Sprintf("%x", sig), nil
}

func getPrivateKey(priKey string) (*rsa.PrivateKey, error) {
	priv, err := os.ReadFile(priKey)
	if err != nil {
		return nil, fmt.Errorf("fail to read priKey priKey:%+v err:%+v", priKey, err)
	}

	privPem, _ := pem.Decode(priv)
	if privPem == nil {
		return nil, fmt.Errorf("RSA private key is illegal,please check key")
	}
	var privPemBytes []byte
	if privPem.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("RSA private key is of the wrong type,actual Pem Type:%+v expect Pem Type:%+v", privPem.Type, "PRIVATE KEY")
	}
	privPemBytes = privPem.Bytes
	var parsedKey interface{}
	if parsedKey, err = x509.ParsePKCS1PrivateKey(privPemBytes); err != nil {
		if parsedKey, err = x509.ParsePKCS8PrivateKey(privPemBytes); err != nil { // note this returns type `interface{}`
			return nil, err
		}
	}
	var privateKey *rsa.PrivateKey
	var ok bool
	privateKey, ok = parsedKey.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("unable to convert to RSA private key")
	}

	return privateKey, nil
}

func (s *ResultQueryResult) DecodeOutput() string {
	decodedBytes, err := base64.StdEncoding.DecodeString(s.Output)
	if err != nil {
		fmt.Println("decode base64 error:", err)
		return ""
	}

	return hex.EncodeToString(decodedBytes)
}

type AntChainBaas struct {
	http       *resty.Client
	accessId   string
	secretFile string
	baseUrl    string
}

func (s *AntChainBaas) Init() error {
	s.http = sptty.CreateHttpClient(sptty.DefaultHttpClientConfig())
	return nil
}

// 异步调用solidity合约
func (s *AntChainBaas) AnsycCallContract(req *ReqAnsycCallContract) (*response.BaseResp, error) {

	req.AccessId = s.accessId
	req.Method = "CALLCONTRACTBIZASYNC"

	r := s.http.R().
		SetHeader("content-type", "application/json;charset=UTF-8").
		SetBody(req)
	url := fmt.Sprintf("%s/api/contract/chainCallForBiz", s.baseUrl)
	resp, err := r.Post(url)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("%+v", string(resp.Body()))
	}

	respBody := response.BaseResp{}
	if err := json.Unmarshal(resp.Body(), &respBody); err != nil {
		return nil, err
	}

	if !respBody.Success {
		return nil, fmt.Errorf("%+v", respBody)
	}

	return &respBody, nil

}

// 查询异步调用合约交易回执
func (s *AntChainBaas) QueryReceipt(req *ReqQueryReceipt) (*response.BaseResp, error) {

	req.AccessId = s.accessId
	req.Method = "QUERYRECEIPT"

	r := s.http.R().
		SetHeader("content-type", "application/json;charset=UTF-8").
		SetBody(req)
	url := fmt.Sprintf("%s/api/contract/chainCall", s.baseUrl)
	resp, err := r.Post(url)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("%+v", string(resp.Body()))
	}

	respBody := response.BaseResp{}
	if err := json.Unmarshal(resp.Body(), &respBody); err != nil {
		return nil, err
	}

	if !respBody.Success {
		return nil, fmt.Errorf("%+v", respBody)
	}

	return &respBody, nil
}

// 获得令牌
func (s *AntChainBaas) HandShakeToken() (string, error) {

	ts, secret, err := s.generateSecret()
	if err != nil {
		return "", err
	}

	r := s.http.R().
		SetHeader("content-type", "application/json;charset=UTF-8").
		SetBody(map[string]string{
			"accessId": s.accessId,
			"time":     ts,
			"secret":   secret,
		})
	url := fmt.Sprintf("%s/api/contract/shakeHand", s.baseUrl)
	resp, err := r.Post(url)

	if err != nil {
		return "", err
	}

	if resp.StatusCode() != http.StatusOK {
		return "", fmt.Errorf("%+v", string(resp.Body()))
	}

	respBody := response.BaseResp{}
	if err := json.Unmarshal(resp.Body(), &respBody); err != nil {
		return "", err
	}

	if !respBody.Success {
		return "", fmt.Errorf("%s", respBody.Code)
	}

	return respBody.Data, nil
}

func (s *AntChainBaas) generateSecret() (string, string, error) {
	ts := fmt.Sprintf("%v", time.Now().UnixNano()/1e6)
	secret, err := Sign(fmt.Sprintf("%s%s", s.accessId, ts), s.secretFile)
	if err != nil {
		return "", "", nil
	}

	return ts, secret, nil
}

var antchainBaas *AntChainBaas

func getAntChainBaas() (*AntChainBaas, error) {
	if antchainBaas == nil {
		antchainBaas = &AntChainBaas{
			accessId:   "2b0994eb-da2b-43c9-a798-a38012957f67",
			secretFile: "./access.key",
			baseUrl:    "https://rest.baas.alipay.com",
		}
		if err := antchainBaas.Init(); err != nil {
			return nil, err
		}
	}

	return antchainBaas, nil
}

// accountID: f3dfa1a9a005f1c77345f7d11dc2f583a3822a654b97987f986d78a058ea34e3
func TestHandshake(t *testing.T) {

	baas, err := getAntChainBaas()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	token, err := baas.HandShakeToken()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	fmt.Printf("Token: %s\n", token)
}

// 测试合约mint方法
func TestAnsycCallContractMint(t *testing.T) {
	baas, err := getAntChainBaas()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	token, err := baas.HandShakeToken()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	orderID := sptty.GenerateUID()
	accountID := "f3dfa1a9a005f1c77345f7d11dc2f583a3822a654b97987f986d78a058ea34e3"
	req := ReqAnsycCallContract{
		OrderId:           orderID,
		Bizid:             "51782a8ae73d4a20951a6b5275b5b9e1",
		Account:           "TestUser1_UBILo",
		ContractName:      "test3",
		MethodSignature:   "mint(uint256,identity)",
		MykmsKeyId:        "qo1D3YxyCRIUAMBQ1760588441994",
		InputParamListStr: getParams(106, accountToIdentity(accountID)),
		OutTypes:          `["bool"]`,
		Tenantid:          "CRIUAMBQ",
		Token:             token,
	}

	resp, err := baas.AnsycCallContract(&req)
	if err != nil {
		fmt.Printf("AnsycCallContract Err: %s\n", err.Error())
		return
	}

	fmt.Printf("mint 异步交易hash: %s\n", resp.Data)

	reqQueryReceipt := ReqQueryReceipt{
		Hash:  resp.Data,
		Bizid: "51782a8ae73d4a20951a6b5275b5b9e1",
		Token: token,
	}

	respReceipt, err := baas.QueryReceipt(&reqQueryReceipt)
	if err != nil {
		fmt.Printf("QueryReceipt Err: %s\n", err.Error())
		return
	}

	result := ResultQueryResult{}
	_ = json.Unmarshal([]byte(respReceipt.Data), &result)

	fmt.Printf("mint 查询交易结果: %s\n", result.DecodeOutput())
}

// 测试合约getcount方法
func TestAnsycCallContractGetAccount(t *testing.T) {

	baas, err := getAntChainBaas()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	token, err := baas.HandShakeToken()
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	orderID := sptty.GenerateUID()
	accountID := "f3dfa1a9a005f1c77345f7d11dc2f583a3822a654b97987f986d78a058ea34e3"
	req := ReqAnsycCallContract{
		OrderId:           orderID,
		Bizid:             "51782a8ae73d4a20951a6b5275b5b9e1",
		Account:           "TestUser1_UBILo",
		ContractName:      "test3",
		MethodSignature:   "getCount(identity)",
		MykmsKeyId:        "qo1D3YxyCRIUAMBQ1760588441994",
		InputParamListStr: getParams(accountToIdentity(accountID)),
		OutTypes:          "[\"uint256\"]",
		Tenantid:          "CRIUAMBQ",
		Token:             token,
	}

	resp, err := baas.AnsycCallContract(&req)
	if err != nil {
		fmt.Printf("AnsycCallContract Err: %s\n", err.Error())
		return
	}

	fmt.Printf("getCount 异步交易hash: %s\n", resp.Data)

	reqQueryReceipt := ReqQueryReceipt{
		Hash:  resp.Data,
		Bizid: "51782a8ae73d4a20951a6b5275b5b9e1",
		Token: token,
	}

	respReceipt, err := baas.QueryReceipt(&reqQueryReceipt)
	if err != nil {
		fmt.Printf("QueryReceipt Err: %s\n", err.Error())
		return
	}

	result := ResultQueryResult{}
	_ = json.Unmarshal([]byte(respReceipt.Data), &result)

	fmt.Printf("getCount 查询交易结果: %s\n", result.DecodeOutput())
}
