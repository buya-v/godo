package jsonrpc

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/gin-gonic/gin"
)

// Request represents a JSON-RPC request
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	ID      interface{}     `json:"id"`
}

// Response represents a JSON-RPC response
type Response struct {
	JSONRPC string      `json:"jsonrpc"`
	Result  interface{} `json:"result,omitempty"`
	Error   *Error      `json:"error,omitempty"`
	ID      interface{} `json:"id"`
}

// Error represents a JSON-RPC error
type Error struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Server handles JSON-RPC requests
type Server struct {
	methods        map[string]MethodHandler
	contextMethods map[string]ContextMethodHandler

	// registry resolves a failing PostgreSQL table back to its model and holds
	// the _sql_constraints messages used to classify integrity errors into the
	// reference's ValidationError text.
	registry *registry.Registry
}

// MethodHandler handles a JSON-RPC method
type MethodHandler func(params json.RawMessage) (interface{}, error)

// ContextMethodHandler handles a JSON-RPC method with the authenticated HTTP
// request context. Model methods must use this form so security and company
// context established by middleware are preserved.
type ContextMethodHandler func(ctx context.Context, params json.RawMessage) (interface{}, error)

// NewServer creates a new JSON-RPC server
func NewServer() *Server {
	return &Server{
		methods:        make(map[string]MethodHandler),
		contextMethods: make(map[string]ContextMethodHandler),
	}
}

// RegisterMethod registers a method handler
func (s *Server) RegisterMethod(name string, handler MethodHandler) {
	s.methods[name] = handler
}

// RegisterContextMethod registers a request-context-aware method handler.
func (s *Server) RegisterContextMethod(name string, handler ContextMethodHandler) {
	s.contextMethods[name] = handler
}

// HandleRequest handles a JSON-RPC request
func (s *Server) HandleRequest(c *gin.Context) {
	var req Request
	if err := c.ShouldBindJSON(&req); err != nil {
		s.sendError(c, nil, -32700, "Parse error", err.Error())
		return
	}

	if req.JSONRPC != "2.0" {
		s.sendError(c, req.ID, -32600, "Invalid Request", "jsonrpc must be 2.0")
		return
	}

	result, err, exists := s.execute(c.Request.Context(), req)
	if !exists {
		s.sendError(c, req.ID, -32601, "Method not found", "Method not found: "+req.Method)
		return
	}
	if err != nil {
		code, message, data := rpcErrorEnvelope(c.Request.Context(), err, s.registry)
		s.sendError(c, req.ID, code, message, data)
		return
	}

	s.sendResponse(c, req.ID, result)
}

// HandleBatch handles a batch of JSON-RPC requests
func (s *Server) HandleBatch(c *gin.Context) {
	var requests []Request
	if err := c.ShouldBindJSON(&requests); err != nil {
		s.sendError(c, nil, -32700, "Parse error", err.Error())
		return
	}

	var responses []Response
	for _, req := range requests {
		if req.JSONRPC != "2.0" {
			responses = append(responses, Response{
				JSONRPC: "2.0",
				Error: &Error{
					Code:    -32600,
					Message: "Invalid Request",
					Data:    "jsonrpc must be 2.0",
				},
				ID: req.ID,
			})
			continue
		}

		result, err, exists := s.execute(c.Request.Context(), req)
		if !exists {
			responses = append(responses, Response{
				JSONRPC: "2.0",
				Error: &Error{
					Code:    -32601,
					Message: "Method not found",
					Data:    "Method not found: " + req.Method,
				},
				ID: req.ID,
			})
			continue
		}

		if err != nil {
			code, message, data := rpcErrorEnvelope(c.Request.Context(), err, s.registry)
			responses = append(responses, Response{
				JSONRPC: "2.0",
				Error: &Error{
					Code:    code,
					Message: message,
					Data:    data,
				},
				ID: req.ID,
			})
			continue
		}

		responses = append(responses, Response{
			JSONRPC: "2.0",
			Result:  result,
			ID:      req.ID,
		})
	}

	c.JSON(http.StatusOK, responses)
}

func (s *Server) execute(ctx context.Context, req Request) (interface{}, error, bool) {
	if handler, exists := s.contextMethods[req.Method]; exists {
		result, err := handler(ctx, req.Params)
		return result, err, true
	}
	if handler, exists := s.methods[req.Method]; exists {
		result, err := handler(req.Params)
		return result, err, true
	}
	return nil, nil, false
}

func (s *Server) sendResponse(c *gin.Context, id interface{}, result interface{}) {
	c.JSON(http.StatusOK, Response{
		JSONRPC: "2.0",
		Result:  result,
		ID:      id,
	})
}

func (s *Server) sendError(c *gin.Context, id interface{}, code int, message string, data interface{}) {
	c.JSON(http.StatusOK, Response{
		JSONRPC: "2.0",
		Error: &Error{
			Code:    code,
			Message: message,
			Data:    data,
		},
		ID: id,
	})
}
