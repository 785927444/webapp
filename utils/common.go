package utils

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// 函数用于查找切片中所有满足多个条件的元素
func Find[T comparable](list []map[string]T, conditions map[string]T) map[string]T {
	for _, data := range list {
		match := true
		for k, conditionValue := range conditions {
			dataValue, exists := data[k]
			if !exists || dataValue != conditionValue {
				match = false
				break
			}
		}
		if match {
			return data
		}
	}
	return nil
}

// 函数用于过滤切片中所有满足多个条件的元素
func Filter[K comparable, V comparable](list []map[K]V, conditions map[K]V) []map[K]V {
	var res []map[K]V
	for _, data := range list {
		match := true
		for k, conditionValue := range conditions {
			dataValue, exists := data[k]
			if !exists || dataValue != conditionValue {
				match = false
				break
			}
		}
		if match {
			res = append(res, data)
		}
	}
	return res
}

// 辅助函数以连接字符串
func Join(arr []string, sep string) string {
	res := ""
	for i, s := range arr {
		if i > 0 {
			res += sep
		}
		res += s
	}
	return res
}

// 判断切片还是数组
func TypeOf(val any) string {
	valType := reflect.TypeOf(val)
	kind := valType.Kind()
	if kind == reflect.Map {
		return "map"
	} else if kind == reflect.Slice {
		return "slice"
	} else if kind == reflect.Array {
		return "array"
	} else {
		return "-1"
	}
}

// 验证手机号码格式
func ValidatePhoneNumber(phone string) bool {
	// 中国大陆手机号码正则表达式：1开头，第二位是3-9，后面9位数字
	pattern := `^1[3-9]\d{9}$`
	regex, err := regexp.Compile(pattern)
	if err != nil {
		fmt.Println("手机号正则表达式编译错误:", err)
		return false
	}
	return regex.MatchString(phone)
}

// 防止sql注入攻击
var sqlInjectionPattern = regexp.MustCompile(`(?i)(\b(SELECT|INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|TRUNCATE|EXEC|UNION|EXECUTE)\b|--|;|/\*|\*/|xp_|sp_)`)

// 验证整改结构体是否符合要求
// 主要检查 args 字段是否包含可疑的 SQL 注入模式
func ValidateSqlParams(p map[string]any) error {

	if v, ok := p["args"].(string); ok && v != "" {
		if err := ValidateArgs(v); err != nil {
			return fmt.Errorf("args参数不合法: %v", err)
		}
	}

	if v, ok := p["model"].(string); ok && v != "" {
		if !regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`).MatchString(v) {
			return fmt.Errorf("model参数不合法: %s", v)
		}
	}

	// identifierPattern := regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_,\s.*]*$`)
	// if v, ok := p["field"].(string); ok && v != "" {
	// 	normalized := strings.ToUpper(strings.ReplaceAll(v, " ", ""))
	// 	if normalized == "COUNT(*)" {
	// 	} else if sqlInjectionPattern.MatchString(v) || !identifierPattern.MatchString(v) {
	// 		return fmt.Errorf("field参数不合法: %s", v)
	// 	}
	// }

	if v, ok := p["order"].(string); ok && v != "" {
		if sqlInjectionPattern.MatchString(v) {
			return fmt.Errorf("order参数不合法: %s", v)
		}
	}

	if v, ok := p["group"].(string); ok && v != "" {
		if sqlInjectionPattern.MatchString(v) {
			return fmt.Errorf("group参数不合法: %s", v)
		}
	}

	if v, ok := p["join"].(string); ok && v != "" {
		if sqlInjectionPattern.MatchString(v) {
			return fmt.Errorf("join参数不合法: %s", v)
		}
	}

	return nil
}

var (
	allowedOpsMap = map[string]bool{
		"AND": true, "OR": true, "=": true, "!=": true, "<>": true,
		">": true, "<": true, ">=": true, "<=": true,
		"LIKE": true, "NOT LIKE": true, "IN": true, "NOT IN": true,
	}

	allowedFuncsMap = map[string]bool{
		"IFNULL": true, "ISNULL": true, "COALESCE": true, "NULLIF": true,
		"CONCAT": true, "TRIM": true, "LENGTH": true, "UPPER": true, "LOWER": true,
		"DATE": true, "NOW": true, "YEAR": true, "MONTH": true, "DAY": true,
		"ABS": true, "ROUND": true, "CAST": true, "CONVERT": true,
	}

	dangerousChars = []string{";", "--", "/*", "*/", "xp_", "sp_"}

	dangerousKeywordRe = regexp.MustCompile(`(?i)\b(SELECT|INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|TRUNCATE|UNION|EXEC|EXECUTE|OUTFILE|DUMPFILE|LOAD_FILE|SLEEP|BENCHMARK)\b`)
	funcCallRe         = regexp.MustCompile(`(?i)\b([A-Z_][A-Z0-9_]*)\s*\(`)
	selfCompareRe      = regexp.MustCompile(`(\w+)\s*=\s*(\w+)`)
	boolConstRe        = regexp.MustCompile(`(?i)\b(TRUE|FALSE)\b`)
)

func ValidateArgs(args string) error {
	if args == "" {
		return nil
	}

	for _, ch := range dangerousChars {
		if strings.Contains(args, ch) {
			return fmt.Errorf("args包含非法字符: %s", ch)
		}
	}

	if m := dangerousKeywordRe.FindStringSubmatch(args); m != nil {
		return fmt.Errorf("args包含非法关键字: %s", strings.ToUpper(m[1]))
	}

	if hasTautology(args) {
		return fmt.Errorf("args包含永真表达式")
	}

	if !quotesBalanced(args) {
		return fmt.Errorf("args引号未闭合")
	}

	for _, m := range funcCallRe.FindAllStringSubmatch(args, -1) {
		fn := strings.ToUpper(m[1])
		if allowedOpsMap[fn] {
			continue
		}
		if !allowedFuncsMap[fn] {
			return fmt.Errorf("args不允许的函数: %s", fn)
		}
	}

	return nil
}

func hasTautology(args string) bool {
	stripped := stripQuoted(args)

	if boolConstRe.MatchString(stripped) {
		return true
	}

	for _, m := range selfCompareRe.FindAllStringSubmatch(stripped, -1) {
		if strings.EqualFold(m[1], m[2]) {
			return true
		}
	}
	return false
}

func stripQuoted(s string) string {
	var b strings.Builder
	inQuote := false
	quoteChar := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == quoteChar {
				inQuote = false
			}
			continue
		}
		if c == '\'' || c == '"' {
			inQuote = true
			quoteChar = c
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func quotesBalanced(s string) bool {
	inQuote := false
	quoteChar := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if inQuote {
			if c == quoteChar {
				inQuote = false
			}
		} else {
			if c == '\'' || c == '"' {
				inQuote = true
				quoteChar = c
			}
		}
	}
	return !inQuote
}
