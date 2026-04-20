package mcpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type Options struct {
	Name    string
	Version string
}

type ToolHandler func(ctx context.Context, args map[string]any) (map[string]any, error)

type ToolOptions struct {
	ReadOnly    bool
	Idempotent  bool
	Destructive bool
	OpenWorld   bool
}

type ToolCallError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *ToolCallError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Code) == "" {
		return strings.TrimSpace(e.Message)
	}
	if strings.TrimSpace(e.Message) == "" {
		return strings.TrimSpace(e.Code)
	}
	return strings.TrimSpace(e.Code) + ": " + strings.TrimSpace(e.Message)
}

type Server struct {
	logger  *slog.Logger
	mcp     *server.MCPServer
	httpSrv *server.StreamableHTTPServer
}

func New(logger *slog.Logger, opts Options) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if strings.TrimSpace(opts.Name) == "" {
		opts.Name = "autolab-engineer"
	}
	if strings.TrimSpace(opts.Version) == "" {
		opts.Version = "1.0.0"
	}

	mcpServer := server.NewMCPServer(
		opts.Name,
		opts.Version,
		server.WithToolCapabilities(true),
		server.WithRecovery(),
	)
	httpSrv := server.NewStreamableHTTPServer(
		mcpServer,
		server.WithEndpointPath("/"),
		server.WithStateLess(true),
		server.WithHTTPContextFunc(contextFunc),
	)
	return &Server{
		logger:  logger,
		mcp:     mcpServer,
		httpSrv: httpSrv,
	}
}

func (s *Server) AddTool(name, description string, schema map[string]any, handler ToolHandler) {
	s.AddToolWithOptions(name, description, schema, ToolOptions{
		ReadOnly:    true,
		Idempotent:  true,
		Destructive: false,
		OpenWorld:   false,
	}, handler)
}

func (s *Server) AddToolWithOptions(name, description string, schema map[string]any, opts ToolOptions, handler ToolHandler) {
	if handler == nil {
		return
	}

	schemaBody := json.RawMessage(`{"type":"object","properties":{}}`)
	if schema != nil {
		if body, err := json.Marshal(schema); err == nil {
			schemaBody = body
		}
	}

	tool := mcp.NewToolWithRawSchema(name, description, schemaBody)
	tool.Annotations = mcp.ToolAnnotation{
		ReadOnlyHint:    mcp.ToBoolPtr(opts.ReadOnly),
		IdempotentHint:  mcp.ToBoolPtr(opts.Idempotent),
		DestructiveHint: mcp.ToBoolPtr(opts.Destructive),
		OpenWorldHint:   mcp.ToBoolPtr(opts.OpenWorld),
	}
	s.mcp.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		out, err := handler(ctx, req.GetArguments())
		if err != nil {
			return toolErrorResult(err), nil
		}
		if out == nil {
			out = map[string]any{}
		}
		body, marshalErr := json.Marshal(out)
		if marshalErr != nil {
			return toolErrorResult(&ToolCallError{
				Code:    "result_marshal_failed",
				Message: marshalErr.Error(),
			}), nil
		}
		return mcp.NewToolResultStructured(out, string(body)), nil
	})
}

func (s *Server) HTTPHandler() http.Handler {
	return s.httpSrv
}

func toolErrorResult(err error) *mcp.CallToolResult {
	code := "tool_call_failed"
	message := "tool call failed"
	if typed, ok := err.(*ToolCallError); ok {
		if strings.TrimSpace(typed.Code) != "" {
			code = strings.TrimSpace(typed.Code)
		}
		if strings.TrimSpace(typed.Message) != "" {
			message = strings.TrimSpace(typed.Message)
		}
	} else if err != nil && strings.TrimSpace(err.Error()) != "" {
		message = strings.TrimSpace(err.Error())
	}

	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			mcp.NewTextContent(message),
		},
		StructuredContent: map[string]any{
			"code":    code,
			"message": message,
		},
	}
}
