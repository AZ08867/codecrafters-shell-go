package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
			handleType(target, builtins)
			continue
		}
		// 4. handle echo command
		if strings.HasPrefix(command, "echo ") {
			// fmt.Println(command[5:])
			args := strings.TrimSpace(strings.TrimPrefix(command, "echo "))
			fmt.Println(args)
			continue
		}
		if command == "exit" {
			break
		}
		if _, ok := builtins[command]; ok {
			fmt.Printf("%s is a shell builtin\n", command) // todo
		} else {
			fmt.Printf("%s: not found\n", command)
		}

	}
}

func handleType(target string, builtins map[string]bool) {
	// 1. whether or not builtin
	if builtins[target] {
		fmt.Printf("%s is a shell builtin\n", target)
		return
	}
	// 2. get env
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		fmt.Printf("%s: not found\n", target)
		return
	}
	// 3. range path
	paths := strings.Split(pathEnv, string(os.PathListSeparator))
	for _, dir := range paths {
		if dir == "" {
			continue
		}
		fullPath := filepath.Join(dir, target)
		// for windows
		if runtime.GOOS == "windows" {
			candidates := []string{fullPath, fullPath + ".exe", fullPath + ".bat", fullPath + ".cmd"}
			for _, candidate := range candidates {
				if isExecutable(candidate) {
					fmt.Printf("%s is %s\n", target, candidate)
					return
				}
			}
		} else {
			if isExecutable(fullPath) {
				fmt.Printf("%s is %s\n", target, fullPath)
				return
			}
		}
	}
	fmt.Printf("%s: not found\n", target)
}

func isExecutable(path string) bool {
	file, err := os.Stat(path)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return file.Mode().Perm()&0111 != 0
}
