package antchain

import (
	"sync"

	"github.com/goal-web/application"
)

var service *Service
var once sync.Once

func Default() *Service {
	once.Do(func() {
		service = application.Get("antchain").(*Service)
	})
	return service
}

func CreateAccount(name string) (*Account, error) {
	return Default().CreateAccount(name)
}
