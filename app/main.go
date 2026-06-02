package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	// reader := bufio.NewReader(os.Stdin)
	// for {
	// 	fmt.Print("$ ")
	// 	command, err := reader.ReadString('\n')
	// 	if err != nil {
	// 		break
	// 	}
	// 	fmt.Println(command[:len(command)-1] + command + "not found")
	// }

	fmt.Print("$ ")
	command, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return
	}
	command = command[:len(command)-1]
	fmt.Println(command + ": command not found")
}
