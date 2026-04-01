package providers

import "errors"

type AnalysisCallError struct {
	Call *AnalysisCall
	Err  error
}

func (e *AnalysisCallError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *AnalysisCallError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func WrapAnalysisCallError(call *AnalysisCall, err error) error {
	if err == nil || call == nil {
		return err
	}
	return &AnalysisCallError{Call: call, Err: err}
}

func AnalysisCallFromError(err error) *AnalysisCall {
	var callErr *AnalysisCallError
	if errors.As(err, &callErr) {
		return callErr.Call
	}
	return nil
}
