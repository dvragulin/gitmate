package git

import (
	"regexp"
	"time"
)

var progressPattern = regexp.MustCompile("^(Receiving objects|Resolving deltas|Updating files|Counting objects|Compressing objects|Enumerating objects): +([0-9]{1,2}|100)%")

type progressWriter struct {
	emit  func(string)
	line  []byte
	last  time.Time
	phase string
}

func (w *progressWriter) Write(data []byte) (int, error) {
	for _, c := range data {
		if c != '\r' && c != '\n' {
			if len(w.line) < 128 {
				w.line = append(w.line, c)
			}
			continue
		}
		match := progressPattern.FindSubmatch(w.line)
		w.line = w.line[:0]
		if match == nil {
			continue
		}
		phase, percent := string(match[1]), string(match[2])
		if w.phase != phase || time.Since(w.last) > 400*time.Millisecond || percent == "100" {
			w.emit(phase + ": " + percent + "%")
			w.last = time.Now()
			w.phase = phase
		}
	}
	return len(data), nil
}
