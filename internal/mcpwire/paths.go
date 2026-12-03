package mcpwire

import (
	"strings"

	"github.com/istoo/owl/internal/lazyre"
	"github.com/istoo/owl/internal/plugin"
)

// ToolsMCPPath is where the plugin tools MCP server is served.
const ToolsMCPPath = "/mcp/owl/tools"

// ToolsMCPOne is where one plugin's tools are served, each by its own
// name, the plugin's short name (ToolPrefix) after it: the address of the
// Library server owl gives each plugin with tools
// (library/plugin_tools.go), so it can be switched on per agent and put
// behind the MCP hub like any other.
const ToolsMCPOne = ToolsMCPPath + "/"

var unsafeToolChars = lazyre.New(`[^A-Za-z0-9_-]+`)

// ToolPrefix is the name a plugin's tools are under: its short name, in
// the characters MCP clients take.
func ToolPrefix(spec string) string {
	p := strings.Trim(unsafeToolChars.ReplaceAllString(plugin.ShortName(plugin.Name(spec)), "-"), "-_")
	if p == "" {
		p = "plugin"
	}
	if len(p) > 24 {
		p = p[:24]
	}
	return p
}

// ImageMCPPath is where the image generation MCP server is served.
const ImageMCPPath = "/mcp/owl/image"

// The tools Owl Image and the image MCP server have.
const (
	GenerateImageTool    = "generate_image"
	GenerateVideoTool    = "generate_video"
	GenerationResultTool = "generation_result"
)

// ImageToolProps is generate_image's arguments but where to save: images
// says how an image to draw from may be given.
func ImageToolProps(images string) map[string]any {
	return map[string]any{
		"prompt":           map[string]any{"type": "string", "description": "What to draw, or how to change the reference images."},
		"size":             map[string]any{"type": "string", "description": "WIDTHxHEIGHT (1024x1024, 1536x1024, 1024x1536) or an aspect ratio (16:9). Default: the model's."},
		"n":                map[string]any{"type": "integer", "minimum": 1, "maximum": 4, "description": "How many images (default 1)."},
		"reference_images": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Images to edit or draw from: " + images + "."},
		"quality":          map[string]any{"type": "string", "description": "low, medium, high, xhigh, max or auto, for models that take it (xhigh and max: GPT Image 2.5 and later)."},
		"complexity":       map[string]any{"type": "string", "description": "low, medium or high: how much detail GPT Image 2.6 and later put in (default high)."},
		"background":       map[string]any{"type": "string", "description": "transparent, opaque or auto, for models that take it."},
	}
}

// VideoToolProps is generate_video's arguments but where to save: image
// says how the image to animate may be given, images how those its
// subjects are drawn from may.
func VideoToolProps(image, images string) map[string]any {
	return map[string]any{
		"prompt":           map[string]any{"type": "string", "description": "What happens in the video: the subject, its motion, the camera."},
		"seconds":          map[string]any{"type": "integer", "minimum": 1, "maximum": 15, "description": "Length in whole seconds (1-15). Default: the model's (about 8)."},
		"size":             map[string]any{"type": "string", "description": "An aspect ratio (16:9, 9:16, 1:1, 4:3, 3:4, 3:2, 2:3) or WIDTHxHEIGHT (1280x720; its shorter side picks 480p, 720p or 1080p). Default: the model's."},
		"image":            map[string]any{"type": "string", "description": "An image to animate, the video's first frame: " + image + "."},
		"reference_images": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Images the video's subjects are drawn from: " + images + "."},
	}
}

// ResultToolProps is generation_result's arguments.
func ResultToolProps() map[string]any {
	return map[string]any{
		"id": map[string]any{"type": "string", "description": "The id " + GenerateImageTool + " or " + GenerateVideoTool + " answered with."},
	}
}

// DrawAgent is the User-Agent owl's generate_image tool adds to its own.
const DrawAgent = "owl-image/1"

// MCPCalledMethod is the JSON-RPC method the Owl Image server an agent
// runs tells the gateway's image MCP server of a tool call it answered:
// MCPCalled, as params. It is answered with an empty result.
const MCPCalledMethod = "owl/toolCalled"

// MCPCalled is one tool call the Owl Image server answered.
type MCPCalled struct {
	Tool string `json:"tool"`
	// Millis is how long the call took, to its answer
	Millis int64 `json:"ms"`
	// Model is what the gateway's answer named the model by: provider/model
	Model string `json:"model,omitempty"`
	// Error is what a failed call said
	Error string `json:"error,omitempty"`
}

// MediaModelMethod is the image MCP server's JSON-RPC method, not a tool,
// that the stdio Owl Image server asks which model a call's model
// argument stands for: {"tool": …, "model": …} → {"model": provider/model},
// or an error naming those it may be.
const MediaModelMethod = "owl/media_model"

// SearchMCPPath is where the web search MCP server is served. It has two
// segments under /mcp/, so it can't hide a signed-in server's /mcp/{name}.
const SearchMCPPath = "/mcp/owl/web-search"

// VisionMCPPath is where the image recognition MCP server is served.
const VisionMCPPath = "/mcp/owl/vision"

// MemoryMCPPath is where the memory MCP server is served.
const MemoryMCPPath = "/mcp/owl/memory"

// MemoryCwdHeader and MemoryClientHeader are the folder `owl mcp
// memory` was started in and the client name the agent gave at initialize.
const (
	MemoryCwdHeader    = "X-Magpie-Cwd"
	MemoryClientHeader = "X-Magpie-Mcp-Client"
)

// SessionsMCPPath is where the sessions MCP server is served.
const SessionsMCPPath = "/mcp/owl/sessions"

// BrowserMCPPath is where the browser MCP server is served.
const BrowserMCPPath = "/mcp/owl/browser"

// BrowserSessionHeader names the agent session a call is from, so each
// one goes on in the tab it was working in; `owl mcp browser` sends one
// a process.
const BrowserSessionHeader = "X-Magpie-Browser-Session"
