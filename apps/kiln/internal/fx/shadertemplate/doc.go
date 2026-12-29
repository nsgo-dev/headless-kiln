// Package shadertemplate is the text/template of Go 1.27.5 without method calls and without ranging over maps: a template reads fields, map entries and the functions of its FuncMap. The shader generators fill their templates with it.
//
// text/template looks methods up by the names it finds in a template, so linking it makes the Go linker keep every exported method of every type the program can reach, which added 18 MB to kiln. Import this package instead; TestNoTextTemplate in cmd/kiln fails when text/template or html/template comes back.
//
// The other files are copied from the Go source and keep its layout, so a later Go release can be compared with them. LICENSE holds the Go license.
package shadertemplate
