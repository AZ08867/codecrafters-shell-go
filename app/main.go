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
			executeExternalCommand(args, builtins)
		}
	}
}

func builtinEcho(args []string) {
	fmt.Println(strings.Join(args[1:], " "))
}

func parseArgs(input string) []string {
	var args []string
	var current strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	hasArg := false
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inSingleQuote {
			if ch == '\'' {
				inSingleQuote = false
				hasArg = true
			} else {
				current.WriteByte(ch)
			}
		} else if inDoubleQuote {
			if ch == '\\' && i+1 < len(input) {
				next := input[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' || next == '\n' {
					i++
					current.WriteByte(next)
					continue
				}
			}
			if ch == '"' {
				inDoubleQuote = false
				hasArg = true
			} else {
				current.WriteByte(ch)
			}
		} else {
			switch ch {
			case '\'':
				inSingleQuote = true
				hasArg = true
			case '"':
				inDoubleQuote = true
				hasArg = true
			case '\\':
				if i+1 < len(input) {
					i++
					current.WriteByte(input[i])
				} else {
					current.WriteByte('\\')
				}
				hasArg = true
			case ' ', '\t':
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
			default:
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

func executeExternalCommand(args []string, builtins map[string]bool) {
	if len(args) == 0 {
		return
	}
	command := args[0]
	cmdArgs := args[1:]
	if builtins[command] {
		fmt.Printf("%s is a shell builtin\n", command)
		return
	}
	fullPath := findExecutable(command)
	if fullPath == "" {
		fmt.Printf("%s: not found\n", command)
		return
	}

	cmd := exec.Command(fullPath, cmdArgs...)
	cmd.Args = append([]string{command}, cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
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
