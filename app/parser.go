package main

import (
	"strings"
)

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
			case '|':
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
				args = append(args, "|")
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

func parsePipeline(args []string) ([][]string, bool) {
	var pipeline [][]string
	var current []string
	for _, arg := range args {
		if arg == "|" {
			if len(current) == 0 {
				return nil, false
			}
			pipeline = append(pipeline, current)
			current = nil
			continue
		}
		current = append(current, arg)
	}
	if len(pipeline) == 0 {
		return nil, false
	}
	if len(current) == 0 {
		return nil, false
	}
	pipeline = append(pipeline, current)
	return pipeline, true
}
