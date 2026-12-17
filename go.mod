module github.com/coopenomics/kandev-plugin-blago

go 1.26.0

require (
	github.com/creack/pty v1.1.24
	github.com/google/uuid v1.6.0
	github.com/kdlbs/kandev/pluginsdk v0.0.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/sqlite v1.34.5
)

replace github.com/kdlbs/kandev/pluginsdk => ../conveyor/pluginsdk
