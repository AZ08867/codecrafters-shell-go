package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	// way 1

	// reader := bufio.NewReader(os.Stdin)
	// for {
	// 	fmt.Print("$ ")
	// 	command, err := reader.ReadString('\n')
	// 	if err != nil {
	// 		break
	// 	}
	// 	if command == "" {
	// 		continue
	// 	}
	// 	fmt.Println(command[:len(command)-1] + ": command not found")
	// }

	// way 2
	fmt.Print("$ ")
	command, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return
	}
	command = command[:len(command)-1]
	fmt.Println(command + ": command not found")
}
