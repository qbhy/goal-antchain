package antchain

// Config 合约接口文档: ./合约.md
// Config 适配 goal 框架的蚂蚁链 SDK 配置
type Config struct {
	RestUrl          string
	AccessId         string
	AccessSecretPath string
	ContractName     string
	DefaultAccount   string

	ContractPath string

	BizId            string
	TenantId         string
	KmsId            string
	MaxIdleConns     int
	IdleConnTimeout  int
	RetryMaxAttempts int
	BackOffPeriod    int
	Debug            bool // 是否开启调试模式，打印所有请求和响应
}
