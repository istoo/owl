// Package claudedesk holds what owl knows about Claude Desktop and Claude
// Science as gateway clients: the alias ids owl lists models to them by and
// reads back, which id Claude Desktop keeps, the tier each model runs as in
// its Code tab, the tier file, and the window and name a row of its model
// list is described by. It reads providers and Settings only; the HTTP
// requests those rules answer, and the gateway state they read, stay in
// internal/gateway.
package claudedesk
