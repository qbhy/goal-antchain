package antchain

import (
	"encoding/json"

	"github.com/spf13/cast"
)

// ContractCallResponse 合约调用的响应结构体
type ContractCallResponse struct {
	BlockNumber        int64              `json:"blockNumber"`
	ErrorCode          string             `json:"errorCode"`
	GroupId            HashValue          `json:"groupId"`
	LocalTransaction   bool               `json:"localTransaction"`
	MessageType        string             `json:"messageType"`
	SequenceId         int64              `json:"sequenceId"`
	Success            bool               `json:"success"`
	TransactionReceipt TransactionReceipt `json:"transactionReceipt"`
	Transaction        TransactionData    `json:"transaction"`
	TxHash             HashValue          `json:"txHash"`
	// 合约方法输出
	OutRes []any `json:"outRes"`
	// 原来的内容
	Raw string `json:"-"`
}

func (resp *ContractCallResponse) IsSuccess() bool {
	return resp.Success
}

// HashValue 哈希值结构体
type HashValue struct {
	Data  string `json:"data"`
	Empty bool   `json:"empty"`
	Value string `json:"value"`
}

// TransactionReceipt 交易回执结构体
type TransactionReceipt struct {
	GasUsed int64       `json:"gasUsed"`
	Logs    []LogData   `json:"logs"`
	Output  string      `json:"output"`
	Result  interface{} `json:"result"`
	TxIndex int64       `json:"txIndex"`
}

type TransactionData struct {
	Data Transaction `json:"data"`
}
type Transaction struct {
	Success            bool               `json:"success"`
	TransactionReceipt TransactionReceipt `json:"transactionReceipt"`
}

// LogData 日志数据结构体
type LogData struct {
	From    HashValue `json:"from"`
	LogData string    `json:"logData"`
	To      HashValue `json:"to"`
	Topics  []string  `json:"topics"`
}

type NumberResponse struct {
	*ContractCallResponse
	Number uint64 `json:"-"`
}

type BoolResponse struct {
	*ContractCallResponse
	Result bool `json:"-"`
}

type StringResponse struct {
	*ContractCallResponse
	Value string `json:"-"`
}

type NumberArrayResponse struct {
	*ContractCallResponse
	Value []uint64 `json:"-"`
}

// ParseContractResponse 解析合约调用响应
func ParseContractResponse(data string) (*ContractCallResponse, error) {
	var response = ContractCallResponse{Raw: data}
	err := json.Unmarshal([]byte(data), &response)
	if err != nil {
		// 如果不是JSON格式，创建一个错误响应
		return &ContractCallResponse{
			Success:   false,
			ErrorCode: "PARSE_ERROR",
			TransactionReceipt: TransactionReceipt{
				Result: data, // 将原始数据作为结果
			},
		}, nil
	}
	response.Success = response.OutRes != nil
	return &response, nil
}

// ParseBoolResponse 解析布尔值响应
func ParseBoolResponse(data string) (*BoolResponse, error) {
	baseResp, err := ParseContractResponse(data)
	if err != nil {
		return nil, err
	}

	response := &BoolResponse{
		ContractCallResponse: baseResp,
	}

	if response.OutRes != nil {
		response.Result = cast.ToBool(response.OutRes[0])
	}

	return response, nil
}

// ParseStringResponse 解析字符串响应
func ParseStringResponse(data string) (*StringResponse, error) {
	baseResp, err := ParseContractResponse(data)
	if err != nil {
		return nil, err
	}

	response := &StringResponse{
		ContractCallResponse: baseResp,
	}

	if response.OutRes != nil {
		response.Value = cast.ToString(response.OutRes[0])
	}

	return response, nil
}

// ParseNumberResponse 解析字符串响应
func ParseNumberResponse(data string) (*NumberResponse, error) {
	baseResp, err := ParseContractResponse(data)
	if err != nil {
		return nil, err
	}

	response := &NumberResponse{
		ContractCallResponse: baseResp,
	}

	if response.OutRes != nil {
		response.Number = cast.ToUint64(response.OutRes[0])
	}

	return response, nil
}

// ParseNumberArrayResponse 解析数字数组响应
func ParseNumberArrayResponse(data string) (*NumberArrayResponse, error) {
	baseResp, err := ParseContractResponse(data)
	if err != nil {
		return nil, err
	}

	response := &NumberArrayResponse{
		ContractCallResponse: baseResp,
	}

	if response.OutRes != nil {
		err = json.Unmarshal([]byte(response.OutRes[0].(string)), &response.Value)
		if err != nil {
			response.Success = false
			return response, err
		}
	}

	return response, nil
}
