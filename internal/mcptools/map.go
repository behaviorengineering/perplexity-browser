package mcptools

import (
	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

func mapTurn(out result.Turn, err error) result.Turn {
	if err == nil {
		return out
	}
	out.Status = result.StatusError
	out.Message = err.Error()
	out.Busy = false
	return out
}

func mapSession(out result.Session, err error) result.Session {
	if err == nil {
		return out
	}
	out.Status = result.StatusError
	out.Message = err.Error()
	out.Busy = false
	return out
}

func mapExport(out result.Export, err error) result.Export {
	if err == nil {
		return out
	}
	out.Status = result.StatusError
	out.Message = err.Error()
	out.Busy = false
	return out
}

func mapDiagnose(out result.Diagnose, err error) result.Diagnose {
	if err == nil {
		return out
	}
	out.Status = result.StatusError
	out.Message = err.Error()
	out.Navigated = false
	return out
}
