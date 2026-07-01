package main

import (
	"log"
	"sync"

	"github.com/amaan-ur-rahemen/hayabusa/internal/consumer"
	"github.com/amaan-ur-rahemen/hayabusa/internal/producer"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func main() {
	recipientChannel := make(chan types.Recipient)

	go func() {
		err := producer.LoadRecipients("email.csv", recipientChannel)
		if err != nil {
			log.Fatal(err)
		}
	}()

	var wg sync.WaitGroup
	workerCount := 5

	for i := range workerCount {
		wg.Add(1)
		go consumer.EmailWorker(i+1, recipientChannel, &wg)
	}

	wg.Wait()
}
