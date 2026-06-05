package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/chzyer/readline"
)

// ShellCompleter 实现了 readline.AutoCompleter 接口
type ShellCompleter struct{}

func (c *ShellCompleter) Do(line []rune, pos int) ([][]rune, int) {
	s := string(line[:pos])

	// 1. 收集所有可能的候选词
	var candidates []string
	// 内建命令候选
	builtins := []string{"echo", "exit"}
	for _, cmd := range builtins {
		if strings.HasPrefix(cmd, s) {
			candidates = append(candidates, cmd)
		}
	}
	// 外部可执行文件候选
	externalCmds := findPathCompletions(s)
	candidates = append(candidates, externalCmds...)

	// 2. 根据候选词构建补全结果
	var sorted [][]rune
	for _, cmd := range candidates {
		// 如果已经完全匹配，追加一个空格
		if cmd == s {
			sorted = append(sorted, []rune(" "))
			return sorted, len(s)
		}
		// 补全剩余部分，并加上尾随空格
		remaining := cmd[len(s):] + " "
		sorted = append(sorted, []rune(remaining))
	}

	// sorted列表为空
	if len(sorted) == 0 && s != "" {
		// 打印贝尔字符 \x07 (在 Go 中也可以写作 \a)
		// 注意：需要直接输出到 os.Stdout 刷新终端
		fmt.Print("\x07")
		// 返回 nil 和 0，通知 readline 保持原输入不动
		return nil, 0
	}

	// 返回匹配的补全列表，以及需要替换/追加的起始偏移量（这里是当前光标位置）
	// 如果有匹配项，返回匹配的补全列表
	return sorted, pos
}

func main() {
	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
		"pwd":  true,
		"cd":   true,
	}
	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		AutoComplete: &ShellCompleter{},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化readline失败: %v\n", err)
		os.Exit(1)
	}
	defer rl.Close()
	for {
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
		args := parseArgs(command)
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
			return
		case "echo":
			builtinEcho(cmdArgs, out)
		case "pwd":
			builtinPwd(out)
		case "cd":
			builtinCd(args)
		case "type":
			if len(args) < 2 {
				fmt.Println("type: missing argument")
			} else {
				builtinType(args[1], builtins, out, errOut)
			}
		default:
			executeExternalCommand(cmdArgs, builtins, out, errOut)
		}
	}
}

func builtinEcho(args []string, w io.Writer) {
	fmt.Fprintln(w, strings.Join(args[1:], " "))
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
			case '>':
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
				if i+1 < len(input) && input[i+1] == '>' {
					args = append(args, ">>")
					i++
				} else {
					args = append(args, ">")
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

func builtinPwd(w io.Writer) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("pwd: error")
		return
	}
	fmt.Fprintln(w, cwd)
}

// ==================handle type command========================
func builtinType(target string, builtins map[string]bool, w io.Writer, stderr io.Writer) {
	// 1. whether or not builtin
	if builtins[target] {
		fmt.Fprintf(w, "%s is a shell builtin\n", target)
		return
	}

	if fullPath := findExecutable(target); fullPath != "" {
		fmt.Fprintf(w, "%s is %s\n", target, fullPath)
	} else {
		fmt.Fprintf(stderr, "%s: not found\n", target)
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

func executeExternalCommand(args []string, builtins map[string]bool, w io.Writer, stderr io.Writer) {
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
	cmd.Stdout = w
	cmd.Stderr = stderr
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

func parseRedirect(args []string) (cmdArgs []string, redirectFile string, hasRedirect bool, isStderr bool, isAppend bool) {
	for i, arg := range args {
		if arg == ">" || arg == ">>" {
			if i+1 < len(args) {
				cmdArgs = args[:i]
				redirectFile = args[i+1]
				hasRedirect = true
				isAppend = (arg == ">>")

				// 检查 > 前面是不是元素1, 1> == > （重定向stdout）
				// 检查 > 前面是不是元素2,（重定向stderr）
				if len(cmdArgs) > 0 {
					last := cmdArgs[len(cmdArgs)-1]
					if last == "1" || last == "2" {
						isStderr = (last == "2")
						cmdArgs = cmdArgs[:len(cmdArgs)-1]
					}
				}
				return
			}
			break
		}
	}
	return args, "", false, false, false
}

func findPathCompletions(partial string) []string {
	var matches []string
	if partial == "" {
		return matches
	}
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return matches
	}
	// use map to remove duplicates
	seen := make(map[string]bool)
	for dir := range strings.SplitSeq(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() {
				continue
			}

			name := file.Name()
			// for windows
			if strings.HasPrefix(name, partial) {
				fullPath := filepath.Join(dir, name)
				if isExecutable(fullPath) {
					if runtime.GOOS == "windows" {
						lowerName := strings.ToLower(name)
						if strings.HasSuffix(lowerName, ".exe") || strings.HasSuffix(lowerName, ".bat") || strings.HasSuffix(lowerName, ".cmd") {
							name = name[:strings.LastIndex(name, ".")]
						}
					}
				}
				if !seen[name] {
					seen[name] = true
					matches = append(matches, name)
				}
			}
		}
	}
	return matches
}
