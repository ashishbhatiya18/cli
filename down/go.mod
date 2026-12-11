module github.com/ashishbhatiya18/down

go 1.26.0

require (
	github.com/ashishbhatiya18/cli/common v0.0.0-00010101000000-000000000000
	golang.org/x/term v0.48.0
	gopkg.in/yaml.v3 v3.0.1
)

require golang.org/x/sys v0.50.0 // indirect

replace github.com/ashishbhatiya18/cli/common => ../common
