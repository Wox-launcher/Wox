package supervisor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ParseMacOSIPSTrace extracts a sanitized native crash trace from a macOS .ips JSON report.
// It intentionally ignores asi, procPath, usedImages[].path, and register contents.
func ParseMacOSIPSTrace(raw []byte) *CrashTrace {
	if len(raw) == 0 {
		return nil
	}
	type ipsHeader struct {
		OSVersion string `json:"os_version"`
		PID       int    `json:"pid"`
	}
	type ipsBody struct {
		PID       int `json:"pid"`
		OSVersion struct {
			Train string `json:"train"`
			Build string `json:"build"`
		} `json:"osVersion"`
		Exception struct {
			Type    string `json:"type"`
			Signal  string `json:"signal"`
			Subtype string `json:"subtype"`
		} `json:"exception"`
		Termination struct {
			Namespace string `json:"namespace"`
			Code      int    `json:"code"`
		} `json:"termination"`
		FaultingThread *int `json:"faultingThread"`
		Threads        []struct {
			Triggered bool `json:"triggered"`
			Frames    []struct {
				ImageIndex     int    `json:"imageIndex"`
				ImageOffset    uint64 `json:"imageOffset"`
				Symbol         string `json:"symbol"`
				SymbolLocation uint64 `json:"symbolLocation"`
				SourceFile     string `json:"sourceFile"`
				SourceLine     int    `json:"sourceLine"`
			} `json:"frames"`
		} `json:"threads"`
		UsedImages []struct {
			Name string `json:"name"`
		} `json:"usedImages"`
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	var header ipsHeader
	if err := decoder.Decode(&header); err != nil {
		return nil
	}
	var body ipsBody
	if err := decoder.Decode(&body); err != nil {
		return nil
	}

	osVersion := strings.TrimSpace(body.OSVersion.Train)
	if body.OSVersion.Build != "" {
		if osVersion != "" {
			osVersion = fmt.Sprintf("%s (%s)", osVersion, body.OSVersion.Build)
		} else {
			osVersion = body.OSVersion.Build
		}
	}
	if osVersion == "" {
		osVersion = header.OSVersion
	}

	signal := ""
	if crashSanitizePatterns().signalNamePattern.MatchString(body.Exception.Signal) {
		signal = body.Exception.Signal
	}
	reason := buildMacOSIPSReason(body.Exception.Type, signal, body.Exception.Subtype, body.Termination.Namespace, body.Termination.Code)

	threadIdx := -1
	if body.FaultingThread != nil && *body.FaultingThread >= 0 && *body.FaultingThread < len(body.Threads) {
		threadIdx = *body.FaultingThread
	} else {
		for idx, th := range body.Threads {
			if th.Triggered {
				threadIdx = idx
				break
			}
		}
	}

	var frames []CrashStackFrame
	truncated := false
	if threadIdx >= 0 {
		rawFrames := body.Threads[threadIdx].Frames
		if len(rawFrames) > maxCrashFramesPerGoroutine {
			truncated = true
			rawFrames = rawFrames[:maxCrashFramesPerGoroutine]
		}
		frames = make([]CrashStackFrame, 0, len(rawFrames))
		for _, f := range rawFrames {
			image := ""
			if f.ImageIndex >= 0 && f.ImageIndex < len(body.UsedImages) {
				image = sanitizeImageName(body.UsedImages[f.ImageIndex].Name)
			}
			offset := ""
			if f.Symbol != "" && f.SymbolLocation > 0 {
				offset = fmt.Sprintf("+0x%x", f.SymbolLocation)
			} else if f.ImageOffset > 0 {
				offset = fmt.Sprintf("+0x%x", f.ImageOffset)
			}
			frame := CrashStackFrame{
				Function: sanitizeFunctionName(f.Symbol),
				File:     normalizeCrashSourceFile(f.SourceFile),
				Line:     max(0, f.SourceLine),
				Offset:   offset,
				Image:    image,
			}
			if frame.Function != "" || frame.Image != "" || frame.File != "" {
				frames = append(frames, frame)
			}
		}
	}

	if reason == "" && signal == "" && len(frames) == 0 {
		return nil
	}

	return SanitizeCrashTrace(&CrashTrace{
		Source:    CrashTraceSourceMacOSIPS,
		Kind:      CrashTraceKindNativeException,
		Reason:    reason,
		Signal:    signal,
		OSVersion: osVersion,
		Frames:    frames,
		Truncated: truncated,
	})
}

func buildMacOSIPSReason(excType, signal, subtype, termNamespace string, termCode int) string {
	rx := crashSanitizePatterns()
	var parts []string
	if rx.excTypePattern.MatchString(excType) {
		parts = append(parts, excType)
	}
	if rx.signalNamePattern.MatchString(signal) {
		parts = append(parts, signal)
	}
	if fields := strings.Fields(subtype); len(fields) > 0 && rx.ipsSubtypeTokenPattern.MatchString(fields[0]) {
		parts = append(parts, fields[0])
	}
	if len(parts) == 0 && rx.ipsSubtypeTokenPattern.MatchString(termNamespace) {
		parts = append(parts, fmt.Sprintf("%s (%d)", termNamespace, termCode))
	}
	return strings.Join(parts, " / ")
}
