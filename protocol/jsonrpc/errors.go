package jsonrpc

import (
	"fmt"
	"maps"
)

// RPCError is an error that carries a JSON-RPC error object payload.
// It is used for standard JSON-RPC errors like -32601 (Method not found).
type RPCError struct {
	Code    int
	Message string
	Data    any
}

func (e *RPCError) Error() string {
	if e == nil {
		return "<nil>"
	}
	detail := rpcErrorDetail(e.Data)
	switch {
	case detail != "" && e.Message != "" && detail != e.Message:
		if e.Message == "Internal error" || e.Code == -32603 {
			return detail
		}
		return e.Message + ": " + detail
	case detail != "":
		return detail
	case e.Message != "":
		return e.Message
	default:
		return fmt.Sprintf("jsonrpc error %d", e.Code)
	}
}

// WithData is err as it goes out on the wire, with one more field in its data.
func WithData(err error, key string, value any) error {
	out := toRPCError(err)
	data := map[string]any{}
	if had, ok := out.Data.(map[string]any); ok {
		maps.Copy(data, had)
	} else if out.Data != nil {
		data["data"] = out.Data
	}
	data[key] = value
	return &RPCError{Code: out.Code, Message: out.Message, Data: data}
}

func rpcErrorDetail(data any) string {
	m, ok := data.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m["error"].(string); ok {
		return s
	}
	return ""
}

func MethodNotFound(method string) *RPCError {
	return &RPCError{
		Code:    -32601,
		Message: "Method not found",
		Data:    map[string]any{"method": method},
	}
}
