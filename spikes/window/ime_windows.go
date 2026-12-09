package main

// Spike 1.5 on Windows: the ime scene is the shared field; the Win32 window
// feeds it from IMM32 (WM_IME_COMPOSITION, WM_CHAR). The system IME draws
// its own candidate list at the caret (ImmSetCandidateWindow).

func init() {
	extraScenes["ime"] = func(options) (renderer, error) {
		return newIMEField("Windows IME (IMM32). Язык ввода — Win+Пробел; японский и китайский добавляются в Параметрах → Время и язык.",
			[]string{"Segoe UI", "Yu Gothic UI", "Microsoft YaHei UI", "Meiryo", "Microsoft JhengHei UI", "sans-serif"})
	}
}
