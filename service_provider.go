package antchain

import (
	"fmt"
	"os"

	"github.com/goal-web/contracts"
	"github.com/goal-web/filesystem/adapters"
)

func NewService() contracts.ServiceProvider {
	return ServiceProvider{}
}

type ServiceProvider struct {
}

func (s ServiceProvider) Register(application contracts.Application) {
	application.Singleton("antchain", func(config contracts.Config, fs contracts.FileSystemFactory) *Service {
		svc, err := New(
			config.Get("antchain").(Config),
			fs.Disk("oss").(*adapters.Oss),
		)

		if svc.Config.ContractPath != "" {
			// 读取 bin 文件部署合约
			binData, err := os.ReadFile(svc.Config.ContractPath)
			if err != nil {
				panic(fmt.Errorf("读取合约 bin 文件失败: %w", err))
			}
			//部署合约
			res, err := svc.DeployDigitalArtifactContract(svc.Config.ContractName, string(binData))

			if err != nil {
				panic(fmt.Errorf("部署合约失败: %w", err))
			}

			fmt.Println(res)
		}

		if err != nil {
			panic(err)
		}
		return svc
	})
}

func (s ServiceProvider) Start() error {
	// service = application.Get("antchain").(*Service)
	return nil
}

func (s ServiceProvider) Stop() {
}
