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
		if after, found := strings.CutPrefix(command, "type "); found {
			target := strings.TrimSpace(after)
			if target == "" {
				fmt.Println("type: missing argument")
				continue
			}
			handleType(target, builtins)
			continue
		}
		if after, found := strings.CutPrefix(command, "echo "); found {
			// fmt.Println(command[5:])
			args := strings.TrimSpace(after)
			fmt.Println(args)
			continue
		}
		if command == "exit" {
			break
		}
		executeExternalCommand(command, builtins)
	}
}

// ==================handle type command========================
func handleType(target string, builtins map[string]bool) {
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
	// sep := string(os.PathListSeparator)
	// for dir := range strings.SplitSeq(pathEnv, sep) {
	for _, dir := range strings.Split(pathEnv, string(os.PathListSeparator)) {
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
		} else if fileExists(fullPath) {
			return fullPath
		}
	}
	return ""
}

// auxiliary function
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
