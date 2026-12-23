package utils

import "strings"

func NormalizeIconPath(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToLower(ToPathUnderline(s))
}

func ToPathUnderline(s string) string {
	ss := strings.Split(s, "/")
	for i, s := range ss {
		ss[i] = ToUnderline(s)
	}
	return strings.Join(ss, "/")
}

func ToUnderline(s string) string {
	ret := make([]rune, 0)
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			ret = append(ret, '_')
		}
		ret = append(ret, r)
	}
	return string(ret)
}
