package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	reader := bufio.NewReader(os.Stdin)
	// 1. define built-in command
	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
	}
	for {
		fmt.Print("$ ")
		command, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		// command = command[:len(command)-1] // if use linux
		// command = strings.TrimRight(command, "\r\n")
		// 2. clean input
		command = strings.TrimSpace(command)
		if command == "" {
			continue
		}
		// 3. handle type command
		if strings.HasPrefix(command, "type ") {
			target := strings.TrimSpace(strings.TrimPrefix(command, "type "))
			if target == "" {
				fmt.Println("type: missing argument")
				continue
			}
			if builtins[target] {
				fmt.Printf("%s is a shell builtin\n", target)
			} else {
				fmt.Printf("%s: not found\n", target)
			}
			continue
		}
		// 4. handle echo command
		if strings.HasPrefix(command, "echo ") {
			// fmt.Println(command[5:])
			args := strings.TrimSpace(strings.TrimPrefix(command, "echo "))
			fmt.Println(args)
			continue
		}

		// 5. handle exit command
		if command == "exit" {
			break
		}
		// 6. handle normal command
		if _, ok := builtins[command]; ok {
			fmt.Printf("%s is a shell builtin\n", command) // todo
		} else {
			fmt.Printf("%s: not found\n", command)
		}
	}
}
