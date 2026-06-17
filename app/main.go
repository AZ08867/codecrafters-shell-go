package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chzyer/readline"
)

func main() {
	builtins := map[string]bool{
		"echo":     true,
		"exit":     true,
		"type":     true,
		"pwd":      true,
		"cd":       true,
		"complete": true,
		"jobs":     true,
		"history":  true,
		"declare":  true,
	}
	completer := &ShellCompleter{}

	// 启动时加载历史
	if histFile := os.Getenv("HISTFILE"); histFile != "" {
		loadHistoryFromFile(histFile)
	}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		AutoComplete: completer,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化readline失败: %v\n", err)
		os.Exit(1)
	}
	defer rl.Close()
	completer.terminal = rl.Terminal
	completer.readline = rl
	for {
		reapDoneJobs(os.Stdout)
		line, err := rl.Readline()
		if err != nil {
			if err == io.EOF {
				break
			}
			if err == readline.ErrInterrupt {
				continue
			}
			fmt.Fprintf(os.Stderr, "读取输入错误: %v\n", err)
			continue
		}

		command := strings.TrimSpace(line)
		if command == "" {
			continue
		}

		// 记录历史
		addHistory(command)
		args := parseArgs(command)

		// 变量替换 (new append)
		args = expandVariables(args)

		// 检查是否是后台任务
		// 检查最后一个token是否是&
		isBackground := false
		if len(args) > 0 && args[len(args)-1] == "&" {
			isBackground = true
			args = args[:len(args)-1] // remove &
		}

		if pipeline, hasPipeline := parsePipeline(args); hasPipeline {
			executePipeline(pipeline, builtins, os.Stderr)
			continue
		}

		// 1. 拆分重定向
		cmdArgs, redirectFile, hasRedirect, isStderr, isAppend := parseRedirect(args)
		if len(cmdArgs) == 0 {
			continue
		}
		cmd := cmdArgs[0]
		// 2. 如果有重定向，打开文件
		var outFile *os.File
		out := os.Stdout
		var errFile *os.File
		errOut := os.Stderr
		if hasRedirect {
			// open file
			if isStderr {
				if isAppend {
					errFile, err = os.OpenFile(redirectFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				} else {
					errFile, err = os.Create(redirectFile)
				}
				if err != nil {
					fmt.Printf("%s: %v\n", redirectFile, err)
					continue
				}
				errOut = errFile
				defer errFile.Close()
			} else {
				if isAppend {
					outFile, err = os.OpenFile(redirectFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				} else {
					outFile, err = os.Create(redirectFile)
				}
				if err != nil {
					fmt.Printf("%s: %v\n", redirectFile, err)
					continue
				}
				out = outFile
				// defer close
				defer outFile.Close()
			}
		}
		// 3. 执行命令， 把输出给outfile
		switch cmd {
		case "exit":
			if histFile := os.Getenv("HISTFILE"); histFile != "" {
				saveHistoryToFile(histFile)
			}
			return
		case "echo":
			builtinEcho(cmdArgs, out)
		case "pwd":
			builtinPwd(out)
		case "cd":
			builtinCd(cmdArgs, errOut)
		case "type":
			if len(cmdArgs) < 2 {
				fmt.Fprintln(errOut, "type: missing argument")
			} else {
				builtinType(cmdArgs[1], builtins, out, errOut)
			}
		case "complete":
			builtinComplete(cmdArgs, out, errOut)
		case "jobs":
			builtinJobs(out)
		case "history":
			builtinHistory(cmdArgs, out, errOut)
		case "declare":
			builtinDeclare(cmdArgs, out, errOut)
		default:
			executeExternalCommand(cmdArgs, builtins, out, errOut, isBackground)
		}
	}
}
