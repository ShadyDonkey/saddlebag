package main

import (
	"fmt"
	"time"

	"github.com/ShadyDonkey/saddlebag/self"
)

func main() {
	fmt.Println(self.Version(), self.Commit(), self.Date().Format(time.DateOnly), self.Channel())
}
