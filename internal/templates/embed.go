package templates

import "embed"

//go:embed init/*.tmpl
var InitTemplates embed.FS

//go:embed entity/*.tmpl
var EntityTemplates embed.FS

//go:embed usecase/*.tmpl
var UsecaseTemplates embed.FS

//go:embed service/*.tmpl
var ServiceTemplates embed.FS

//go:embed event/*.tmpl
var EventTemplates embed.FS

//go:embed query/*.tmpl
var QueryTemplates embed.FS

//go:embed deploy/*.tmpl
var DeployTemplates embed.FS

// ReadTemplate reads a template file from an embedded FS
func ReadTemplate(fs embed.FS, path string) (string, error) {
	data, err := fs.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
