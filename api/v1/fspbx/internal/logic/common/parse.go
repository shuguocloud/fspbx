package common

import (
	"strconv"
	"strings"
	"time"
)

// timeLayouts 兼容的时间格式。
var timeLayouts = []string{
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// ParseOptionalInt64 解析可选整型字符串，空串返回 nil。
func ParseOptionalInt64(s string) (*int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}

	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, err
	}

	return &v, nil
}

// ParseOptionalTime 解析可选时间字符串，空串返回 nil。
func ParseOptionalTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}

	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t, nil
		}
	}

	return nil, &timeParseError{value: s}
}

type timeParseError struct {
	value string
}

func (e *timeParseError) Error() string {
	return "无法解析时间: " + e.value + "（支持 RFC3339、2006-01-02 15:04:05、2006-01-02）"
}
