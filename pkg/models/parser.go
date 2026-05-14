package models

type LogFormat string

const (
	FormatApacheAccess LogFormat = "apache_access"
	FormatApacheError  LogFormat = "apache_error"
	FormatNginxAccess LogFormat = "nginx_access"
	FormatNginxError   LogFormat = "nginx_error"
	FormatJSON         LogFormat = "json"
	FormatSyslog       LogFormat = "syslog"
	FormatCustom       LogFormat = "custom"
	FormatAuto         LogFormat = "auto"
)

type ParserConfig struct {
	Format       LogFormat     `json:"format"`
	CustomRegex  string        `json:"custom_regex,omitempty"`
	TimeFormat   string        `json:"time_format,omitempty"`
	TimeLocation string        `json:"time_location,omitempty"`
	Encoding     string        `json:"encoding,omitempty"`
}

func (p ParserConfig) Defaults() ParserConfig {
	if p.TimeFormat == "" {
		p.TimeFormat = "02/Jan/2006:15:04:05 -0700"
	}
	if p.TimeLocation == "" {
		p.TimeLocation = "Local"
	}
	if p.Encoding == "" {
		p.Encoding = "utf-8"
	}
	return p
}