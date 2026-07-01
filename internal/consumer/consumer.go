package consumer

import (
	"fmt"
	"sync"

	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func EmailWorker(id int, ch <-chan types.Recipient, wg *sync.WaitGroup) {
	defer wg.Done()
	
	for recipient := range ch {
		fmt.Println(id, recipient)
	}
}
