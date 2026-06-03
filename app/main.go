package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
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
		"pwd":  true,
		"cd":   true,
	}
	for {
		fmt.Print("$ ")
		command, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		// command = command[:len(command)-1] // if use linux
		// command = strings.TrimRight(command, "\r\n")
		command = strings.TrimSpace(command)
		if command == "" {
			continue
		}
		args := parseArgs(command)
		if len(args) == 0 {
			continue
		}
		cmd := args[0]
		switch cmd {
		case "exit":
			return
		case "echo":
			builtinEcho(args)
		case "pwd":
			builtinPwd()
		case "cd":
			builtinCd(args)
		case "type":
			if len(args) < 2 {
				fmt.Println("type: missing argument")
			} else {
				builtinType(args[1], builtins)
			}
		default:
			executeExternalCommand(args[1], builtins)
		}

		// if after, found := strings.CutPrefix(command, "type "); found {
		// 	target := strings.TrimSpace(after)
		// 	if target == "" {
		// 		fmt.Println("type: missing argument")
		// 		continue
		// 	}
		// 	builtinType(target, builtins)
		// 	continue
		// }
		// if command == "pwd" {
		// 	builtinPwd()
		// 	continue
		// }
		// if command == "cd" {
		// 	builtinCd([]string{"cd"})
		// 	continue
		// }
		// if after, found := strings.CutPrefix(command, "cd "); found {
		// 	path := strings.TrimSpace(after)
		// 	builtinCd([]string{"cd", path})
		// 	continue
		// }
		// if after, found := strings.CutPrefix(command, "echo "); found {
		// 	// fmt.Println(command[5:])
		// 	args := strings.TrimSpace(after)
		// 	fmt.Println(args)
		// 	continue
		// }
		// if command == "exit" {
		// 	break
		// }
		// executeExternalCommand(command, builtins)
	}
}

func builtinEcho(args []string) {
	fmt.Println(strings.Join(args[1:], " "))
}

func parseArgs(input string) []string {
	var args []string
	var current strings.Builder
	inQuote := false
	hasArg := false
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inQuote {
			if ch == '\'' {
				inQuote = false
				hasArg = true
			} else {
				current.WriteByte(ch)
			}
		} else {
			if ch == '\'' {
				inQuote = true
				hasArg = true
			} else if ch == ' ' || ch == '\t' {
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
			} else {
				current.WriteByte(ch)
			}
		}
	}
	if hasArg || current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
}

func builtinCd(args []string) {
	if len(args) < 2 {
		fmt.Println("cd: expected one argument")
		return
	}
	dir := args[1]
	if strings.HasPrefix(dir, "~") {
		home := os.Getenv("HOME")
		if home == "" {
			fmt.Println("cd: HOME not set")
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[1:])
		}
	}
	if err := os.Chdir(dir); err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("cd: %s: No such file or directory\n", dir)
		} else {
			fmt.Printf("cd: %s: %v\n", dir, err)
		}
	}
}

func builtinPwd() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("pwd: error")
		return
	}
	fmt.Println(cwd)
}

// ==================handle type command========================
func builtinType(target string, builtins map[string]bool) {
	// 1. whether or not builtin
	if builtins[target] {
		fmt.Printf("%s is a shell builtin\n", target)
		return
	}

	if fullPath := findExecutable(target); fullPath != "" {
		fmt.Printf("%s is %s\n", target, fullPath)
	} else {
		fmt.Printf("%s: not found\n", target)
	}
}

func isExecutable(path string) bool {
	file, err := os.Stat(path)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return file.Mode().Perm()&0o111 != 0
}

func executeExternalCommand(cmdLine string, builtins map[string]bool) {
	parts := strings.Fields(cmdLine)
	if len(parts) == 0 {
		return
	}
	command := parts[0]
	args := parts[1:]
	if builtins[command] {
		fmt.Printf("%s is a shell builtin\n", command)
		return
	}
	fullPath := findExecutable(command)
	if fullPath == "" {
		fmt.Printf("%s: not found\n", command)
		return
	}

	cmd := exec.Command(fullPath, args...)
	cmd.Args = append([]string{command}, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
	}
}

func findExecutable(target string) string {
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return ""
	}
	for dir := range strings.SplitSeq(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		fullPath := filepath.Join(dir, target)
		// for windows
		if runtime.GOOS == "windows" {
			candidates := []string{fullPath, fullPath + ".exe", fullPath + ".bat", fullPath + ".cmd"}
			for _, candidate := range candidates {
				if isExecutable(candidate) {
					return candidate
				}
			}
		} else if isExecutable(fullPath) {
			return fullPath
		}
	}
	return ""
}
