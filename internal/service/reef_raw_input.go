package service

import (
	"fmt"
	"strings"
)

func ValidatePointRawInput(raw *string, code, mode string) error {
	bad := func() error {
		return fmt.Errorf("%w: 新版原始數字／型態與底質不符（其他請用 0，歷史 10／OT 不受改寫）", ErrValidation)
	}
	if raw == nil {
		return bad()
	}
	token := strings.TrimSpace(*raw)
	codes := map[string]string{"0": "OT", "1": "HC", "2": "SC", "3": "RKC", "4": "NIA", "5": "SP", "6": "RC", "7": "RB", "8": "SD", "9": "SI", "a": "HC-a", "b": "HC-b", "c": "HC-c", "91": "SI(HC)", "92": "SI(SC)", "93": "SI(RKC)", "94": "SI(NIA)", "95": "SI(SP)", "96": "SI(RC)", "97": "SI(RB)", "98": "SI(SD)", "9a": "SI(HC-a)", "9b": "SI(HC-b)", "9c": "SI(HC-c)", "NA": "NA"}
	if codes[token] != code {
		return bad()
	}
	if mode == "general" && (strings.Contains(token, "a") || strings.Contains(token, "b") || strings.Contains(token, "c")) {
		return bad()
	}
	if mode == "classified" && (token == "1" || token == "91") {
		return bad()
	}
	return nil
}
