package main

import (
	"fmt"
	"time"
)

func main() {
	fmt.Println("hello test pod")
	for {
		time.Sleep(3 * time.Minute)
	}
}
